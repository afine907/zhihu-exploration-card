package httpapi

import "testing"

func TestCommentOverHTTPPersistsAndDoesNotDuplicate(t *testing.T) {
	e := newEnv(t, "2026-12-05", 1)
	e.guestLogin(t)
	status, _ := e.do(t, "GET", "/api/v1/cards/42/comments", "", nil)
	if status != 403 {
		t.Fatalf("未抽卡不能读取评论: %d", status)
	}
	e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`, map[string]string{"Idempotency-Key": "comment-draw"})
	for i := 0; i < 2; i++ {
		status, result := e.do(t, "POST", "/api/v1/cards/42/comments", `{"body":"想了解鱼鳔如何适应深水"}`, map[string]string{"Idempotency-Key": "comment-retry"})
		if status != 200 {
			t.Fatalf("POST评论: %d %v", status, result)
		}
	}
	status, result := e.do(t, "GET", "/api/v1/cards/42/comments", "", nil)
	if status != 200 || num(data(result), "total") != 1 {
		t.Fatalf("GET评论不应重复: %d %v", status, result)
	}
	items := data(result)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["body"] != "想了解鱼鳔如何适应深水" {
		t.Fatal("评论内容未保留")
	}
}
