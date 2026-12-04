package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

func TestZhihuAccountUpsertAndGet(t *testing.T) {
	ctx := context.Background()
	r, err := NewInMemory()
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	u, err := r.CreateGuest(ctx, "device-1")
	if err != nil {
		t.Fatalf("create guest: %v", err)
	}

	// 未绑定：必须是领域错误，而不是 sql.ErrNoRows
	if _, err := r.GetZhihuAccount(ctx, u.ID); !errors.Is(err, domain.ErrZhihuNotLinked) {
		t.Fatalf("err = %v, want ErrZhihuNotLinked", err)
	}

	exp := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	acc := domain.ZhihuAccount{
		UserID: u.ID, UID: "969570047710216200", HashID: "h1",
		Fullname: "小明", AvatarURL: "https://picx.zhimg.com/a.jpg",
		Headline: "一句话介绍", Description: "详细描述",
		AccessToken: "tok-1", TokenExpiresAt: exp,
	}
	if err := r.UpsertZhihuAccount(ctx, acc); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	got, err := r.GetZhihuAccount(ctx, u.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.UID != acc.UID || got.AccessToken != "tok-1" || got.Fullname != "小明" {
		t.Fatalf("account = %+v", got)
	}
	// uid 超过 JS 安全整数范围，必须原样保存
	if got.UID != "969570047710216200" {
		t.Fatalf("uid lost precision: %q", got.UID)
	}
	if !got.TokenExpiresAt.Equal(exp) {
		t.Fatalf("expires = %v, want %v", got.TokenExpiresAt, exp)
	}

	// 重复登录：覆盖令牌，不产生第二行
	acc.AccessToken = "tok-2"
	if err := r.UpsertZhihuAccount(ctx, acc); err != nil {
		t.Fatalf("re-upsert: %v", err)
	}
	got, _ = r.GetZhihuAccount(ctx, u.ID)
	if got.AccessToken != "tok-2" {
		t.Fatalf("token = %q, want tok-2", got.AccessToken)
	}
	var n int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM zhihu_accounts`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

func TestUpdateUserProfileKeepsExistingWhenEmpty(t *testing.T) {
	ctx := context.Background()
	r, err := NewInMemory()
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	u, err := r.CreateZhihuUser(ctx, "zhihu-1", "旧昵称", "https://old.jpg")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := r.UpdateUserProfile(ctx, u.ID, "新昵称", ""); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, err := r.GetUser(ctx, u.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Nickname != "新昵称" || got.AvatarURL != "https://old.jpg" {
		t.Fatalf("user = %+v", got)
	}
}
