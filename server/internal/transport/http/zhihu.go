package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/zhihu"
	"github.com/gin-gonic/gin"
)

// ZhihuProvider 是传输层对知乎客户端的依赖（便于用假实现测回调流程）。
// 生产注入 *zhihu.Client，测试注入 mock。
type ZhihuProvider interface {
	AuthorizeURL(redirectURI, state string) string
	Exchange(ctx context.Context, code, redirectURI string) (*zhihu.Token, error)
	User(ctx context.Context, accessToken string) (*zhihu.Profile, error)
	Followees(ctx context.Context, oauthToken string, offset, limit int64) (zhihu.List[zhihu.Followee], error)
	Contents(ctx context.Context, oauthToken, contentType string, offset, limit int64) (zhihu.List[zhihu.Content], error)
}

// zhihuCbReq 是 POST 方式的回调请求体（浏览器走 GET 查询参数）。
type zhihuCbReq struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

const (
	zhihuStateCookie = "ec_zhihu_state"
	// zhihuReturnToCookie 暂存登录前的站内路径，回调 302 回到原处（避免打断用户正在做的事）。
	zhihuReturnToCookie = "ec_zhihu_return_to"
	// 回调地址固定为后端路由，前端只负责跳转。改这个路径必须同步在知乎侧登记。
	zhihuCallbackPath = "/api/v1/auth/zhihu/callback"
	// 没有 returnTo 时的落地页：新用户直接进今天页，而不是空荡荡的个人主页。
	zhihuLandingPath = "/today"
	// zhihuReturnToMaxAge returnTo 的有效期，与授权流程的合理耗时匹配。
	zhihuReturnToMaxAge = 600
	// zhihuReturnToPath returnTo Cookie 的路径。
	// 必须是 "/"：知乎平台登记的 redirect_uri 只有站点源，授权完会回到 "/?authorization_code=…"
	// （见 router.go 的 NoRoute 根回调分支），用 /api/v1/auth/zhihu 会因路径不匹配而读不到。
	// 代价只是 10 分钟内在站内请求上多带一个小 Cookie。
	zhihuReturnToPath = "/"
)

// safeLocalPath 只放行站内相对路径，杜绝借 returnTo 做开放重定向。
// 任何不合法的输入都返回空串（调用方回退默认落地页），绝不报错阻断登录。
func safeLocalPath(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" || len(p) > 512 {
		return ""
	}
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
		return ""
	}
	for _, r := range p {
		if r == '\\' || r == ':' || r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return p
}

// redirectURI 决定 OAuth 回调地址。
// 显式配置优先（ZHIHU_OAUTH_REDIRECT_URI）；否则按请求的协议与 Host 推导，
// 这样本地、云托管默认域名、自定义域名都无需改代码。
func (a *api) redirectURI(c *gin.Context) string {
	if a.zhihuCfg.RedirectURI != "" {
		return a.zhihuCfg.RedirectURI
	}
	scheme := "https"
	if proto := c.GetHeader("X-Forwarded-Proto"); proto != "" {
		scheme = strings.Split(proto, ",")[0]
	} else if host := c.Request.Host; strings.HasPrefix(host, "localhost") ||
		strings.HasPrefix(host, "127.0.0.1") || strings.HasPrefix(host, "[::1]") {
		scheme = "http"
	}
	return scheme + "://" + c.Request.Host + zhihuCallbackPath
}

