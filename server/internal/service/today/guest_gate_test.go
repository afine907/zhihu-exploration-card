package today

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// 游客免费额度：第 4 张必须被拦住，且览图里的 remaining 同步收敛，
// 否则界面会显示「还剩 N 张」却抽不动。
func TestGuestDrawLimitStopsAtThree(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-06", 20, 100)
	ctx := context.Background()
	u, err := r.CreateGuest(ctx, "gate-device")
	if err != nil {
		t.Fatalf("create guest: %v", err)
	}
	svc := newSvcAt(r, "2026-12-06")

	for i := 0; i < domain.GuestDrawLimit; i++ {
		v, derr := svc.Draw(ctx, u.ID, fmt.Sprintf("gate-%d", i))
		if derr != nil {
			t.Fatalf("guest draw %d: %v", i+1, derr)
		}
		if v.Remaining != domain.GuestDrawLimit-(i+1) {
			t.Fatalf("draw %d remaining=%d, want %d", i+1, v.Remaining, domain.GuestDrawLimit-(i+1))
		}
		if v.GuestDrawLimit != domain.GuestDrawLimit {
			t.Fatalf("draw %d guestDrawLimit=%d, want %d", i+1, v.GuestDrawLimit, domain.GuestDrawLimit)
		}
	}

	if _, err := svc.Draw(ctx, u.ID, "gate-over"); err != domain.ErrGuestDrawLimit {
		t.Fatalf("4th guest draw err=%v, want ErrGuestDrawLimit", err)
	}

	v, err := svc.View(ctx, u.ID)
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if v.DrawnCount != domain.GuestDrawLimit || v.Remaining != 0 || v.Reason != "login_required" {
		t.Fatalf("guest view = %+v, want drawn=%d remaining=0 reason=login_required", v, domain.GuestDrawLimit)
	}
	if v.DailyLimit != domain.DailyDrawLimit {
		t.Fatalf("dailyLimit=%d, want %d（游客额度不能改写每日总额度）", v.DailyLimit, domain.DailyDrawLimit)
	}
}

// 并发抢第 4 张：额度由发牌事务守住，恰好 GuestDrawLimit 次成功。
func TestGuestDrawLimitConcurrentExactlyThree(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-06", 20, 100)
	ctx := context.Background()
	u, err := r.CreateGuest(ctx, "gate-concurrent")
	if err != nil {
		t.Fatalf("create guest: %v", err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	successful := 0
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, derr := newSvcAt(r, "2026-12-06").Draw(ctx, u.ID, fmt.Sprintf("race-%d", i))
			mu.Lock()
			defer mu.Unlock()
			switch derr {
			case nil:
				successful++
			case domain.ErrGuestDrawLimit:
				// 预期：额度已经用完
			default:
				t.Errorf("unexpected %v", derr)
			}
		}(i)
	}
	wg.Wait()
	if successful != domain.GuestDrawLimit {
		t.Fatalf("successful draws=%d, want %d", successful, domain.GuestDrawLimit)
	}
}

// 已绑定知乎的正式账号完全不受游客额度影响：仍可抽满每日上限。
func TestBoundUserIgnoresGuestDrawLimit(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-06", 20, 100)
	ctx := context.Background()
	u, err := r.CreateZhihuUser(ctx, "zhihu:gate-bound", "已绑定的读者", "")
	if err != nil {
		t.Fatalf("create zhihu user: %v", err)
	}
	svc := newSvcAt(r, "2026-12-06")
	for i := 0; i < domain.DailyDrawLimit; i++ {
		if _, derr := svc.Draw(ctx, u.ID, fmt.Sprintf("bound-%d", i)); derr != nil {
			t.Fatalf("bound draw %d: %v", i+1, derr)
		}
	}
	if _, err := svc.Draw(ctx, u.ID, "bound-over"); err != domain.ErrDailyDrawLimit {
		t.Fatalf("11th draw err=%v, want ErrDailyDrawLimit", err)
	}
	v, err := svc.View(ctx, u.ID)
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if v.GuestDrawLimit != 0 {
		t.Fatalf("bound user guestDrawLimit=%d, want 0（该字段只对游客下发）", v.GuestDrawLimit)
	}
}

// 登录合并：游客抽的卡跟着走，额度立刻恢复为每日上限。
func TestGuestDrawsSurviveMergeAndQuotaRestored(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-06", 20, 100)
	ctx := context.Background()
	guest, err := r.CreateGuest(ctx, "merge-device")
	if err != nil {
		t.Fatalf("create guest: %v", err)
	}
	svc := newSvcAt(r, "2026-12-06")
	for i := 0; i < domain.GuestDrawLimit; i++ {
		if _, derr := svc.Draw(ctx, guest.ID, fmt.Sprintf("merge-%d", i)); derr != nil {
			t.Fatalf("guest draw %d: %v", i+1, derr)
		}
	}
	if _, err := r.CreateZhihuUser(ctx, "zhihu:merge-target", "合并目标", ""); err != nil {
		t.Fatalf("create zhihu user: %v", err)
	}
	realUser, err := r.GetUserByZhihuOpenID(ctx, "zhihu:merge-target")
	if err != nil {
		t.Fatalf("get zhihu user: %v", err)
	}
	if err := r.MergeGuestInto(ctx, guest.ID, realUser.ID); err != nil {
		t.Fatalf("merge: %v", err)
	}

	v, err := svc.View(ctx, realUser.ID)
	if err != nil {
		t.Fatalf("view after merge: %v", err)
	}
	if v.DrawnCount != domain.GuestDrawLimit {
		t.Fatalf("merged drawnCount=%d, want %d（登录不能丢卡）", v.DrawnCount, domain.GuestDrawLimit)
	}
	if v.Remaining != domain.DailyDrawLimit-domain.GuestDrawLimit || v.GuestDrawLimit != 0 {
		t.Fatalf("merged view = %+v, want remaining=%d guestDrawLimit=0", v, domain.DailyDrawLimit-domain.GuestDrawLimit)
	}
	if _, err := svc.Draw(ctx, realUser.ID, "after-merge"); err != nil {
		t.Fatalf("draw after merge: %v", err)
	}
}

