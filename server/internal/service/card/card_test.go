package card

import (
	"context"
	"testing"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

func setup(t *testing.T) (*sqlitestore.Repo, *Svc, int64) {
	t.Helper()
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	u, err := r.CreateGuest(context.Background(), "dev-card")
	if err != nil {
		t.Fatal(err)
	}
	return r, New(r), u.ID
}

func seedPublished(t *testing.T, r *sqlitestore.Repo, no int32) int64 {
	t.Helper()
	id, err := r.SeedCard(sqlitestore.SeedCard{
		CardNo: no, Status: domain.CardPublished, Grade: domain.GradeVerified,
		Title: "心流与 4% 挑战阈值", Summary: "摘要", Discipline: "认知科学",
		ReadingMinutes: 3, Verifier: "知乎专业编辑部", SourceCount: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// 越权核心用例：当日池内但用户还没抽到的卡，不得通过 cardNo 枚举读到正文。
// 对应技术方案 3.5 越权防护 + 错误码 40302。
func TestGetCardRejectsUndrawnPoolCard(t *testing.T) {
	r, svc, uid := setup(t)
	cardID := seedPublished(t, r, 43)
	if err := r.PutPoolEntry(context.Background(), "2026-12-04", 1, cardID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PublishPool(context.Background(), "2026-12-04"); err != nil {
		t.Fatal(err)
	}

	_, err := svc.GetCard(context.Background(), uid, 43)
	if err != domain.ErrCardNotUnlocked {
		t.Fatalf("want ErrCardNotUnlocked for undrawn pool card, got %v", err)
	}
}

// 已抽到的卡可读。
func TestGetCardAllowsDrawnCard(t *testing.T) {
	r, svc, uid := setup(t)
	cardID := seedPublished(t, r, 42)
	if _, err := r.InsertDraw(context.Background(), uid, "2026-12-04", cardID, 1, nowUTC(), "h5"); err != nil {
		t.Fatal(err)
	}

	got, err := svc.GetCard(context.Background(), uid, 42)
	if err != nil {
		t.Fatalf("drawn card must be readable: %v", err)
	}
	if got.CardNo != 42 || got.Title == "" {
		t.Fatalf("unexpected card payload: %+v", got)
	}
	if got.CardNoLabel != "NO. 042" {
		t.Fatalf("want NO. 042, got %q", got.CardNoLabel)
	}
}

// 历史卡（已发布、不在任何当日池）允许直接阅读 —— 卡片库入口依赖这一点。
func TestGetCardAllowsHistoricalCard(t *testing.T) {
	r, svc, uid := setup(t)
	seedPublished(t, r, 7) // 不入池、未抽过

	if _, err := svc.GetCard(context.Background(), uid, 7); err != nil {
		t.Fatalf("historical published card must be readable: %v", err)
	}
}

func TestGetCardNotFound(t *testing.T) {
	_, svc, uid := setup(t)
	if _, err := svc.GetCard(context.Background(), uid, 9999); err != domain.ErrCardNotFound {
		t.Fatalf("want ErrCardNotFound, got %v", err)
	}
}

// 投票：首次成功，重复投票返回既有选择而非报错（技术方案 2.6.4 / 40902 静默采用）。
func TestVoteFirstThenIdempotent(t *testing.T) {
	r, svc, uid := setup(t)
	cardID := seedPublished(t, r, 42)
	blockID, err := r.SeedPollBlock(cardID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.InsertDraw(context.Background(), uid, "2026-12-04", cardID, 1, nowUTC(), "h5"); err != nil {
		t.Fatal(err)
	}

	res, err := svc.Vote(context.Background(), uid, 42, blockID, "optimal")
	if err != nil {
		t.Fatal(err)
	}
	if res.UserVote != "optimal" || !res.IsCorrect {
		t.Fatalf("unexpected first vote result: %+v", res)
	}
	if res.Repeated {
		t.Fatal("first vote must not be flagged repeated")
	}

	again, err := svc.Vote(context.Background(), uid, 42, blockID, "high")
	if err != nil {
		t.Fatalf("repeat vote should not error, got %v", err)
	}
	if again.UserVote != "optimal" {
		t.Fatalf("repeat vote must keep first choice, got %q", again.UserVote)
	}
	if !again.Repeated {
		t.Fatal("repeat vote must be flagged repeated")
	}
	// 计数器不得被第二次投票污染
	counters, _ := r.PollCounters(context.Background(), blockID)
	if counters["optimal"] != 1 || counters["high"] != 0 {
		t.Fatalf("counters polluted by repeat vote: %+v", counters)
	}
}

// 非法选项被拒（枚举白名单，技术方案 3.5）。
func TestVoteRejectsInvalidOption(t *testing.T) {
	r, svc, uid := setup(t)
	cardID := seedPublished(t, r, 42)
	blockID, _ := r.SeedPollBlock(cardID, 2)
	_, _ = r.InsertDraw(context.Background(), uid, "2026-12-04", cardID, 1, nowUTC(), "h5")

	if _, err := svc.Vote(context.Background(), uid, 42, blockID, "whatever"); err != domain.ErrInvalidOption {
		t.Fatalf("want ErrInvalidOption, got %v", err)
	}
}

// 未抽到的卡不能投票（不能绕过阅读权限写数据）。
func TestVoteRejectsUndrawnCard(t *testing.T) {
	r, svc, uid := setup(t)
	cardID := seedPublished(t, r, 43)
	blockID, _ := r.SeedPollBlock(cardID, 2)
	_ = r.PutPoolEntry(context.Background(), "2026-12-04", 1, cardID, 1)
	_, _ = r.PublishPool(context.Background(), "2026-12-04")

	if _, err := svc.Vote(context.Background(), uid, 43, blockID, "optimal"); err != domain.ErrCardNotUnlocked {
		t.Fatalf("want ErrCardNotUnlocked, got %v", err)
	}
}

// 样本过少时不下发占比（技术方案 4.3：total < 20 返回 null）。
func TestVoteDistributionHiddenForSmallSample(t *testing.T) {
	r, svc, uid := setup(t)
	cardID := seedPublished(t, r, 42)
	blockID, _ := r.SeedPollBlock(cardID, 2)
	_, _ = r.InsertDraw(context.Background(), uid, "2026-12-04", cardID, 1, nowUTC(), "h5")

	res, _ := svc.Vote(context.Background(), uid, 42, blockID, "optimal")
	if res.Distribution != nil {
		t.Fatalf("sample<20 must hide distribution, got %+v", res.Distribution)
	}
}

// 阅读进度单调不回退（技术方案 3.4）。
func TestProgressIsMonotonic(t *testing.T) {
	r, svc, uid := setup(t)
	cardID := seedPublished(t, r, 42)
	_, _ = r.InsertDraw(context.Background(), uid, "2026-12-04", cardID, 1, nowUTC(), "h5")

	if err := svc.SaveProgress(context.Background(), uid, 42, 80, 5000); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveProgress(context.Background(), uid, 42, 20, 100); err != nil {
		t.Fatal(err)
	}
	m, _ := r.ProgressByUser(context.Background(), uid)
	if m[cardID].MaxPct != 80 {
		t.Fatalf("progress regressed to %d, want 80", m[cardID].MaxPct)
	}
	if m[cardID].CompletedAt == nil {
		t.Fatal("maxPct>=80 must set completedAt [需-14]")
	}
}

// 进度百分比越界被拒。
func TestProgressRejectsOutOfRange(t *testing.T) {
	r, svc, uid := setup(t)
	cardID := seedPublished(t, r, 42)
	_, _ = r.InsertDraw(context.Background(), uid, "2026-12-04", cardID, 1, nowUTC(), "h5")

	if err := svc.SaveProgress(context.Background(), uid, 42, 101, 0); err != domain.ErrInvalidParam {
		t.Fatalf("want ErrInvalidParam for pct=101, got %v", err)
	}
	if err := svc.SaveProgress(context.Background(), uid, 42, -1, 0); err != domain.ErrInvalidParam {
		t.Fatalf("want ErrInvalidParam for pct=-1, got %v", err)
	}
}

// 收藏：游客禁止（40301），登录用户可切换。
func TestCollectGuestForbidden(t *testing.T) {
	_, svc, uid := setup(t) // setup 建的是游客
	if _, err := svc.ToggleCollect(context.Background(), uid, 42); err != domain.ErrGuestForbidden {
		t.Fatalf("guest must be forbidden to collect, got %v", err)
	}
}

func TestCollectToggleForAuthedUser(t *testing.T) {
	r, svc, _ := setup(t)
	u, err := r.CreateZhihuUser(context.Background(), "open-1", "知乎探索者", "")
	if err != nil {
		t.Fatal(err)
	}
	cardID := seedPublished(t, r, 42)
	_, _ = r.InsertDraw(context.Background(), u.ID, "2026-12-04", cardID, 1, nowUTC(), "h5")

	on, err := svc.ToggleCollect(context.Background(), u.ID, 42)
	if err != nil || !on {
		t.Fatalf("first toggle should collect: on=%v err=%v", on, err)
	}
	off, err := svc.ToggleCollect(context.Background(), u.ID, 42)
	if err != nil || off {
		t.Fatalf("second toggle should un-collect: off=%v err=%v", off, err)
	}
}