// zhihuAuthorize 发起授权：浏览器直接 302 到知乎授权页。
// 前端只需要 <a href="/api/v1/auth/zhihu/authorize">，不必自己拼参数。
func (a *api) zhihuAuthorize(c *gin.Context) {
	if a.zhihu == nil || !a.zhihuCfg.OAuthReady() {
		failWith(c, http.StatusServiceUnavailable, CodeZhihuNotConfigured,
			"知乎登录未配置：缺少 App ID / App Key")
		return
	}
	state, err := randomState()
	if err != nil {
		failWith(c, http.StatusInternalServerError, CodeInternal, "生成授权状态失败")
		return
	}
	// state 用于回调关联校验。知乎当前实测不回传 state，回调侧因此只做「有则校验」。
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(zhihuStateCookie, state, 600, "/", "", a.secure, true)
	// 记住用户从哪儿来：登录是整页跳转，只有 URL 能被带回。
	// returnTo 不合法时也要把旧值清掉，否则 10 分钟内再次登录会跳到上一次的路径。
	if dest := safeLocalPath(c.Query("returnTo")); dest != "" {
		c.SetCookie(zhihuReturnToCookie, dest, zhihuReturnToMaxAge, zhihuReturnToPath, "", a.secure, true)
	} else {
		c.SetCookie(zhihuReturnToCookie, "", -1, zhihuReturnToPath, "", a.secure, true)
	}

	authorizeURL := a.zhihu.AuthorizeURL(a.redirectURI(c), state)
	if c.Query("format") == "json" || strings.Contains(c.GetHeader("Accept"), "application/json") {
		ok(c, map[string]any{"authorizeUrl": authorizeURL})
		return
	}
	c.Redirect(http.StatusFound, authorizeURL)
}

// zhihuCallback 处理知乎回调：换 token → 取用户信息 → 绑定/合并账号 → 建会话。
//
// 回调参数按实测协议取 authorization_code；同时接受 code 以兼容协议修订。
// 浏览器走 302 落地到登录前所在页面（没有 returnTo 时落到今天页）；带 format=json（或 POST）时返回 JSON，便于自动化验收。
func (a *api) zhihuCallback(c *gin.Context) {
	code := strings.TrimSpace(c.Query("authorization_code"))
	if code == "" {
		code = strings.TrimSpace(c.Query("code"))
	}
	var req zhihuCbReq
	if code == "" && c.Request.Method == http.MethodPost {
		_ = c.ShouldBindJSON(&req)
		code = strings.TrimSpace(req.Code)
	}
	if code == "" {
		failWith(c, http.StatusUnauthorized, CodeOAuthFailed, "知乎授权未完成：缺少授权码")
		return
	}
	if a.zhihu == nil {
		failWith(c, http.StatusServiceUnavailable, CodeZhihuNotConfigured, "知乎登录未配置")
		return
	}

	// state 校验：知乎协议当前不回传，只有拿到才校验，避免把合法回调误判为 CSRF。
	if state := c.Query("state"); state != "" {
		if cookieState, cerr := c.Cookie(zhihuStateCookie); cerr == nil && cookieState != "" && cookieState != state {
			failWith(c, http.StatusUnauthorized, CodeOAuthStateInvalid, "授权状态校验失败，请重新登录")
			return
		}
	}
	c.SetCookie(zhihuStateCookie, "", -1, "/", "", a.secure, true)
	// 取回登录前的站内路径，并立即作废该 Cookie（一次性使用）。
	landing := zhihuLandingPath
	if raw, cerr := c.Cookie(zhihuReturnToCookie); cerr == nil {
		if dest := safeLocalPath(raw); dest != "" {
			landing = dest
		}
	}
	c.SetCookie(zhihuReturnToCookie, "", -1, zhihuReturnToPath, "", a.secure, true)

	ctx := c.Request.Context()
	tok, err := a.zhihu.Exchange(ctx, code, a.redirectURI(c))
	if err != nil {
		a.zhihuFail(c, err)
		return
	}
	prof, err := a.zhihu.User(ctx, tok.AccessToken)
	if err != nil {
		a.zhihuFail(c, err)
		return
	}

	openID := "zhihu:" + prof.UID
	u, err := a.repo.GetUserByZhihuOpenID(ctx, openID)
	if err != nil {
		u, err = a.repo.CreateZhihuUser(ctx, openID, prof.Fullname, prof.AvatarURL)
	} else {
		// 知乎侧改名/换头像后要同步，否则右上角一直是旧信息
		_ = a.repo.UpdateUserProfile(ctx, u.ID, prof.Fullname, prof.AvatarURL)
		if fresh, gerr := a.repo.GetUser(ctx, u.ID); gerr == nil {
			u = fresh
		}
	}
	if err != nil {
		fail(c, err)
		return
	}

	// 游客轨迹合并：登录前抽的卡不能丢。
	if sid, cerr := c.Cookie(sessCookie); cerr == nil && sid != "" {
		guestID, found, _ := a.sessions.Get(ctx, sid)
		if found && guestID != u.ID {
			if g, gerr := a.repo.GetUser(ctx, guestID); gerr == nil && g.IsGuest {
				if merr := a.repo.MergeGuestInto(ctx, guestID, u.ID); merr != nil {
					fail(c, merr)
					return
				}
			}
		}
		_ = a.sessions.Revoke(ctx, sid)
	}

	var expiresAt time.Time
	if tok.ExpiresIn > 0 {
		expiresAt = time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	}
	acc := domain.ZhihuAccount{
		UserID: u.ID, UID: prof.UID, HashID: prof.HashID,
		Fullname: prof.Fullname, AvatarURL: prof.AvatarURL,
		Headline: prof.Headline, Description: prof.Description,
		AccessToken: tok.AccessToken, TokenExpiresAt: expiresAt,
	}
	if err := a.repo.UpsertZhihuAccount(ctx, acc); err != nil {
		fail(c, err)
		return
	}

	sid, serr := a.sessions.Create(ctx, u.ID)
	if serr != nil {
		fail(c, serr)
		return
	}
	setSessionCookie(c, sid, a.secure)

	if wantsJSON(c) || c.Request.Method == http.MethodPost {
		ok(c, map[string]any{
			"linked":     true,
			"me":         meView(u),
			"profile":    profileView(acc),
			"redirectTo": landing,
		})
		return
	}
	c.Redirect(http.StatusFound, landing)
}