// 幂等重放必须排在游客额度判断之前：第 3 张成功后用同一个 key 重试，
// 客户端要拿回那张卡，而不是 40304。
func TestGuestReplayAfterLimitStillSucceeds(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-06", 20, 100)
	ctx := context.Background()
	u, err := r.CreateGuest(ctx, "replay-device")
	if err != nil {
		t.Fatalf("create guest: %v", err)
	}
	svc := newSvcAt(r, "2026-12-06")
	for i := 0; i < domain.GuestDrawLimit; i++ {
		if _, derr := svc.Draw(ctx, u.ID, fmt.Sprintf("replay-%d", i)); derr != nil {
			t.Fatalf("draw %d: %v", i+1, derr)
		}
	}

	v, err := svc.Draw(ctx, u.ID, "replay-2") // 第 3 张的 key
	if err != nil {
		t.Fatalf("replay 3rd draw: %v", err)
	}
	if !v.IdempotentReplay || v.DrawnCount != domain.GuestDrawLimit || v.JustDrawn == nil {
		t.Fatalf("replay = %+v, want idempotent replay with drawn=%d", v, domain.GuestDrawLimit)
	}
	// 换新 key 仍然被额度拦下
	if _, err := svc.Draw(ctx, u.ID, "replay-new"); err != domain.ErrGuestDrawLimit {
		t.Fatalf("new key err=%v, want ErrGuestDrawLimit", err)
	}
}

// 池子先抽空时，报「已探索完」而不是「去登录」——登录也救不了。
func TestGuestPoolExhaustedBeatsGuestLimit(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-06", 2, 100) // 池子只有 2 张，小于游客额度
	ctx := context.Background()
	u, err := r.CreateGuest(ctx, "pool-first")
	if err != nil {
		t.Fatalf("create guest: %v", err)
	}
	svc := newSvcAt(r, "2026-12-06")
	for i := 0; i < 2; i++ {
		if _, derr := svc.Draw(ctx, u.ID, fmt.Sprintf("pool-%d", i)); derr != nil {
			t.Fatalf("draw %d: %v", i+1, derr)
		}
	}
	if _, err := svc.Draw(ctx, u.ID, "pool-over"); err != domain.ErrPoolExhausted {
		t.Fatalf("err=%v, want ErrPoolExhausted（登录也抽不到，不该推去登录）", err)
	}
}

// 产品决策（已确认）：合并时不按每日额度截断——宁可当天超额发卡，
// 也不让用户刚抽到的卡在登录后凭空消失。
//
// 触发路径只有「登录状态抽满 10 张 → 登出 → 换 deviceId 当游客 → 再抽 3 张 → 登录」，
// 正常游客→登录不会超额。这里钉住两点：合并不丢卡（并集），且超额后额度按 0 处理。
func TestMergeKeepsAllGuestDrawsEvenOverDailyLimit(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-06", 30, 100)
	ctx := context.Background()
	svc := newSvcAt(r, "2026-12-06")

	realUser, err := r.CreateZhihuUser(ctx, "zhihu:over-quota", "已绑定的读者", "")
	if err != nil {
		t.Fatalf("create zhihu user: %v", err)
	}
	for i := 0; i < domain.DailyDrawLimit; i++ {
		if _, derr := svc.Draw(ctx, realUser.ID, fmt.Sprintf("real-%d", i)); derr != nil {
			t.Fatalf("real draw %d: %v", i+1, derr)
		}
	}

	guest, err := r.CreateGuest(ctx, "over-quota-device")
	if err != nil {
		t.Fatalf("create guest: %v", err)
	}
	for i := 0; i < domain.GuestDrawLimit; i++ {
		if _, derr := svc.Draw(ctx, guest.ID, fmt.Sprintf("guest-%d", i)); derr != nil {
			t.Fatalf("guest draw %d: %v", i+1, derr)
		}
	}

	realDraws, err := r.UserDrawsByDate(ctx, realUser.ID, "2026-12-06")
	if err != nil {
		t.Fatalf("real draws: %v", err)
	}
	guestDraws, err := r.UserDrawsByDate(ctx, guest.ID, "2026-12-06")
	if err != nil {
		t.Fatalf("guest draws: %v", err)
	}
	seen := make(map[int64]bool, len(realDraws))
	for _, d := range realDraws {
		seen[d.CardID] = true
	}
	union := len(realDraws)
	for _, d := range guestDraws {
		if !seen[d.CardID] {
			union++
		}
	}

	if err := r.MergeGuestInto(ctx, guest.ID, realUser.ID); err != nil {
		t.Fatalf("merge: %v", err)
	}
	v, err := svc.View(ctx, realUser.ID)
	if err != nil {
		t.Fatalf("view after merge: %v", err)
	}
	if v.DrawnCount != union {
		t.Fatalf("merged drawnCount=%d, want %d（合并是并集，不能丢任何一张）", v.DrawnCount, union)
	}
	if v.DrawnCount < domain.DailyDrawLimit {
		t.Fatalf("merged drawnCount=%d, 已在当日上限之上却缩水了", v.DrawnCount)
	}
	if v.Remaining != 0 || v.Reason != "daily_limit" {
		t.Fatalf("merged view = %+v, want remaining=0 reason=daily_limit", v)
	}
}
