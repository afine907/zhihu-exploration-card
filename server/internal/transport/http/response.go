// Package httpapi 是 Gin 传输层：入参校验、鉴权、错误码映射，零业务逻辑。
package httpapi

import (
	"net/http"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	"github.com/gin-gonic/gin"
)

// Envelope 统一响应包（技术方案 4.0）。
type Envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	TraceID string `json:"traceId,omitempty"`
}

// 业务错误码（技术方案 4.4）。
const (
	CodeOK                 = 0
	CodeInvalidParam       = 40001
	CodeInvalidCursor      = 40002
	CodeUnauthenticated    = 40101
	CodeOAuthFailed        = 40102
	CodeOAuthStateInvalid  = 40103
	CodeGuestForbidden     = 40301
	CodeCardNotUnlocked    = 40302
	CodeZhihuNotLinked     = 40303
	CodeGuestDrawLimit     = 40304
	CodeCardNotFound       = 40401
	CodeInProgress         = 40901
	CodeAlreadyVoted       = 40902
	CodeTodayNotReady      = 40903
	CodePoolExhausted      = 40904
	CodeDailyDrawLimit     = 40905
	CodeIdemConflict       = 42201
	CodeRateLimited        = 42901
	CodeInternal           = 50000
	CodeUpstream           = 50201
	CodeZhihuNotConfigured = 50301
)

type errMapping struct {
	http int
	code int
	msg  string
}

// errTable 领域错误 → HTTP 状态 + 业务码的单点映射。
var errTable = map[error]errMapping{
	domain.ErrUnauthenticated: {http.StatusUnauthorized, CodeUnauthenticated, "登录状态已失效"},
	domain.ErrGuestForbidden:  {http.StatusForbidden, CodeGuestForbidden, "该功能需绑定知乎账号"},
	domain.ErrCardNotUnlocked: {http.StatusForbidden, CodeCardNotUnlocked, "这张卡还没抽到"},
	domain.ErrCardNotFound:    {http.StatusNotFound, CodeCardNotFound, "卡片不存在或已下架"},
	domain.ErrAlreadyVoted:    {http.StatusConflict, CodeAlreadyVoted, "已提交过选择"},
	domain.ErrTodayNotReady:   {http.StatusConflict, CodeTodayNotReady, "今日卡组尚未发布"},
	domain.ErrDailyDrawLimit:  {http.StatusConflict, CodeDailyDrawLimit, "今日已抽满 10 张，明天再来吧～"},
	domain.ErrGuestDrawLimit:  {http.StatusForbidden, CodeGuestDrawLimit, "登录知乎账号后可继续抽卡"},
	domain.ErrPoolExhausted:   {http.StatusConflict, CodePoolExhausted, "当前预设卡已探索完，已读内容可在我的轨迹回看"},
	domain.ErrIdemConflict:    {http.StatusUnprocessableEntity, CodeIdemConflict, "请求冲突，请重试"},
	domain.ErrIdemInProgress:  {http.StatusConflict, CodeInProgress, "操作处理中"},
	domain.ErrInvalidOption:   {http.StatusBadRequest, CodeInvalidParam, "请求参数有误"},
	domain.ErrInvalidParam:    {http.StatusBadRequest, CodeInvalidParam, "请求参数有误"},
	domain.ErrMergedAccount:   {http.StatusUnauthorized, CodeUnauthenticated, "登录状态已失效"},
	domain.ErrZhihuNotLinked:  {http.StatusForbidden, CodeZhihuNotLinked, "请先用知乎账号登录"},
	store.ErrDuplicateVote:    {http.StatusConflict, CodeAlreadyVoted, "已提交过选择"},
}

func ok(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Envelope{Code: CodeOK, Message: "ok", Data: data, TraceID: traceID(c)})
}

func fail(c *gin.Context, err error) {
	if m, found := errTable[err]; found {
		c.JSON(m.http, Envelope{Code: m.code, Message: m.msg, TraceID: traceID(c)})
		return
	}
	c.JSON(http.StatusInternalServerError, Envelope{
		Code: CodeInternal, Message: "服务异常，请稍后重试", TraceID: traceID(c),
	})
}

func failWith(c *gin.Context, status, code int, msg string) {
	c.JSON(status, Envelope{Code: code, Message: msg, TraceID: traceID(c)})
}

func traceID(c *gin.Context) string {
	if v, exists := c.Get(ctxTraceID); exists {
		if s, isStr := v.(string); isStr {
			return s
		}
	}
	return ""
}