// ---------- 用户主页数据 ----------

// zhihuProfile 返回当前会话绑定的知乎资料。未绑定时是正常态（游客），返回 200 + linked=false。
func (a *api) zhihuProfile(c *gin.Context) {
	acc, err := a.repo.GetZhihuAccount(c.Request.Context(), userID(c))
	if errors.Is(err, domain.ErrZhihuNotLinked) {
		ok(c, map[string]any{
			"linked": false, "userDataReady": a.zhihuCfg.UserDataReady(),
		})
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, map[string]any{
		"linked":         true,
		"profile":        profileView(*acc),
		"userDataReady":  a.zhihuCfg.UserDataReady(),
		"tokenExpiresAt": formatTime(acc.TokenExpiresAt),
	})
}

// zhihuFollowees 读取授权用户的关注列表（分页走 Offset/NextOffset）。
func (a *api) zhihuFollowees(c *gin.Context) {
	acc, oauthToken, okc := a.requireZhihu(c)
	if !okc {
		return
	}
	offset, limit, perr := pageParams(c)
	if perr != nil {
		failWith(c, http.StatusBadRequest, CodeInvalidParam, perr.Error())
		return
	}
	res, err := a.zhihu.Followees(c.Request.Context(), oauthToken, offset, limit)
	if err != nil {
		a.zhihuFail(c, err)
		return
	}
	items := make([]map[string]any, 0, len(res.Items))
	for _, f := range res.Items {
		items = append(items, map[string]any{
			"fullname": f.Fullname, "urlToken": f.URLToken, "url": f.URL,
			"avatarUrl": f.AvatarURL, "headline": f.Headline,
			"gender": f.Gender, "followerCount": f.FollowerCount,
		})
	}
	ok(c, map[string]any{
		"items": items, "paging": pagingView(res.Paging),
		"profile": profileView(*acc),
	})
}

// zhihuContents 读取授权用户的创作列表。
func (a *api) zhihuContents(c *gin.Context) {
	acc, oauthToken, okc := a.requireZhihu(c)
	if !okc {
		return
	}
	offset, limit, perr := pageParams(c)
	if perr != nil {
		failWith(c, http.StatusBadRequest, CodeInvalidParam, perr.Error())
		return
	}
	contentType := c.DefaultQuery("contentType", "all")
	switch contentType {
	case "all", "answer", "article", "zvideo", "pin", "question":
	default:
		failWith(c, http.StatusBadRequest, CodeInvalidParam, "contentType 取值非法")
		return
	}
	res, err := a.zhihu.Contents(c.Request.Context(), oauthToken, contentType, offset, limit)
	if err != nil {
		a.zhihuFail(c, err)
		return
	}
	items := make([]map[string]any, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, map[string]any{
			"contentType": it.ContentType, "url": it.URL, "createdAt": it.CreatedAt,
			"likeCount": it.LikeCount, "commentCount": it.CommentCount,
			"favoriteCount": it.FavoriteCount, "title": it.Title, "summary": it.Summary,
		})
	}
	ok(c, map[string]any{
		"items": items, "paging": pagingView(res.Paging),
		"profile": profileView(*acc),
	})
}

