package curator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	cfg := DefaultConfig()
	cfg.Storage = "sqlite"
	// 目标日取「明天」而不是写死日期：多处断言依赖「卡在未来发布、库里暂时不可见」，
	// 写死日期会在真实时间越过该日期后失效（CI 在 2026-12-07 之后整包变红）。
	cfg.TargetDate = time.Now().In(shanghai()).AddDate(0, 0, 1).Format("2006-01-02")
	cfg.PoolTarget = 20
	cfg.PoolMin = 8
	cfg.Generate = 22
	cfg.Writers = 3
	cfg.RecycleMax = 0
	cfg.Sample = 0.2
	cfg.DataDir = t.TempDir()
	cfg.Fixture = true
	cfg.Deadline = "23:59"
	return cfg
}

func testRunner(t *testing.T, repo store.CuratorStore, cfg Config) *Runner {
	t.Helper()
	// 不注入固定时钟：目标日已经按真实时间推导，固定时钟反而会与
	// context 截止时刻、published_at 的可见性判断脱节。
	return &Runner{
		Cfg:    cfg,
		Store:  repo,
		Source: NewFixtureSource(),
		Gen:    NewFixtureGenerator(),
		Logf:   t.Logf,
	}
}

func TestFixtureRunPublishesPool(t *testing.T) {
	ctx := context.Background()
	repo, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	cfg := testConfig(t)
	res, err := testRunner(t, repo, cfg).Run(ctx)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != store.RunOK {
		t.Fatalf("status=%s want succeeded; passed=%d topics=%d", res.Status, res.Passed, res.Topics)
	}
	if res.Pooled != 20 {
		t.Fatalf("pooled=%d want 20", res.Pooled)
	}

	pool, err := repo.PoolCardIDs(ctx, cfg.TargetDate)
	if err != nil {
		t.Fatal(err)
	}
	if len(pool) != 20 {
		t.Fatalf("pool size=%d want 20", len(pool))
	}

	// 目标日池可见，前一天不可见。
	if got, _ := repo.DailyPool(ctx, cfg.TargetDate); len(got) != 20 {
		t.Fatalf("daily pool target=%d want 20", len(got))
	}
	target, err := time.ParseInLocation("2006-01-02", cfg.TargetDate, shanghai())
	if err != nil {
		t.Fatal(err)
	}
	previous := target.AddDate(0, 0, -1).Format("2006-01-02")
	if got, _ := repo.DailyPool(ctx, previous); len(got) != 0 {
		t.Fatalf("daily pool previous day=%d want 0", len(got))
	}

	// 预发布：卡已 published，但 published_at 在未来，卡片库不应提前可见。
	cards, err := repo.PublishedCards(ctx, nil, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 0 {
		t.Fatalf("future cards leaked into library: %d", len(cards))
	}
	var published int
	if err := repo.DB().QueryRowContext(ctx,
		`SELECT COUNT(*) FROM cards WHERE published_at > ?`, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&published); err != nil {
		t.Fatal(err)
	}
	if published != 20 {
		t.Fatalf("future published_at=%d want 20", published)
	}

	run, err := repo.GetRun(ctx, cfg.TargetDate)
	if err != nil || run == nil {
		t.Fatalf("run ledger: %v %v", run, err)
	}
	if run.Status != store.RunOK || run.Pooled != 20 {
		t.Fatalf("ledger status=%s pooled=%d", run.Status, run.Pooled)
	}

	// 重跑同一目标日：已成功则秒退，不重复插卡。
	res2, err := testRunner(t, repo, cfg).Run(ctx)
	if err != nil {
		t.Fatalf("rerun: %v", err)
	}
	if res2.Status != "skipped" {
		t.Fatalf("rerun status=%s want skipped", res2.Status)
	}
	var cardCount int
	if err := repo.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM cards`).Scan(&cardCount); err != nil {
		t.Fatal(err)
	}
	if cardCount != 20 {
		t.Fatalf("cards after rerun=%d want 20", cardCount)
	}
}

func TestDryRunNeedsNoDatabase(t *testing.T) {
	cfg := testConfig(t)
	cfg.DryRun = true
	r := &Runner{Cfg: cfg, Source: NewFixtureSource(), Gen: NewFixtureGenerator(), Logf: t.Logf}
	res, err := r.Run(context.Background())
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if res.Status != store.RunOK || res.Passed == 0 {
		t.Fatalf("dry run status=%s passed=%d", res.Status, res.Passed)
	}
}

func TestContentHashStable(t *testing.T) {
	a := contentHash("为什么天空是蓝的？", []string{"https://b.example", "https://a.example"})
	b := contentHash("为什么天空是蓝的？", []string{"https://a.example", "https://b.example"})
	if a != b {
		t.Fatal("content hash must ignore URL order")
	}
	if a != contentHash("为什么天空是蓝的", []string{"https://a.example", "https://b.example"}) {
		t.Fatal("punctuation should be ignored by normalization")
	}
}

func TestSampleIDs(t *testing.T) {
	ids := []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	if got := sampleIDs(ids, 0); got != nil {
		t.Fatalf("rate 0 should sample nothing: %v", got)
	}
	if got := sampleIDs(ids, 0.2); len(got) != 2 {
		t.Fatalf("rate .2 sampled %v", got)
	}
}

func TestInsertGeneratedCardDeduplicatesContent(t *testing.T) {
	ctx := context.Background()
	repo, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	d := validDraft(t)
	ev := evidenceMap([]store.Evidence{
		{ID: 1, Title: "回答一", URL: "https://www.zhihu.com/question/1/answer/1", Author: "甲"},
		{ID: 2, Title: "论文", URL: "https://example.org/paper/1", Author: "乙"},
	})
	card := toGenCard(&d, ev, 1, time.Date(2026, 12, 7, 0, 0, 0, 0, shanghai()))
	if _, err := repo.InsertGeneratedCard(ctx, card); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.InsertGeneratedCard(ctx, card); !errors.Is(err, store.ErrDuplicateContent) {
		t.Fatalf("second insert err=%v want ErrDuplicateContent", err)
	}
}

func TestToGenCardV2BlockSequence(t *testing.T) {
	d := validDraft(t)
	ev := evidenceMap([]store.Evidence{
		{ID: 1, Title: "回答一", URL: "https://www.zhihu.com/question/1/answer/1", Author: "甲"},
		{ID: 2, Title: "论文", URL: "https://example.org/paper/1", Author: "乙"},
	})
	if issues := validateDraft(&d, ev); len(issues) != 0 {
		t.Fatalf("fixture draft invalid: %v", issues)
	}
	card := toGenCard(&d, ev, 1, time.Date(2026, 12, 9, 0, 0, 0, 0, shanghai()))
	want := []string{"editorial", "inline_poll", "story_stage", "story_stage", "story_stage", "conclusion", "inline_poll"}
	if len(card.Blocks) != len(want) {
		t.Fatalf("blocks=%d want %d: %+v", len(card.Blocks), len(want), card.Blocks)
	}
	for i, b := range card.Blocks {
		if b.Type != want[i] {
			t.Fatalf("block[%d]=%s want %s", i, b.Type, want[i])
		}
	}
	if card.Verifier != "卡思" || card.SourceCount != 2 {
		t.Fatalf("verifier=%s sourceCount=%d", card.Verifier, card.SourceCount)
	}
	if !strings.Contains(string(card.Blocks[0].Payload), "shortTitle") {
		t.Fatalf("editorial payload missing shortTitle: %s", card.Blocks[0].Payload)
	}
}

func TestRunPoolsPresetsFirst(t *testing.T) {
	ctx := context.Background()
	repo, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	for i := 0; i < 5; i++ {
		if _, err := repo.SeedCard(store.SeedCard{
			CardNo: int32(101 + i), Status: domain.CardPublished, Grade: domain.GradeVerified,
			Discipline: "测试", Title: "预置卡", Summary: "预置卡摘要", ReadingMinutes: 2,
			Verifier: "seed", SourceCount: 2,
		}); err != nil {
			t.Fatal(err)
		}
	}
	cfg := testConfig(t)
	cfg.PresetLimit = 5
	res, err := testRunner(t, repo, cfg).Run(ctx)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Pooled != 20 {
		t.Fatalf("pooled=%d want 20", res.Pooled)
	}
	pool, err := repo.DailyPool(ctx, cfg.TargetDate)
	if err != nil {
		t.Fatal(err)
	}
	if len(pool) != 20 {
		t.Fatalf("pool=%d want 20", len(pool))
	}
	for i, e := range pool {
		want := int16(0)
		if i >= 5 {
			want = 1
		}
		if e.Priority != want {
			t.Fatalf("pool[%d] priority=%d want %d", i, e.Priority, want)
		}
	}
	var minNo int32
	if err := repo.DB().QueryRowContext(ctx, `SELECT MIN(card_no) FROM cards WHERE priority=1`).Scan(&minNo); err != nil {
		t.Fatal(err)
	}
	if minNo < store.MinGeneratedCardNo {
		t.Fatalf("agent card_no=%d below floor %d", minNo, store.MinGeneratedCardNo)
	}
}

// 固定时钟 + 早已过期的绝对截止时刻：Run 不应生成立即取消的 context。
// 回归：测试日期写死后，只要真实时间越过当日 Deadline，整包用例就会立刻 deadline exceeded。
func TestRunToleratesExpiredDeadlineWithInjectedClock(t *testing.T) {
	repo, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	cfg := testConfig(t)
	cfg.TargetDate = "2020-01-02"
	runner := testRunner(t, repo, cfg)
	runner.Now = func() time.Time {
		return time.Date(2020, 1, 1, 21, 0, 0, 0, shanghai())
	}

	res, err := runner.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != store.RunOK {
		t.Fatalf("status=%s want succeeded", res.Status)
	}
}
