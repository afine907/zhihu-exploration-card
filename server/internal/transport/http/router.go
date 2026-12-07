package httpapi

import (
	"context"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/service/card"
	"github.com/afine907/zhihu-exploration-card/server/internal/service/today"
	"github.com/afine907/zhihu-exploration-card/server/internal/service/trajectory"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	"github.com/afine907/zhihu-exploration-card/server/internal/zhihu"
	"github.com/gin-gonic/gin"
)

// Deps 路由依赖。
type Deps struct {
	Repo store.Repo
	// FixedNow 固定时钟（RFC3339），仅测试/演示用；为空则用真实时间。
	FixedNow string
	// AllowedOrigins 为空表示不做同源限制（本地开发）。
	AllowedOrigins []string
	// CookieSecure 生产置 true。
	CookieSecure bool
	// Sessions 会话存储；为空时用内存实现（单机/测试）。
	Sessions SessionStore
	// IdemStore 幂等存储；为空时用进程内实现。
	IdemStore today.IdemStore
	// WebDir 前端静态产物目录；非空时由本服务同源托管（单端口部署）。
	WebDir string
	// Zhihu 知乎开放平台客户端；为空时知乎相关接口返回 503（离线测试用）。
	Zhihu ZhihuProvider
	// ZhihuConfig 知乎 OAuth 配置（回调地址、Access Secret 就绪状态）。
	ZhihuConfig zhihu.Config
}

type api struct {
	repo     store.Repo
	today    *today.Svc
	card     *card.Svc
	traj     *trajectory.Svc
	sessions SessionStore
	secure   bool
	zhihu    ZhihuProvider
	zhihuCfg zhihu.Config
}

// originsOrDefault 未配置时只在开发模式放行所有来源，生产缺配置则一律拒绝，
// 避免「忘了配 ALLOWED_ORIGINS」静默变成不校验。
func originsOrDefault(d Deps) []string {
	if len(d.AllowedOrigins) > 0 {
		return d.AllowedOrigins
	}
	if os.Getenv("APP_ENV") == "production" {
		return []string{"__deny_all__"}
	}
	return nil
}

