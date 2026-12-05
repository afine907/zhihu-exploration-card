package httpapi

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
)

func (a *api) comments(c *gin.Context) {
	no, valid := parseCardNo(c)
	if !valid {
		return
	}
	var cursor int64
	if raw := c.Query("cursor"); raw != "" {
		var err error
		cursor, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || cursor < 0 {
			failWith(c, http.StatusBadRequest, CodeInvalidCursor, "翻页参数失效")
			return
		}
	}
	result, err := a.card.Comments(c.Request.Context(), userID(c), no, cursor)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, result)
}

func (a *api) addComment(c *gin.Context) {
	no, valid := parseCardNo(c)
	if !valid {
		return
	}
	var request struct {
		Body string `json:"body"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		failWith(c, http.StatusBadRequest, CodeInvalidParam, "请输入1至500字的评论")
		return
	}
	item, err := a.card.AddComment(c.Request.Context(), userID(c), no, c.GetHeader("Idempotency-Key"), request.Body)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, item)
}
