package card

import (
	"context"
	"fmt"
	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"strings"
	"testing"
)

func TestCommentRetryAndPaging(t *testing.T) {
	r, svc, uid := setup(t)
	seedPublished(t, r, 42)
	ctx := context.Background()
	first, err := svc.AddComment(ctx, uid, 42, "retry-key", "  体液如何传递压力？  ")
	if err != nil {
		t.Fatal(err)
	}
	retry, err := svc.AddComment(ctx, uid, 42, "retry-key", "超时后重试")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != retry.ID || retry.Body != "体液如何传递压力？" {
		t.Fatal("重试不应新增或覆盖已发布的评论")
	}
	for i := 0; i < 24; i++ {
		if _, err := svc.AddComment(ctx, uid, 42, fmt.Sprintf("key-%d", i), "想再追问一句"); err != nil {
			t.Fatal(err)
		}
	}
	page, err := svc.Comments(ctx, uid, 42, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 25 || len(page.Items) != 20 || page.NextCursor == nil {
		t.Fatal("第一页与总数不正确")
	}
	next, err := svc.Comments(ctx, uid, 42, *page.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Items) != 5 || next.NextCursor != nil {
		t.Fatal("第二页不正确")
	}
	for _, item := range page.Items {
		if !item.IsMine {
			t.Fatal("本人标记缺失")
		}
	}
	other, err := r.CreateGuest(ctx, "other-comment-reader")
	if err != nil {
		t.Fatal(err)
	}
	view, err := svc.Comments(ctx, other.ID, 42, 0)
	if err != nil {
		t.Fatal(err)
	}
	if view.Items[0].IsMine {
		t.Fatal("不能将别人的评论标为本人")
	}
}

func TestCommentsRespectUnlockAndLength(t *testing.T) {
	r, svc, uid := setup(t)
	id := seedPublished(t, r, 42)
	ctx := context.Background()
	for _, body := range []string{" ", strings.Repeat("字", 501)} {
		if _, err := svc.AddComment(ctx, uid, 42, "validation", body); err != domain.ErrInvalidParam {
			t.Fatalf("invalid body err=%v", err)
		}
	}
	if err := r.PutPoolEntry(ctx, "2026-12-05", 1, id, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PublishPool(ctx, "2026-12-05"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddComment(ctx, uid, 42, "locked", "提前评论"); err != domain.ErrCardNotUnlocked {
		t.Fatalf("未解锁不应可评论: %v", err)
	}
	if _, err := svc.Comments(ctx, uid, 42, 0); err != domain.ErrCardNotUnlocked {
		t.Fatalf("未解锁不应可读评论: %v", err)
	}
}

func TestGuestCommentsMergeWithoutLoss(t *testing.T) {
	r, svc, uid := setup(t)
	seedPublished(t, r, 42)
	ctx := context.Background()
	real, err := r.CreateZhihuUser(ctx, "comment-merge-user", "已绑定的读者", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddComment(ctx, uid, 42, "same-key", "访客时的追问"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddComment(ctx, real.ID, 42, "same-key", "登录后的发现"); err != nil {
		t.Fatal(err)
	}
	if err := r.MergeGuestInto(ctx, uid, real.ID); err != nil {
		t.Fatal(err)
	}
	view, err := svc.Comments(ctx, real.ID, 42, 0)
	if err != nil {
		t.Fatal(err)
	}
	if view.Total != 2 {
		t.Fatal("合并不能丢失或复制评论")
	}
	for _, item := range view.Items {
		if !item.IsMine || item.Author != "已绑定的读者" {
			t.Fatal("评论应随账号合并更新本人身份")
		}
	}
}
