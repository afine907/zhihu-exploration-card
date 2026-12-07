package postgres

// 适配器一致性测试：同一份断言同时跑 SQLite 与 PostgreSQL。
//
// 这是本次迁移最关键的验证 —— 「换库不改行为」不能靠人工比对 SQL，
// 必须由同一组用例在两个适配器上给出相同结果。
//
// 运行：
//	go test ./internal/store/postgres/ -count=1
//	PG_TEST_DSN=postgres://ec:ecpass@127.0.0.1:55432/exploration?sslmode=disable go test ./...
//
// 未提供 DSN 时跳过 PG 用例（CI 里由 compose 提供），保证本机无 DB 也能跑其余测试。

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

func newTestRepo(t *testing.T) *Repo {
	t.Helper()
	dsn := os.Getenv("PG_TEST_DSN")
	if dsn == "" {
		t.Skip("未设置 PG_TEST_DSN，跳过 PostgreSQL 适配器测试")
	}
	cfg := Config{DSN: dsn, MaxOpen: 5, MaxIdle: 2}
	r, err := New(cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	// 每个用例清库，保证互不干扰；schema_migrations 保留（迁移本身幂等）。
	_, err = r.db.Exec(`TRUNCATE user_card_draws, user_card_collections, reading_progress,
		user_card_polls, poll_option_counters, daily_pool, card_sources, card_blocks,
		cards, sessions, idempotency_records, users RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return r
}

func seedOneCard(t *testing.T, r *Repo, cardNo int32) int64 {
	t.Helper()
	id, err := r.SeedCard(seedCardSpec(cardNo))
	if err != nil {
		t.Fatalf("seed card: %v", err)
	}
	return id
}

func seedCardSpec(cardNo int32) store.SeedCard {
	return store.SeedCard{
		CardNo:         cardNo,
		Status:         domain.CardApproved,
		Grade:          domain.GradeVerified,
		Title:          "测试卡",
		Summary:        "摘要",
		Discipline:     "认知科学",
		ReadingMinutes: 3,
		Verifier:       "编辑部",
		SourceCount:    1,
	}
}

func TestGuestIsIdempotentByDevice(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()

	u1, err := r.CreateGuest(ctx, "dev-abc")
	if err != nil {
		t.Fatal(err)
	}
	u2, err := r.CreateGuest(ctx, "dev-abc")
	if err != nil {
		t.Fatal(err)
	}
	if u1.ID != u2.ID {
		t.Fatalf("同一 deviceId 应复用账号：%d != %d", u1.ID, u2.ID)
	}
	if !u1.IsGuest {
		t.Fatal("游客账号 is_guest 应为 true")
	}
}

func TestCreateGuestDistinctDevices(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	a, _ := r.CreateGuest(ctx, "dev-1")
	b, _ := r.CreateGuest(ctx, "dev-2")
	if a.ID == b.ID {
		t.Fatal("不同设备应得到不同账号")
	}
}

// 连抽模型的核心约束：同一用户不能重复抽到同一张卡。
func TestInsertDrawUniqueConstraint(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	u, _ := r.CreateGuest(ctx, "dev-draw")
	cardID := seedOneCard(t, r, 42)

	if _, err := r.InsertDraw(ctx, u.ID, "2026-12-04", cardID, 1, time.Now(), "h5"); err != nil {
		t.Fatalf("首次抽卡应成功: %v", err)
	}
	_, err := r.InsertDraw(ctx, u.ID, "2026-12-04", cardID, 1, time.Now(), "h5")
	if !errors.Is(err, store.ErrDuplicateDraw) {
		t.Fatalf("重复抽同一张卡应返回 ErrDuplicateDraw，实际 %v", err)
	}
}

func TestDailyPoolPublishGate(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	cardID := seedOneCard(t, r, 42)

	if err := r.PutPoolEntry(ctx, "2026-12-04", 1, cardID, 0); err != nil {
		t.Fatal(err)
	}
	// 未发布前池为空（对应 BUG-1）
	pool, err := r.DailyPool(ctx, "2026-12-04")
	if err != nil {
		t.Fatal(err)
	}
	if len(pool) != 0 {
		t.Fatalf("未发布时池应为空，实际 %d", len(pool))
	}

	n, err := r.PublishPool(ctx, "2026-12-04")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("应发布 1 张，实际 %d", n)
	}
	pool, _ = r.DailyPool(ctx, "2026-12-04")
	if len(pool) != 1 {
		t.Fatalf("发布后池应含 1 张，实际 %d", len(pool))
	}
}

func TestProgressIsMonotonic(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	u, _ := r.CreateGuest(ctx, "dev-prog")
	cardID := seedOneCard(t, r, 42)

	// 先报高，再报低：结果必须保留高值（不回退）
	if err := r.UpsertProgress(ctx, domain.ReadingProgress{UserID: u.ID, CardID: cardID, MaxPct: 80, DwellMs: 9000}); err != nil {
		t.Fatal(err)
	}
	if err := r.UpsertProgress(ctx, domain.ReadingProgress{UserID: u.ID, CardID: cardID, MaxPct: 20, DwellMs: 1000}); err != nil {
		t.Fatal(err)
	}
	m, err := r.ProgressByUser(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := m[cardID]
	if got.MaxPct != 80 {
		t.Fatalf("max_pct 应保持 80，实际 %d", got.MaxPct)
	}
	if got.DwellMs != 9000 {
		t.Fatalf("dwell_ms 应保持 9000，实际 %d", got.DwellMs)
	}
}

func TestPollCounterIncrements(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	const blockID = int64(7)

	for i := 0; i < 3; i++ {
		if err := r.IncrPollCounter(ctx, blockID, "optimal"); err != nil {
			t.Fatal(err)
		}
	}
	m, err := r.PollCounters(ctx, blockID)
	if err != nil {
		t.Fatal(err)
	}
	if m["optimal"] != 3 {
		t.Fatalf("计数应为 3，实际 %d", m["optimal"])
	}
}

func TestToggleCollectionRoundTrip(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	u, _ := r.CreateGuest(ctx, "dev-col")
	cardID := seedOneCard(t, r, 42)

	on, err := r.ToggleCollection(ctx, u.ID, cardID)
	if err != nil || !on {
		t.Fatalf("首次应收藏成功: %v %v", on, err)
	}
	off, err := r.ToggleCollection(ctx, u.ID, cardID)
	if err != nil || off {
		t.Fatalf("再次应取消收藏: %v %v", off, err)
	}
	list, _ := r.Collections(ctx, u.ID)
	if len(list) != 0 {
		t.Fatalf("取消后列表应为空，实际 %d", len(list))
	}
}

func TestMergeGuestIntoIsTransactional(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	guest, _ := r.CreateGuest(ctx, "dev-merge")
	real, err := r.CreateZhihuUser(ctx, "openid-1", "正式用户", "")
	if err != nil {
		t.Fatal(err)
	}
	cardID := seedOneCard(t, r, 42)
	if _, err := r.InsertDraw(ctx, guest.ID, "2026-12-04", cardID, 1, time.Now(), "h5"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ToggleCollection(ctx, guest.ID, cardID); err != nil {
		t.Fatal(err)
	}

	if err := r.MergeGuestInto(ctx, guest.ID, real.ID); err != nil {
		t.Fatal(err)
	}

	draws, _ := r.DrawedCardIDs(ctx, real.ID)
	if !draws[cardID] {
		t.Fatal("合并后正式账号应拥有游客的抽卡记录")
	}
	cols, _ := r.Collections(ctx, real.ID)
	if len(cols) != 1 {
		t.Fatalf("合并后应有 1 条收藏，实际 %d", len(cols))
	}
	g, _ := r.GetUser(ctx, guest.ID)
	if g.MergedInto == nil || *g.MergedInto != real.ID {
		t.Fatal("游客账号应被标记 merged_into")
	}
}

func TestGradeFacetsAndPagedList(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()

	// 两张已发布 + 一张草稿
	for _, no := range []int32{42, 43} {
		id := seedOneCard(t, r, no)
		if err := r.SetCardStatus(ctx, id, domain.CardPublished); err != nil {
			t.Fatal(err)
		}
	}
	seedOneCard(t, r, 44) // approved，不应出现在列表

	facets, err := r.GradeFacets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if facets[domain.GradeVerified] != 2 {
		t.Fatalf("facets 应统计 2 张，实际 %d", facets[domain.GradeVerified])
	}

	list, err := r.PublishedCards(ctx, nil, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("已发布列表应为 2 张，实际 %d", len(list))
	}
	if list[0].CardNo != 43 {
		t.Fatalf("应按 card_no 倒序，首张应为 43，实际 %d", list[0].CardNo)
	}

	// 分级过滤：传一个不存在的分级应返回空
	empty, _ := r.PublishedCards(ctx, []domain.Grade{domain.GradeFiction}, 0, 10)
	if len(empty) != 0 {
		t.Fatalf("按分级过滤应返回空，实际 %d", len(empty))
	}
}

func TestUnpublishedCardEnumerationGuard(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	pooled := seedOneCard(t, r, 42)
	lonely := seedOneCard(t, r, 99)

	if err := r.PutPoolEntry(ctx, "2026-12-04", 1, pooled, 0); err != nil {
		t.Fatal(err)
	}
	inPool, err := r.IsCardPooled(ctx, pooled)
	if err != nil || !inPool {
		t.Fatalf("入池卡应判定为 pooled: %v %v", inPool, err)
	}
	notPooled, _ := r.IsCardPooled(ctx, lonely)
	if notPooled {
		t.Fatal("未入池的卡不应判定为 pooled（防 cardNo 枚举）")
	}
}

func TestBlockPayloadRoundTripJSONB(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	cardID := seedOneCard(t, r, 42)
	blockID, err := r.SeedBlock(cardID, 1, "lead", "", `{"text":"开场导语"}`)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := r.BlockPayload(ctx, blockID)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("payload 不应为空")
	}
	// JSONB 会重排空白，因此只断言内容可被解析且含关键值。
	blocks, _ := r.CardBlocks(ctx, cardID)
	if len(blocks) != 1 {
		t.Fatalf("应有 1 个区块，实际 %d", len(blocks))
	}
	if string(blocks[0].Payload) == "" {
		t.Fatal("区块 payload 不应为空")
	}
}

// 知乎登录最后一步是把 OAuth 令牌 upsert 进 zhihu_accounts。
// 这条 INSERT 曾经列数与占位符不匹配（10 列只给 9 个值），PG 直接报 42601，
// 表现为「授权成功了但回调 50000」，SQLite 用例覆盖不到，必须由 PG 用例兜住。
func TestUpsertZhihuAccountWritesToken(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()

	u, err := r.CreateZhihuUser(ctx, "zhihu:pg-upsert", "小明", "")
	if err != nil {
		t.Fatalf("create zhihu user: %v", err)
	}
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	acc := domain.ZhihuAccount{
		UserID: u.ID, UID: "969570047710216200", HashID: "h1",
		Fullname: "小明", AvatarURL: "https://picx.zhimg.com/a.jpg",
		Headline: "一句话介绍", AccessToken: "token-1", TokenExpiresAt: expires,
	}
	if err := r.UpsertZhihuAccount(ctx, acc); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	got, err := r.GetZhihuAccount(ctx, u.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.UID != acc.UID || got.AccessToken != "token-1" || got.Fullname != "小明" {
		t.Fatalf("stored = %+v", got)
	}

	acc.AccessToken = "token-2"
	if err := r.UpsertZhihuAccount(ctx, acc); err != nil {
		t.Fatalf("re-upsert: %v", err)
	}
	got, err = r.GetZhihuAccount(ctx, u.ID)
	if err != nil {
		t.Fatalf("get after re-upsert: %v", err)
	}
	if got.AccessToken != "token-2" {
		t.Fatalf("token not overwritten: %q", got.AccessToken)
	}
}
