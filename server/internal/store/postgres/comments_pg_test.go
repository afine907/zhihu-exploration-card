package postgres

import (
	"context"
	"testing"
)

// 与 SQLite 的评论重试／账号合并语义保持一致；有 PG_TEST_DSN 时执行。
func TestCommentsRetryAndMergePG(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	cardID := seedOneCard(t, r, 101)
	guest, err := r.CreateGuest(ctx, "comments-pg-guest")
	if err != nil {
		t.Fatal(err)
	}
	real, err := r.CreateZhihuUser(ctx, "comments-pg-real", "绑定的读者", "")
	if err != nil {
		t.Fatal(err)
	}
	first, err := r.InsertComment(ctx, guest.ID, cardID, "shared-key", "访客评论")
	if err != nil {
		t.Fatal(err)
	}
	retry, err := r.InsertComment(ctx, guest.ID, cardID, "shared-key", "重试不覆盖")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != retry.ID || retry.Body != "访客评论" {
		t.Fatal("评论幂等重试失败")
	}
	if _, err := r.InsertComment(ctx, real.ID, cardID, "shared-key", "正式账号评论"); err != nil {
		t.Fatal(err)
	}
	if err := r.MergeGuestInto(ctx, guest.ID, real.ID); err != nil {
		t.Fatal(err)
	}
	items, total, err := r.Comments(ctx, cardID, 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatal("合并不能丢失或复制评论")
	}
	for _, item := range items {
		if item.UserID != real.ID {
			t.Fatal("评论身份未合并")
		}
	}
}
