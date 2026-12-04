package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kanshan/exploration-card/server/internal/domain"
)

// ---------- 认证 ----------

type guestReq struct {
	DeviceID string `json:"deviceId"`
}

func (a *api) guestLogin(c *gin.Context) {
	var req guestReq
	_ = c.ShouldBindJSON(&req)
	if strings.TrimSpace(req.DeviceID) == "" {
		failWith(c, http.StatusBadRequest, CodeInvalidParam, "缺少 deviceId")
		return
	}
	u, err := a.repo.CreateGuest(c.Request.Context(), req.DeviceID)
	if err != nil {
		fail(c, err)
		return
	}
	sid, serr := a.sessions.Create(c.Request.Context(), u.ID)
	if serr != nil {
		fail(c, serr)
		return
	}
	setSessionCookie(c, sid, a.secure)
	ok(c, meView(u))
}

func (a *api) zhihuAuthorize(c *gin.Context) {
	// OAuth 参数待提供（技术方案 待确认 Q10）。这里只返回占位，便于前端联调跳转壳。
	ok(c, map[string]any{
		"authorizeUrl": "/api/v1/auth/zhihu/callback?code=stub-code&state=stub-state",
		"state":        "stub-state",
		"stub":         true,
	})
}

type zhihuCbReq struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

// zhihuCallback 以桩实现换取会话：真实 OAuth 参数到位后替换内部 exchange 即可。
// 若当前 Cookie 已有游客会话，则执行一次性轨迹合并（技术方案 3.3.4 / 需-12）。
func (a *api) zhihuCallback(c *gin.Context) {
	var req zhihuCbReq
	_ = c.ShouldBindJSON(&req)
	if req.Code == "" {
		req.Code = c.Query("code")
	}
	if req.Code == "" {
		failWith(c, http.StatusUnauthorized, CodeOAuthFailed, "知乎授权未完成")
		return
	}
	openID := "zhihu-" + req.Code

	u, err := a.repo.GetUserByZhihuOpenID(c.Request.Context(), openID)
	if err == domain.ErrUnauthenticated || u == nil {
		u, err = a.repo.CreateZhihuUser(c.Request.Context(), openID, "知乎探索者", "")
	}
	if err != nil {
		fail(c, err)
		return
	}

	// 合并游客轨迹
	if sid, cerr := c.Cookie(sessCookie); cerr == nil && sid != "" {
		guestID, found, _ := a.sessions.Get(c.Request.Context(), sid)
		if found && guestID != u.ID {
			if g, gerr := a.repo.GetUser(c.Request.Context(), guestID); gerr == nil && g.IsGuest {
				if merr := a.repo.MergeGuestInto(c.Request.Context(), guestID, u.ID); merr != nil {
					fail(c, merr)
					return
				}
			}
		}
		_ = a.sessions.Revoke(c.Request.Context(), sid)
	}
	sid, serr := a.sessions.Create(c.Request.Context(), u.ID)
	if serr != nil {
		fail(c, serr)
		return
	}
	setSessionCookie(c, sid, a.secure)
	ok(c, meView(u))
}

func (a *api) logout(c *gin.Context) {
	if sid, err := c.Cookie(sessCookie); err == nil {
		_ = a.sessions.Revoke(c.Request.Context(), sid)
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessCookie, "", -1, "/", "", a.secure, true)
	ok(c, map[string]any{"loggedOut": true})
}

func (a *api) me(c *gin.Context) {
	u, err := a.repo.GetUser(c.Request.Context(), userID(c))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, meView(u))
}

func meView(u *domain.User) map[string]any {
	sub := "未绑定知乎账号 · 可随时登录同步轨迹"
	if !u.IsGuest {
		sub = "已绑定知乎账号 · 轨迹自动保存"
	}
	return map[string]any{
		"userId": u.ID, "isGuest": u.IsGuest,
		"nickname": u.Nickname, "avatarUrl": u.AvatarURL, "subtitle": sub,
		"capabilities": map[string]bool{
			"canDraw": true, "canCollect": !u.IsGuest,
			"canSyncTrajectory": !u.IsGuest, "canManageTags": false, // 负向标签为二期 [需-13]
		},
	}
}

// ---------- 今日 ----------

func (a *api) getToday(c *gin.Context) {
	v, err := a.today.View(c.Request.Context(), userID(c))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, todayPayload(v, false))
}

type drawReq struct {
	Client string `json:"client"`
}