// NewRouter 装配中间件链与路由（技术方案 3.5 中间件顺序）。
func NewRouter(d Deps) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	todaySvc := today.New(d.Repo).WithIdemStore(d.IdemStore)
	cardSvc := card.New(d.Repo)
	if d.FixedNow != "" {
		if t, err := time.Parse(time.RFC3339, d.FixedNow); err == nil {
			clock := func() time.Time { return t }
			todaySvc = todaySvc.WithClock(clock)
			cardSvc = cardSvc.WithClock(clock)
		}
	}

	sessions := d.Sessions
	if sessions == nil {
		sessions = NewSessionStore()
	}
	a := &api{
		repo: d.Repo, today: todaySvc, card: cardSvc,
		traj: trajectory.New(d.Repo), sessions: sessions, secure: d.CookieSecure,
		zhihu: d.Zhihu, zhihuCfg: d.ZhihuConfig,
	}

	r := gin.New()
	// gzip 放在最外层：Recovery 兜底写的 500 也能走压缩路径；探针与静态资源同样受益。
	r.Use(gzipMW(), gin.Recovery(), traceMW())

	// 存活探针：只表达进程活着，不碰依赖，避免依赖抖动引发无谓重启。
	r.GET("/healthz", func(c *gin.Context) { ok(c, map[string]any{"status": "up"}) })
	// 就绪探针：数据库 ping 失败即返回 503，让编排层摘掉该副本。
	r.GET("/readyz", func(c *gin.Context) {
		pingCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if p, isPinger := d.Repo.(interface{ Ping(context.Context) error }); isPinger {
			if err := p.Ping(pingCtx); err != nil {
				c.JSON(http.StatusServiceUnavailable, Envelope{
					Code: CodeInternal, Message: "依赖未就绪", TraceID: traceID(c),
				})
				return
			}
		}
		ok(c, map[string]any{"status": "ready"})
	})

	v1 := r.Group("/api/v1")
	// 业务接口统一预算：请求超时 + 写接口请求体上限。
	// 只挂在 API 分组，/healthz、/readyz 与静态资源不受影响。
	v1.Use(timeoutMW(requestTimeoutFromEnv()), bodyLimitMW(maxBodyBytesFromEnv()))

	// 公开：建立会话
	// 同源校验的允许来源在生产必须显式配置：Nginx 反代后 Origin 是站点域名，
	// 留空等于放行任意来源，CSRF 双保险就名存实亡。
	pub := v1.Group("")
	pub.Use(sameOriginMW(originsOrDefault(d)))
	pub.POST("/auth/guest", requireIdempotencyKeyOptional(), a.guestLogin)
	// 知乎 OAuth：浏览器走 GET（授权页 → 回调 → 302 落地页）。
	// POST 回调保留给自动化验收与非浏览器客户端。
	pub.GET("/auth/zhihu/authorize", a.zhihuAuthorize)
	pub.GET("/auth/zhihu/callback", a.zhihuCallback)
	pub.POST("/auth/zhihu/callback", a.zhihuCallback)
	// BUG-4 修复：会话探测用 200 + authed=false，而不是让前端吃 401。
	// 401 是「需要登录」的语义，但「尚未登录」是正常初始态，不该在控制台报错。
	pub.GET("/auth/session", a.sessionProbe)

	// 需会话
	auth := v1.Group("")
	auth.Use(sameOriginMW(originsOrDefault(d)), requireSession(a.sessions))
	auth.GET("/me", a.me)
	// 知乎身份与授权用户的关注/创作（分页 offset + 上游 NextOffset）
	auth.GET("/me/profile", a.zhihuProfile)
	auth.GET("/zhihu/followees", a.zhihuFollowees)
	auth.GET("/zhihu/contents", a.zhihuContents)
	auth.POST("/auth/logout", a.logout)
	auth.GET("/today", a.getToday)
	auth.POST("/today/draw",
		requireIdempotencyKey(),
		// BUG-2 修复：突发阈值必须大于池容量，否则用户抽完 N 张后立即点第 N+1 次
		// 会先撞 429 而拿不到 40904，前端无法切到「已抽完」形态。
		// 池容量 20 张（每日 20 张），这里给 25/10s + 60/min 的余量，
		// 覆盖连抽、网络重试与抽空探测。
		rateLimitMW(newRateLimiter(60, time.Minute), newRateLimiter(25, 10*time.Second)),
		a.drawToday)
	auth.GET("/cards", a.listCards)
	auth.GET("/cards/:cardNo", a.getCard)
	auth.POST("/cards/:cardNo/read", requireIdempotencyKey(), a.openReading)
	auth.POST("/cards/:cardNo/poll", requireIdempotencyKey(), a.vote)
	auth.GET("/cards/:cardNo/comments", a.comments)
	auth.POST("/cards/:cardNo/comments", requireIdempotencyKey(), rateLimitMW(newRateLimiter(12, time.Minute), newRateLimiter(3, 10*time.Second)), a.addComment)
	auth.POST("/cards/:cardNo/collect", requireIdempotencyKey(), a.collect)
	auth.PUT("/cards/:cardNo/progress", requireIdempotencyKey(), a.saveProgress)
	auth.GET("/trajectory", a.trajectory)

	// 前端同源托管：/assets 静态资源 + SPA 回退到 index.html。
	// 只有非 /api 前缀才回退，避免把未知接口吃成 HTML（前端会解析失败且难以排查）。
	if d.WebDir != "" {
		if st, serr := os.Stat(d.WebDir); serr == nil && st.IsDir() {
			r.Static("/assets", filepath.Join(d.WebDir, "assets"))
			r.Static("/illustrations", filepath.Join(d.WebDir, "illustrations"))
			r.Static("/fonts", filepath.Join(d.WebDir, "fonts"))
			index := filepath.Join(d.WebDir, "index.html")
			r.NoRoute(func(c *gin.Context) {
				// 知乎 OAuth 在平台上登记的 redirect_uri 只有站点源（不带路径），
				// 授权完成会回到 "/?authorization_code=…"。必须在 SPA 回退之前
				// 把它交给回调处理器，否则浏览器只会拿到首页，code 被丢掉。
				if c.Request.Method == http.MethodGet && c.Request.URL.Path == "/" &&
					(c.Query("authorization_code") != "" || c.Query("code") != "") {
					a.zhihuCallback(c)
					return
				}
				if strings.HasPrefix(c.Request.URL.Path, "/api/") || strings.HasPrefix(c.Request.URL.Path, "/illustrations/") || strings.HasPrefix(c.Request.URL.Path, "/assets/") || strings.HasPrefix(c.Request.URL.Path, "/fonts/") {
					failWith(c, http.StatusNotFound, CodeCardNotFound, "资源不存在")
					return
				}
				if c.Request.Method != http.MethodGet {
					failWith(c, http.StatusNotFound, CodeCardNotFound, "资源不存在")
					return
				}
				// 站点根目录的静态文件（favicon、apple-touch-icon、PWA manifest、品牌 SVG）
				// 必须先查文件再回退 SPA：否则这些路径都会拿到 index.html，
				// 浏览器把 HTML 当图标/清单解析，标签页图标与 Logo 全部失效。
				if file, ok := webStaticFile(d.WebDir, c.Request.URL.Path); ok {
					c.File(file)
					return
				}
				c.File(index)
			})
			return r
		}
	}

	r.NoRoute(func(c *gin.Context) {
		failWith(c, http.StatusNotFound, CodeCardNotFound, "资源不存在")
	})
	return r
}

// webStaticFile 把 URL 路径映射到 WebDir 下的普通文件。
// 目录、越界路径与不存在的文件都返回 false，交给 SPA 回退处理。
func webStaticFile(root, urlPath string) (string, bool) {
	rel := path.Clean("/" + urlPath)
	if rel == "/" || strings.Contains(rel, "..") {
		return "", false
	}
	file := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(rel, "/")))
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return file, true
}

// 游客建会话允许不带幂等键（设备维度本身幂等：device_id 唯一索引复用账号）。
func requireIdempotencyKeyOptional() gin.HandlerFunc {
	return func(c *gin.Context) { c.Next() }
}