// requireZhihu 取当前用户的知乎账号并做三项前置判断：
// 已绑定 → 令牌未过期 → 服务端有 Access Secret。
func (a *api) requireZhihu(c *gin.Context) (*domain.ZhihuAccount, string, bool) {
	ctx := c.Request.Context()
	acc, err := a.repo.GetZhihuAccount(ctx, userID(c))
	if errors.Is(err, domain.ErrZhihuNotLinked) {
		failWith(c, http.StatusForbidden, CodeZhihuNotLinked, "请先用知乎账号登录")
		return nil, "", false
	}
	if err != nil {
		fail(c, err)
		return nil, "", false
	}
	if acc.Expired(time.Now()) {
		failWith(c, http.StatusUnauthorized, CodeOAuthFailed, "知乎授权已过期，请重新登录")
		return nil, "", false
	}
	if a.zhihu == nil || !a.zhihuCfg.UserDataReady() {
		failWith(c, http.StatusServiceUnavailable, CodeZhihuNotConfigured,
			"服务端未配置知乎 Access Secret，关注与创作数据暂不可用")
		return nil, "", false
	}
	return acc, acc.AccessToken, true
}

// zhihuFail 把知乎客户端的错误翻成对外业务码，不把上游报错原文透给前端。
func (a *api) zhihuFail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, zhihu.ErrAuthMissing):
		failWith(c, http.StatusServiceUnavailable, CodeZhihuNotConfigured,
			"服务端未配置知乎 Access Secret")
	case errors.Is(err, zhihu.ErrTokenInvalid):
		failWith(c, http.StatusUnauthorized, CodeOAuthFailed, "知乎授权已失效，请重新登录")
	case errors.Is(err, zhihu.ErrRateLimited):
		failWith(c, http.StatusTooManyRequests, CodeRateLimited, "知乎接口调用已达上限，请稍后再试")
	default:
		failWith(c, http.StatusBadGateway, CodeUpstream, "知乎服务暂时不可用，请稍后重试")
	}
}

// pageParams 解析 offset/limit。offset 允许是 NextOffset 原样回传的字符串。
func pageParams(c *gin.Context) (int64, int64, error) {
	offset := int64(0)
	if raw := strings.TrimSpace(c.Query("offset")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			return 0, 0, errors.New("offset 必须是 >=0 的整数")
		}
		offset = v
	}
	limit := int64(20)
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			return 0, 0, errors.New("limit 必须是 >0 的整数")
		}
		limit = v
	}
	if limit > 50 {
		limit = 50 // 上游上限 50，超了直接拒绝会更好排查，但这里按上限收敛更稳
	}
	return offset, limit, nil
}

// profileView 是下发给前端的资料视图：不含 access_token。
func profileView(acc domain.ZhihuAccount) map[string]any {
	return map[string]any{
		"uid":         acc.UID,
		"hashId":      acc.HashID,
		"fullname":    acc.Fullname,
		"avatarUrl":   acc.AvatarURL,
		"headline":    acc.Headline,
		"description": acc.Description,
		"updatedAt":   formatTime(acc.UpdatedAt),
	}
}

// pagingView 把上游的 PascalCase 分页字段转成项目统一的 camelCase。
// NextOffset 原样透传字符串：调用方不要自己 +limit，上游的分页语义以它为准。
func pagingView(p zhihu.Paging) map[string]any {
	return map[string]any{
		"isEnd": p.IsEnd, "nextOffset": p.NextOffset, "totals": p.Totals,
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// wantsJSON 判断调用方是否希望拿 JSON 而不是 302。
func wantsJSON(c *gin.Context) bool {
	if c.Query("format") == "json" {
		return true
	}
	return strings.Contains(c.GetHeader("Accept"), "application/json")
}

func randomState() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
