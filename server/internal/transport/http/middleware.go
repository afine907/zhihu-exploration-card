package httpapi

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	ctxTraceID = "traceId"
	ctxUserID  = "userId"
	sessCookie = "ec_sess"
)

// ---------- trace ----------

func traceMW() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := uuid.NewString()
		c.Set(ctxTraceID, id)
		c.Header("X-Trace-Id", id)
		c.Next()
	}
}

// ---------- 会话 ----------

func setSessionCookie(c *gin.Context, sid string, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessCookie, sid, int((30 * 24 * time.Hour).Seconds()), "/", "", secure, true)
}

// requireSession 强制会话。无会话 → 401/40101，前端据此清态并引导登录。
func requireSession(sessions SessionStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		sid, err := c.Cookie(sessCookie)
		if err != nil || sid == "" {
			failWith(c, http.StatusUnauthorized, CodeUnauthenticated, "登录状态已失效")
			c.Abort()
			return
		}
		uid, ok, err := sessions.Get(c.Request.Context(), sid)
		if err != nil {
			failWith(c, http.StatusInternalServerError, CodeInternal, "服务异常，请稍后重试")
			c.Abort()
			return
		}
		if !ok {
			failWith(c, http.StatusUnauthorized, CodeUnauthenticated, "登录状态已失效")
			c.Abort()
			return
		}
		c.Set(ctxUserID, uid)
		c.Next()
	}
}

func userID(c *gin.Context) int64 {
	v, _ := c.Get(ctxUserID)
	id, _ := v.(int64)
	return id
}

// ---------- 幂等 ----------

// requireIdempotencyKey 所有写接口必须带 Idempotency-Key（技术方案 4.0）。
// 这条约束是连抽模型下防「一次点击扣两张卡」的前提，缺失直接 400。
func requireIdempotencyKey() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("Idempotency-Key") == "" {
			failWith(c, http.StatusBadRequest, CodeInvalidParam, "缺少 Idempotency-Key")
			c.Abort()
			return
		}
		c.Next()
	}
}

// ---------- 限流 ----------

// rateLimiter 固定窗口计数器。技术方案 3.5：抽卡 60 次/分 + 25 次/10 秒
// （每日池 20 张后上调，保证连抽 20 次与抽空探测不会先撞 429）。
type rateLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	limit  int
	window time.Duration
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{hits: make(map[string][]time.Time), limit: limit, window: window}
}

func (r *rateLimiter) allow(key string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cut := now.Add(-r.window)
	kept := r.hits[key][:0]
	for _, t := range r.hits[key] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= r.limit {
		r.hits[key] = kept
		return false
	}
	r.hits[key] = append(kept, now)
	return true
}

func rateLimitMW(limiters ...*rateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.ClientIP()
		if uid := userID(c); uid != 0 {
			key = itoa64(uid)
		}
		now := time.Now()
		for _, l := range limiters {
			if !l.allow(key, now) {
				c.Header("Retry-After", "10")
				failWith(c, http.StatusTooManyRequests, CodeRateLimited, "操作过于频繁")
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

// ---------- CSRF（同源校验）----------

// 技术方案 3.5：写接口要求 Origin/Referer 同源。SameSite=Lax 已阻断跨站表单，这里是双保险。
func sameOriginMW(allowedOrigins []string) gin.HandlerFunc {
	allowAll := len(allowedOrigins) == 0
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = true
	}
	return func(c *gin.Context) {
		if allowAll || c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
			c.Next()
			return
		}
		origin := c.GetHeader("Origin")
		if origin == "" {
			// BUG-3 修复：原先 Origin 为空时直接放行，等于不校验。
			// 非浏览器客户端无 Origin，用 Sec-Fetch-Site 兜底；两者都缺则判断为非法跨站。
			site := c.GetHeader("Sec-Fetch-Site")
			if site == "same-origin" || site == "none" {
				c.Next()
				return
			}
			failWith(c, http.StatusForbidden, CodeGuestForbidden, "跨域请求被拒绝")
			c.Abort()
			return
		}
		if !allowed[origin] {
			failWith(c, http.StatusForbidden, CodeGuestForbidden, "跨域请求被拒绝")
			c.Abort()
			return
		}
		c.Next()
	}
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
