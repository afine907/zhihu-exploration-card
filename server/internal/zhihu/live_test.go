package zhihu

import (
	"context"
	"errors"
	"os"
	"testing"
)

// TestLiveFollowees 打真实开放平台接口，验证内置 Access Secret 与请求头签名。
//
// 默认跳过（CI 不应依赖外网与真实凭证）：ZHIHU_LIVE=1 go test ./internal/zhihu -run TestLiveFollowees
// 注意：会消耗一次「知乎用户数据」接口额度。
func TestLiveFollowees(t *testing.T) {
	if os.Getenv("ZHIHU_LIVE") != "1" {
		t.Skip("set ZHIHU_LIVE=1 to run against the real Zhihu open platform")
	}
	c := New(ConfigFromEnv())
	if !c.Config().UserDataReady() {
		t.Skip("no access secret configured")
	}
	ctx := context.Background()

	// 不带 X-OAuth-Token 时，返回的是 Access Secret 所属账号自己的公开数据。
	got, err := c.Followees(ctx, "", 0, 2)
	if errors.Is(err, ErrRateLimited) {
		t.Skip("rate limited by upstream, retry later")
	}
	if err != nil {
		t.Fatalf("live followees: %v", err)
	}
	if len(got.Items) == 0 {
		t.Log("followees list is empty for this account")
	}
	for _, f := range got.Items {
		if f.Fullname == "" || f.URL == "" {
			t.Fatalf("unexpected followee payload: %+v", f)
		}
	}
	t.Logf("live followees ok: %d items, totals=%d", len(got.Items), got.Paging.Totals)
}