func (a *api) drawToday(c *gin.Context) {
	var req drawReq
	_ = c.ShouldBindJSON(&req)
	key := c.GetHeader("Idempotency-Key")

	v, err := a.today.Draw(c.Request.Context(), userID(c), key)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, todayPayload(v, v.IdempotentReplay))
}

func todayPayload(v any, replay bool) map[string]any {
	m := structToMap(v)
	if replay {
		m["idempotentReplay"] = true
	}
	// 剥离内部字段：cardId 仅用于服务层与幂等记录，客户端只认 cardNo
	if jd, ok := m["justDrawn"].(map[string]any); ok {
		delete(jd, "cardId")
	}
	return m
}

// ---------- 卡片 ----------

func parseCardNo(c *gin.Context) (int32, bool) {
	raw := c.Param("cardNo")
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 || n > 999999 {
		failWith(c, http.StatusBadRequest, CodeInvalidParam, "卡号无效")
		return 0, false
	}
	return int32(n), true
}

func (a *api) getCard(c *gin.Context) {
	no, valid := parseCardNo(c)
	if !valid {
		return
	}
	d, err := a.card.GetCard(c.Request.Context(), userID(c), no)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, d)
}

type voteReq struct {
	BlockID   int64  `json:"blockId"`
	OptionKey string `json:"optionKey"`
}

func (a *api) vote(c *gin.Context) {
	no, valid := parseCardNo(c)
	if !valid {
		return
	}
	var req voteReq
	if err := c.ShouldBindJSON(&req); err != nil || req.BlockID <= 0 {
		failWith(c, http.StatusBadRequest, CodeInvalidParam, "请求参数有误")
		return
	}
	res, err := a.card.Vote(c.Request.Context(), userID(c), no, req.BlockID, req.OptionKey)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

func (a *api) collect(c *gin.Context) {
	no, valid := parseCardNo(c)
	if !valid {
		return
	}
	on, err := a.card.ToggleCollect(c.Request.Context(), userID(c), no)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, map[string]any{"isCollected": on})
}

type progressReq struct {
	MaxPct  int16 `json:"maxPct"`
	DwellMs int64 `json:"dwellMs"`
}

func (a *api) saveProgress(c *gin.Context) {
	no, valid := parseCardNo(c)
	if !valid {
		return
	}
	var req progressReq
	if err := c.ShouldBindJSON(&req); err != nil {
		failWith(c, http.StatusBadRequest, CodeInvalidParam, "请求参数有误")
		return
	}
	if err := a.card.SaveProgress(c.Request.Context(), userID(c), no, req.MaxPct, req.DwellMs); err != nil {
		fail(c, err)
		return
	}
	ok(c, map[string]any{"saved": true, "maxPct": req.MaxPct})
}

// ---------- 卡片库 ----------

func (a *api) listCards(c *gin.Context) {
	grades := c.QueryArray("grade")
	var gs []domain.Grade
	for _, g := range grades {
		gr := domain.Grade(g)
		if !gr.Valid() {
			failWith(c, http.StatusBadRequest, CodeInvalidParam, "分级参数有误")
			return
		}
		gs = append(gs, gr)
	}
	limit := 20
	if l := c.Query("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > 30 {
			failWith(c, http.StatusBadRequest, CodeInvalidParam, "limit 超出范围")
			return
		}
		limit = n
	}
	var cursor int32
	if cur := c.Query("cursor"); cur != "" {
		n, err := strconv.Atoi(cur)
		if err != nil || n < 0 {
			failWith(c, http.StatusBadRequest, CodeInvalidCursor, "翻页参数失效")
			return
		}
		cursor = int32(n)
	}

	res, err := a.traj.Library(c.Request.Context(), userID(c), gs, cursor, limit)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

// ---------- 轨迹 ----------

func (a *api) trajectory(c *gin.Context) {
	res, err := a.traj.Trajectory(c.Request.Context(), userID(c))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

// sessionProbe 会话探测：始终 200，用 authed 字段表达是否已登录。
// 前端启动时用它决定路由，避免把正常未登录态显示成网络错误（BUG-4）。
func (a *api) sessionProbe(c *gin.Context) {
	sid, err := c.Cookie(sessCookie)
	if err != nil || sid == "" {
		ok(c, map[string]any{"authed": false})
		return
	}
	uid, found, gerr := a.sessions.Get(c.Request.Context(), sid)
	if gerr != nil || !found {
		ok(c, map[string]any{"authed": false})
		return
	}
	u, uerr := a.repo.GetUser(c.Request.Context(), uid)
	if uerr != nil {
		ok(c, map[string]any{"authed": false})
		return
	}
	ok(c, map[string]any{"authed": true, "me": meView(u)})
}
