package today

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

func newTestRepo(t *testing.T) *sqlitestore.Repo {
	t.Helper()
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatalf("init sqlite repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

// newReader 造一个已绑定知乎的正式账号：每日 10 张额度，不受游客 3 张免费额度影响。
// 下面这些用例验证的是发牌与额度语义本身，游客额度另有 guest_gate_test.go 覆盖。
func newReader(r *sqlitestore.Repo, device string) (*domain.User, error) {
	return r.CreateZhihuUser(context.Background(), "zhihu:"+device, "读者", "")
}

// seedPool 造一个 size 张卡的当日池，卡号从 baseNo 起。
func seedPool(t *testing.T, r *sqlitestore.Repo, bizDate string, size int, baseNo int32) []int64 {
	t.Helper()
	var ids []int64
	for i := 0; i < size; i++ {
		no := baseNo + int32(i)
		id, err := r.SeedCard(sqlitestore.SeedCard{
			CardNo: no, Status: domain.CardApproved, Grade: domain.GradeVerified,
			Title: "测试卡 " + itoa32(no), Summary: "摘要", Discipline: "认知科学",
			ReadingMinutes: 3, Verifier: "知乎专业编辑部", SourceCount: 2,
		})
		if err != nil {
			t.Fatalf("seed card: %v", err)
		}
		if err := r.PutPoolEntry(context.Background(), bizDate, int16(i+1), id, 1); err != nil {
			t.Fatalf("put pool: %v", err)
		}
		ids = append(ids, id)
	}
	// 日切发布：编排入池会把卡置为 scheduled，必须再发布才可发牌（BUG-1）
	if _, err := r.PublishPool(context.Background(), bizDate); err != nil {
		t.Fatalf("publish pool: %v", err)
	}
	return ids
}

// newSvcAt 用固定时钟构造服务，避免测试依赖真实日期（日切边界 00:00）。
func newSvcAt(r *sqlitestore.Repo, bizDate string) *Svc {
	t, err := time.Parse(time.RFC3339, bizDate+"T10:00:00+08:00")
	if err != nil {
		panic(err)
	}
	return New(r).WithClock(func() time.Time { return t })
}

func itoa32(n int32) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// 核心用例：连续抽 5 次，得到 5 张互不相同的卡，正好覆盖当日池；第 6 次返回池空。
func TestDrawFiveDistinctCardsThenExhausted(t *testing.T) {
	r := newTestRepo(t)
	const bizDate = "2026-12-04"
	ids := seedPool(t, r, bizDate, 5, 42)
	u, err := newReader(r, "dev-1")
	if err != nil {
		t.Fatal(err)
	}

	svc := newSvcAt(r, bizDate)
	seen := map[int64]bool{}
	for i := 0; i < 5; i++ {
		view, err := svc.Draw(context.Background(), u.ID, "key-"+itoa32(int32(i)))
		if err != nil {
			t.Fatalf("draw #%d: %v", i+1, err)
		}
		if view.JustDrawn == nil {
			t.Fatalf("draw #%d: justDrawn is nil", i+1)
		}
		if seen[view.JustDrawn.CardID] {
			t.Fatalf("draw #%d: duplicate card id %d", i+1, view.JustDrawn.CardID)
		}
		seen[view.JustDrawn.CardID] = true
		if view.DrawnCount != i+1 {
			t.Fatalf("draw #%d: want drawnCount %d, got %d", i+1, i+1, view.DrawnCount)
		}
		if view.Remaining != 5-(i+1) {
			t.Fatalf("draw #%d: want remaining %d, got %d", i+1, 5-(i+1), view.Remaining)
		}
	}

	if len(seen) != len(ids) {
		t.Fatalf("covered %d cards, want %d", len(seen), len(ids))
	}
	for _, id := range ids {
		if !seen[id] {
			t.Fatalf("card %d never handed out", id)
		}
	}
	if view, _ := svc.View(context.Background(), u.ID); domain.DrawState(view.DrawState) != domain.StateExhausted {
		t.Fatalf("want exhausted, got %s", view.DrawState)
	}
	if _, err := svc.Draw(context.Background(), u.ID, "key-6"); err != domain.ErrPoolExhausted {
		t.Fatalf("want ErrPoolExhausted, got %v", err)
	}
}

// 幂等：同一 Idempotency-Key 重放不得多消耗一张卡（网络重试场景，见 5.2）。
func TestDrawIdempotentReplayDoesNotConsumeExtra(t *testing.T) {
	r := newTestRepo(t)
	const bizDate = "2026-12-04"
	seedPool(t, r, bizDate, 5, 42)
	u, _ := newReader(r, "dev-1")
	svc := newSvcAt(r, bizDate)

	first, err := svc.Draw(context.Background(), u.ID, "same-key")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Draw(context.Background(), u.ID, "same-key")
	if err != nil {
		t.Fatal(err)
	}
	if second.DrawnCount != first.DrawnCount {
		t.Fatalf("idempotent replay changed drawnCount: %d -> %d", first.DrawnCount, second.DrawnCount)
	}
	if second.JustDrawn.CardID != first.JustDrawn.CardID {
		t.Fatalf("idempotent replay returned different card: %d -> %d",
			first.JustDrawn.CardID, second.JustDrawn.CardID)
	}
	if !second.IdempotentReplay {
		t.Fatal("expected idempotentReplay=true on replay")
	}
	if first.IdempotentReplay {
		t.Fatal("first call must not be flagged as replay")
	}
}

// 不同 key 的连续抽卡必须得到不同卡（连抽的语义基础，见 2.3）。
func TestDrawNewKeyGetsNextCard(t *testing.T) {
	r := newTestRepo(t)
	const bizDate = "2026-12-04"
	ids := seedPool(t, r, bizDate, 5, 42)
	u, _ := newReader(r, "dev-1")
	svc := newSvcAt(r, bizDate)

	a, _ := svc.Draw(context.Background(), u.ID, "k1")
	b, _ := svc.Draw(context.Background(), u.ID, "k2")
	if a.JustDrawn.CardID == b.JustDrawn.CardID {
		t.Fatal("different keys must yield different cards")
	}
	// 第二张必须仍在当日池内（顺序可洗牌，但不能发池外的卡）
	inPool := false
	for _, id := range ids {
		if id == b.JustDrawn.CardID {
			inPool = true
			break
		}
	}
	if !inPool {
		t.Fatalf("second card %d not in pool %v", b.JustDrawn.CardID, ids)
	}
}

// 不同账号的首张卡应当不同：发牌顺序按 (userID, bizDate) 洗牌，而不是全站统一 seq 顺序。
func TestDrawOrderDiffersPerUser(t *testing.T) {
	r := newTestRepo(t)
	const bizDate = "2026-12-04"
	seedPool(t, r, bizDate, 20, 101)
	svc := newSvcAt(r, bizDate)

	first := map[int64]bool{}
	for i := 0; i < 5; i++ {
		u, err := r.CreateGuest(context.Background(), "dev-order-"+itoa32(int32(i)))
		if err != nil {
			t.Fatal(err)
		}
		v, err := svc.Draw(context.Background(), u.ID, "k1")
		if err != nil {
			t.Fatal(err)
		}
		first[v.JustDrawn.CardID] = true
	}
	if len(first) < 2 {
		t.Fatalf("5 个账号的首张卡完全相同（%v），发牌顺序没有按用户区分", first)
	}
}

// 未编排（池空）→ 40903 对应的 ErrTodayNotReady，而不是池空 40904。
func TestDrawNotReadyVsExhausted(t *testing.T) {
	r := newTestRepo(t)
	u, _ := newReader(r, "dev-1")
	svc := newSvcAt(r, "2026-12-04")

	if _, err := svc.Draw(context.Background(), u.ID, "k1"); err != domain.ErrTodayNotReady {
		t.Fatalf("empty pool should be ErrTodayNotReady, got %v", err)
	}
}

// 并发：多端同时抽卡，总数不能超过池容量，且不得重复发同一张卡（见 5.3）。
func TestDrawConcurrentNoDuplicateNoOverdraw(t *testing.T) {
	r := newTestRepo(t)
	const bizDate = "2026-12-04"
	seedPool(t, r, bizDate, 5, 42)
	u, _ := newReader(r, "dev-1")
	svc := newSvcAt(r, bizDate)

	const goroutines = 12 // 故意超过池容量
	var wg sync.WaitGroup
	var mu sync.Mutex
	gotCards := map[int64]int{}
	exhausted, otherErr := 0, 0

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func(i int) {
			defer wg.Done()
			v, err := svc.Draw(context.Background(), u.ID, "k-"+itoa32(int32(i)))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				gotCards[v.JustDrawn.CardID]++
			case err == domain.ErrPoolExhausted:
				exhausted++
			default:
				otherErr++
				t.Logf("unexpected err: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if otherErr != 0 {
		t.Fatalf("want 0 unexpected errors, got %d", otherErr)
	}
	if len(gotCards) != 5 {
		t.Fatalf("want 5 distinct cards handed out, got %d", len(gotCards))
	}
	for id, n := range gotCards {
		if n != 1 {
			t.Fatalf("card %d handed out %d times, want exactly 1", id, n)
		}
	}
	if exhausted != goroutines-5 {
		t.Fatalf("want %d exhausted responses, got %d", goroutines-5, exhausted)
	}
	// 最终状态与 DB 一致
	view, _ := svc.View(context.Background(), u.ID)
	if view.DrawnCount != 5 || view.Remaining != 0 || domain.DrawState(view.DrawState) != domain.StateExhausted {
		t.Fatalf("final state wrong: drawn=%d remaining=%d state=%s",
			view.DrawnCount, view.Remaining, view.DrawState)
	}
}

// View 在未抽卡时不得泄露池内任何卡片内容（技术方案 3.3.1 规则 1）。
func TestViewFreshLeaksNothing(t *testing.T) {
	r := newTestRepo(t)
	const bizDate = "2026-12-04"
	seedPool(t, r, bizDate, 5, 42)
	u, _ := newReader(r, "dev-1")
	svc := newSvcAt(r, bizDate)

	v, err := svc.View(context.Background(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if domain.DrawState(v.DrawState) != domain.StateFresh {
		t.Fatalf("want fresh, got %s", v.DrawState)
	}
	if len(v.DrawnCards) != 0 {
		t.Fatalf("fresh view must not contain drawn cards, got %d", len(v.DrawnCards))
	}
	if v.CardBack.CardNoLabel != "NO. ???" {
		t.Fatalf("cardBack must not leak real card no, got %q", v.CardBack.CardNoLabel)
	}
}

// 撤稿卡不参与发牌（5.4：JOIN status=published 天然跳过）。
func TestDrawSkipsWithdrawnCard(t *testing.T) {
	r := newTestRepo(t)
	const bizDate = "2026-12-04"
	ids := seedPool(t, r, bizDate, 3, 42)
	u, _ := newReader(r, "dev-1")
	if err := r.SetCardStatus(context.Background(), ids[1], domain.CardWithdrawn); err != nil {
		t.Fatal(err)
	}
	svc := newSvcAt(r, bizDate)

	// 池里 ids[1] 被撤稿，实际可发 2 张；顺序按用户洗牌，但只能是这两张
	v1, err := svc.Draw(context.Background(), u.ID, "k1")
	if err != nil {
		t.Fatal(err)
	}
	v2, err := svc.Draw(context.Background(), u.ID, "k2")
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]bool{v1.JustDrawn.CardID: true, v2.JustDrawn.CardID: true}
	if len(got) != 2 || !got[ids[0]] || !got[ids[2]] {
		t.Fatalf("want exactly cards %d and %d (withdrawn one skipped), got %v", ids[0], ids[2], got)
	}
	// 池容量应反映可用卡数（撤稿收缩，5.4 注明的动态 poolSize）
	if v2.PoolSize != 2 {
		t.Fatalf("want poolSize 2 after withdrawal, got %d", v2.PoolSize)
	}
	if v2.Remaining != 0 || domain.DrawState(v2.DrawState) != domain.StateExhausted {
		t.Fatalf("want exhausted after 2 draws, got remaining=%d state=%s", v2.Remaining, v2.DrawState)
	}
}

// 未登录/不存在用户 → ErrUnauthenticated，不得 panic。
func TestDrawUnknownUser(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-04", 2, 42)
	svc := newSvcAt(r, "2026-12-04")
	if _, err := svc.Draw(context.Background(), 999999, "k1"); err != domain.ErrUnauthenticated {
		t.Fatalf("want ErrUnauthenticated, got %v", err)
	}
}

// clock 注入：日切后 drawnCount 归零，昨日卡组不阻塞今日（假设 A2/A10）。
func TestBizDateRolloverResetsDailyState(t *testing.T) {
	r := newTestRepo(t)
	u, _ := newReader(r, "dev-1")

	// 第一天：3 张池，抽满
	seedPool(t, r, "2026-12-04", 3, 42)
	svc := newSvcAt(r, "2026-12-04")
	for i := 0; i < 3; i++ {
		if _, err := svc.Draw(context.Background(), u.ID, "d1-"+itoa32(int32(i))); err != nil {
			t.Fatalf("day1 draw %d: %v", i, err)
		}
	}

	// 第二天：新池 2 张，状态应回到 fresh
	seedPool(t, r, "2026-12-05", 2, 100)
	svc2 := newSvcAt(r, "2026-12-05")
	v, err := svc2.View(context.Background(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if domain.DrawState(v.DrawState) != domain.StateFresh {
		t.Fatalf("want fresh on new day, got %s", v.DrawState)
	}
	if v.PoolSize != 2 || v.Remaining != 2 {
		t.Fatalf("want pool 2 remaining 2, got pool %d remaining %d", v.PoolSize, v.Remaining)
	}
}

// 日切边界：Asia/Shanghai 自然日 0 点，而不是旧的 04:00。
func TestBizDateCutAtMidnight(t *testing.T) {
	cases := []struct {
		now     string
		bizDate string
		resetAt string
	}{
		// 旧规则下 04:00 前算前一天；新规则下已进入新一天。
		{"2026-12-05T00:00:00+08:00", "2026-12-05", "2026-12-06T00:00:00+08:00"},
		{"2026-12-04T23:59:59+08:00", "2026-12-04", "2026-12-05T00:00:00+08:00"},
		{"2026-12-04T10:00:00+08:00", "2026-12-04", "2026-12-05T00:00:00+08:00"},
		{"2026-12-04T16:00:00Z", "2026-12-05", "2026-12-06T00:00:00+08:00"},
	}
	for _, tc := range cases {
		at, err := time.Parse(time.RFC3339, tc.now)
		if err != nil {
			t.Fatalf("parse %s: %v", tc.now, err)
		}
		svc := New(nil).WithClock(func() time.Time { return at })
		if got := svc.BizDate(); got != tc.bizDate {
			t.Fatalf("BizDate(%s) = %s, want %s", tc.now, got, tc.bizDate)
		}
		if got := svc.NextResetAt().Format(time.RFC3339); got != tc.resetAt {
			t.Fatalf("NextResetAt(%s) = %s, want %s", tc.now, got, tc.resetAt)
		}
	}
}
