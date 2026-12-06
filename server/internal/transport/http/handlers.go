package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/service/today"
	"github.com/afine907/zhihu-exploration-card/server/internal/service/trajectory"
	"github.com/gin-gonic/gin"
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
	v := meView(u)
	if acc, aerr := a.repo.GetZhihuAccount(c.Request.Context(), u.ID); aerr == nil {
		v["zhihuLinked"] = true
		v["zhihuProfile"] = profileView(*acc)
	} else {
		v["zhihuLinked"] = false
	}
	ok(c, v)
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

// justDrawnResp 对外的「本次抽到」信息：不含内部 cardId。
type justDrawnResp struct {
	CardNo      int32  `json:"cardNo"`
	CardNoLabel string `json:"cardNoLabel"`
	DrawSeq     int    `json:"drawSeq"`
	Title       string `json:"title"`
}

// todayResp 是 /today 与 /draw 的对外响应体。
//
// 为什么是结构体而不是 map：原实现 structToMap 会做 Marshal→Unmarshal→Marshal 三趟序列化，
// 20 张卡时单请求约 11 KB，多出来的两趟纯属浪费。结构体直接交给 c.JSON 只序列化一次。
// 与 service.View 的唯一差异是不暴露 justDrawn.cardId（内部字段）。
type todayResp struct {
	BizDate          string            `json:"bizDate"`
	DrawState        string            `json:"drawState"`
	PoolSize         int               `json:"poolSize"`
	DrawnCount       int               `json:"drawnCount"`
	Remaining        int               `json:"remaining"`
	DrawnCards       []today.DrawnCard `json:"drawnCards"`
	JustDrawn        *justDrawnResp    `json:"justDrawn"`
	CardBack         today.CardBack    `json:"cardBack"`
	NextResetAt      string            `json:"nextResetAt"`
	NextReadyAt      string            `json:"nextReadyAt,omitempty"`
	DailyLimit       int               `json:"dailyLimit"`
	AvailableCount   int               `json:"availableCount"`
	Reason           string            `json:"reason,omitempty"`
	DailyLimit       int               `json:"dailyLimit"`
	AvailableCount   int               `json:"availableCount"`
	IdempotentReplay bool              `json:"idempotentReplay,omitempty"`
}

func todayPayload(v *today.View, replay bool) *todayResp {
	resp := &todayResp{
		BizDate:          v.BizDate,
		DrawState:        v.DrawState,
		PoolSize:         v.PoolSize,
		DrawnCount:       v.DrawnCount,
		Remaining:        v.Remaining,
		DrawnCards:       v.DrawnCards,
		CardBack:         v.CardBack,
		NextResetAt:      v.NextResetAt,
		NextReadyAt:      v.NextReadyAt,
		DailyLimit:       v.DailyLimit,
		AvailableCount:   v.AvailableCount,
		Reason:           v.Reason,
		DailyLimit:       v.DailyLimit,
		AvailableCount:   v.AvailableCount,
		IdempotentReplay: replay,
	}
	if v.JustDrawn != nil {
		resp.JustDrawn = &justDrawnResp{
			CardNo:      v.JustDrawn.CardNo,
			CardNoLabel: v.JustDrawn.CardNoLabel,
			DrawSeq:     v.JustDrawn.DrawSeq,
			Title:       v.JustDrawn.Title,
		}
	}
	return resp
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
	// 分页参数：非法值一律钳制到合法区间（不 400，保持老客户端兼容）。
	limit := trajectory.DefaultTrajectoryLimit
	if raw := c.Query("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	var cursor int64
	if raw := c.Query("cursor"); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
			cursor = n
		}
	}

	res, err := a.traj.Trajectory(c.Request.Context(), userID(c), cursor, limit)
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

func (a *api) openReading(c *gin.Context) {
	no, valid := parseCardNo(c)
	if !valid {
		return
	}
	d, err := a.card.OpenReading(c.Request.Context(), userID(c), no)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, d)
}
