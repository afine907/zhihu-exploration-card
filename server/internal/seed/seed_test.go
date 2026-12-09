package seed

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

func newSeedRepo(t *testing.T) *sqlitestore.Repo {
	t.Helper()
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func loadStories(t *testing.T) []storySpec {
	t.Helper()
	var stories []storySpec
	if err := json.Unmarshal(illustratedJSON, &stories); err != nil {
		t.Fatalf("unmarshal illustrated.json: %v", err)
	}
	return stories
}

// 三批共 60 张插画卡，当日池序号连续；连续启动幂等。
func TestLoadSeedsSixtyPresetCards(t *testing.T) {
	r := newSeedRepo(t)
	ctx := context.Background()
	const bizDate = "2026-12-05"

	for i := 0; i < 2; i++ {
		if err := Load(ctx, r, bizDate); err != nil {
			t.Fatalf("load #%d: %v", i+1, err)
		}
	}

	pool, err := r.DailyPool(ctx, bizDate)
	if err != nil {
		t.Fatalf("daily pool: %v", err)
	}
	if len(pool) != presetCardCount {
		t.Fatalf("want %d pool cards, got %d", presetCardCount, len(pool))
	}
	for i, entry := range pool {
		if int(entry.Seq) != i+1 {
			t.Fatalf("pool seq[%d] = %d, want %d", i, entry.Seq, i+1)
		}
		card, err := r.GetCardByID(ctx, entry.CardID)
		if err != nil {
			t.Fatalf("get card %d: %v", entry.CardID, err)
		}
		want := int32(101 + i)
		if i >= 15 {
			want = int32(81 + i - 15)
		}
		if i >= 30 {
			want = int32(201 + i - 30)
		}
		if card.CardNo != want {
			t.Fatalf("pool[%d] card_no = %d, want %d", i, card.CardNo, want)
		}
		if card.Status != domain.CardPublished {
			t.Fatalf("pool[%d] card %d status = %s, want published", i, card.CardNo, card.Status)
		}
		verifyEnglish(t, ctx, r, card.ID)
	}
	if n, err := r.CardCount(ctx); err != nil || n != presetCardCount {
		t.Fatalf("want %d cards, got %d (err=%v)", presetCardCount, n, err)
	}
}

func verifyEnglish(t *testing.T, ctx context.Context, r *sqlitestore.Repo, id int64) {
	t.Helper()
	blocks, err := r.CardBlocks(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	e := domain.EditorialWithTranslation(blocks)
	if e == nil || e.English == nil || len(e.English.Stages) != 3 || e.English.Summary == "" {
		t.Fatalf("card %d has incomplete English content: %+v", id, e)
	}
}

func TestUpgradePreservesOriginalCardAndRead(t *testing.T) {
	ctx := context.Background()
	r := newSeedRepo(t)
	const oldDate = "2026-12-05"
	stories := loadStories(t)
	var originalID int64
	for i, spec := range stories[:15] {
		id, err := insertStory(r, spec)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			originalID = id
		}
		if err := r.PutPoolEntry(ctx, oldDate, int16(i+1), id, 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.PublishPool(ctx, oldDate); err != nil {
		t.Fatal(err)
	}
	reader, err := r.CreateGuest(ctx, "existing-reader")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.RecordRead(ctx, reader.ID, originalID, oldDate, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := Load(ctx, r, "2026-12-06"); err != nil {
		t.Fatal(err)
	}
	card, err := r.GetCard(ctx, 101)
	if err != nil || card.ID != originalID {
		t.Fatalf("original card changed: %+v %v", card, err)
	}
	reads, err := r.ReadCardIDs(ctx, reader.ID)
	if err != nil || !reads[originalID] {
		t.Fatalf("read was not preserved: %v %v", reads, err)
	}
	verifyEnglish(t, ctx, r, originalID)
	pool, err := r.DailyPool(ctx, "2026-12-06")
	if err != nil || len(pool) != presetCardCount || pool[0].BizDate != oldDate {
		t.Fatalf("expected active preset pool expanded in place: len=%d err=%v", len(pool), err)
	}
}

// 旧版默认卡（NO.039–061）与用户的抽卡/阅读/收藏记录一起下线，用户本身保留。
func TestLoadReplacesLegacyPreset(t *testing.T) {
	r := newSeedRepo(t)
	ctx := context.Background()
	const bizDate = "2026-12-05"

	legacyID, err := r.SeedCard(store.SeedCard{
		CardNo: 42, Status: domain.CardApproved, Grade: domain.GradeVerified,
		Title: "旧版卡", Summary: "旧版摘要", Discipline: "认知科学",
		ReadingMinutes: 3, Verifier: "知乎专业编辑部", SourceCount: 1,
	})
	if err != nil {
		t.Fatalf("seed legacy card: %v", err)
	}
	if err := r.PutPoolEntry(ctx, bizDate, 1, legacyID, 1); err != nil {
		t.Fatalf("pool legacy card: %v", err)
	}
	if _, err := r.PublishPool(ctx, bizDate); err != nil {
		t.Fatalf("publish legacy pool: %v", err)
	}
	u, err := r.CreateGuest(ctx, "legacy-reader")
	if err != nil {
		t.Fatalf("create guest: %v", err)
	}
	if _, err := r.InsertDraw(ctx, u.ID, bizDate, legacyID, 1, time.Now(), "h5"); err != nil {
		t.Fatalf("insert legacy draw: %v", err)
	}
	if err := r.RecordRead(ctx, u.ID, legacyID, bizDate, time.Now()); err != nil {
		t.Fatalf("record legacy read: %v", err)
	}
	if _, err := r.ToggleCollection(ctx, u.ID, legacyID); err != nil {
		t.Fatalf("collect legacy card: %v", err)
	}

	if err := Load(ctx, r, bizDate); err != nil {
		t.Fatalf("load: %v", err)
	}

	if _, err := r.GetCard(ctx, 42); !errors.Is(err, domain.ErrCardNotFound) {
		t.Fatalf("legacy card should be gone, got %v", err)
	}
	if n, err := r.CardCount(ctx); err != nil || n != presetCardCount {
		t.Fatalf("want %d cards after prune, got %d (err=%v)", presetCardCount, n, err)
	}
	draws, err := r.UserDrawsByDate(ctx, u.ID, bizDate)
	if err != nil {
		t.Fatalf("user draws: %v", err)
	}
	if len(draws) != 0 {
		t.Fatalf("legacy draws should be pruned, got %d", len(draws))
	}
	reads, err := r.ReadCardIDs(ctx, u.ID)
	if err != nil {
		t.Fatalf("read ids: %v", err)
	}
	if len(reads) != 0 {
		t.Fatalf("legacy reads should be pruned, got %d", len(reads))
	}
	if collected, err := r.IsCollected(ctx, u.ID, legacyID); err != nil || collected {
		t.Fatalf("legacy collection should be pruned, got %v (err=%v)", collected, err)
	}
	if _, err := r.GetUser(ctx, u.ID); err != nil {
		t.Fatalf("user should be kept: %v", err)
	}
}

// 区间外的卡（未来编排生成卡）不能因为清理旧预置而被误删。
func TestLoadKeepsCardsOutsideLegacyRange(t *testing.T) {
	r := newSeedRepo(t)
	ctx := context.Background()
	const bizDate = "2026-12-05"

	curatedID, err := r.SeedCard(store.SeedCard{
		CardNo: 116, Status: domain.CardPublished, Grade: domain.GradeConsensus,
		Title: "后续编排卡", Summary: "摘要", Discipline: "生物学",
		ReadingMinutes: 3, Verifier: "编排", SourceCount: 1,
	})
	if err != nil {
		t.Fatalf("seed curated card: %v", err)
	}
	u, err := r.CreateGuest(ctx, "curated-reader")
	if err != nil {
		t.Fatalf("create guest: %v", err)
	}
	if _, err := r.InsertDraw(ctx, u.ID, bizDate, curatedID, 1, time.Now(), "h5"); err != nil {
		t.Fatalf("insert curated draw: %v", err)
	}

	if err := Load(ctx, r, bizDate); err != nil {
		t.Fatalf("load: %v", err)
	}

	if _, err := r.GetCard(ctx, 116); err != nil {
		t.Fatalf("curated card 116 should be kept: %v", err)
	}
	draws, err := r.UserDrawsByDate(ctx, u.ID, bizDate)
	if err != nil || len(draws) != 1 {
		t.Fatalf("curated draw should be kept, got %d (err=%v)", len(draws), err)
	}
}

// 池被改成其他顺序时只更新内容库，保留其他编排。
func TestLoadKeepsConflictingPresetPool(t *testing.T) {
	r := newSeedRepo(t)
	ctx := context.Background()
	const bizDate = "2026-12-05"
	stories := loadStories(t)
	// 故意把 102 放 seq 1、101 放 seq 2：顺序与预置内容不一致。
	for _, placement := range []struct {
		idx int
		seq int16
	}{{1, 1}, {0, 2}} {
		spec := stories[placement.idx]
		id, err := insertStory(r, spec)
		if err != nil {
			t.Fatalf("insert preset card %d: %v", spec.CardNo, err)
		}
		if err := r.PutPoolEntry(ctx, bizDate, placement.seq, id, 1); err != nil {
			t.Fatalf("pool card %d: %v", spec.CardNo, err)
		}
	}
	if _, err := r.PublishPool(ctx, bizDate); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if err := Load(ctx, r, bizDate); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.CardCount(ctx); n != presetCardCount {
		t.Fatalf("expected %d stored cards, got %d", presetCardCount, n)
	}
	pool, err := r.DailyPool(ctx, bizDate)
	if err != nil || len(pool) != 2 {
		t.Fatalf("custom pool changed: len=%d, err=%v", len(pool), err)
	}
	card, err := r.GetCard(ctx, 81)
	if err != nil || card.Status != domain.CardPublished {
		t.Fatalf("new card is not available for the next run: %+v, %v", card, err)
	}
}

// seed 中断后留下的前缀池可以在重启时补齐，而不是报「已有其他编排」。
func TestLoadRepairsPartialPresetPool(t *testing.T) {
	r := newSeedRepo(t)
	ctx := context.Background()
	const bizDate = "2026-12-05"
	stories := loadStories(t)
	for i := 0; i < 3; i++ {
		id, err := insertStory(r, stories[i])
		if err != nil {
			t.Fatalf("insert preset card %d: %v", stories[i].CardNo, err)
		}
		if err := r.PutPoolEntry(ctx, bizDate, int16(i+1), id, 1); err != nil {
			t.Fatalf("pool card %d: %v", stories[i].CardNo, err)
		}
	}
	if _, err := r.PublishPool(ctx, bizDate); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if err := Load(ctx, r, bizDate); err != nil {
		t.Fatalf("load should repair partial pool: %v", err)
	}
	pool, err := r.DailyPool(ctx, bizDate)
	if err != nil {
		t.Fatalf("daily pool: %v", err)
	}
	if len(pool) != presetCardCount {
		t.Fatalf("want %d pool cards after repair, got %d", presetCardCount, len(pool))
	}
}

// 线上现状是 30 张预置池：升级只补 201–230 的 30 个池位，原有卡与阅读记录不动。
func TestUpgradeExtendsThirtyCardPoolToSixty(t *testing.T) {
	ctx := context.Background()
	r := newSeedRepo(t)
	const oldDate = "2026-12-04"
	stories := loadStories(t)
	var firstID int64
	for i, spec := range stories[:30] {
		id, err := insertStory(r, spec)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstID = id
		}
		if err := r.PutPoolEntry(ctx, oldDate, int16(i+1), id, 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.PublishPool(ctx, oldDate); err != nil {
		t.Fatal(err)
	}
	reader, err := r.CreateGuest(ctx, "reader-30")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.RecordRead(ctx, reader.ID, firstID, oldDate, time.Now()); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := Load(ctx, r, "2026-12-05"); err != nil {
			t.Fatalf("load #%d: %v", i+1, err)
		}
	}

	pool, err := r.DailyPool(ctx, "2026-12-05")
	if err != nil || len(pool) != presetCardCount {
		t.Fatalf("pool: len=%d err=%v", len(pool), err)
	}
	if pool[0].BizDate != oldDate {
		t.Fatalf("pool date = %s, want in-place %s", pool[0].BizDate, oldDate)
	}
	for i := 30; i < presetCardCount; i++ {
		card, err := r.GetCardByID(ctx, pool[i].CardID)
		if err != nil {
			t.Fatal(err)
		}
		if want := int32(201 + i - 30); card.CardNo != want {
			t.Fatalf("pool[%d] = %d, want %d", i, card.CardNo, want)
		}
	}
	card, err := r.GetCard(ctx, 101)
	if err != nil || card.ID != firstID {
		t.Fatalf("original card changed: %+v %v", card, err)
	}
	reads, err := r.ReadCardIDs(ctx, reader.ID)
	if err != nil || !reads[firstID] {
		t.Fatalf("read was not preserved: %v %v", reads, err)
	}
}

// 内容稿的证据等级必须是系统枚举；208/219/220 由 speculation 修正为 speculative。
func TestSeedContentGradesAndQuestions(t *testing.T) {
	stories := loadStories(t)
	byNo := make(map[int32]storySpec, len(stories))
	for _, spec := range stories {
		byNo[spec.CardNo] = spec
		if !spec.Grade.Valid() {
			t.Fatalf("card %d has invalid grade %q", spec.CardNo, spec.Grade)
		}
		if spec.English == nil || len(spec.English.Stages) != 3 || spec.English.Summary == "" {
			t.Fatalf("card %d has incomplete English content", spec.CardNo)
		}
		if spec.CardNo >= 201 && spec.CardNo <= 230 && spec.Question == "" {
			t.Fatalf("card %d is missing its pre-reading question", spec.CardNo)
		}
	}
	for _, no := range []int32{208, 219, 220} {
		if got := byNo[no].Grade; got != domain.GradeSpeculative {
			t.Fatalf("card %d grade = %q, want speculative", no, got)
		}
	}
	if len(stories) != presetCardCount {
		t.Fatalf("want %d stories, got %d", presetCardCount, len(stories))
	}
}

// 新版内容稿的猜题问句来自 question 字段，不再回落到标题。
func TestLoadUsesAuthoredPollQuestion(t *testing.T) {
	ctx := context.Background()
	r := newSeedRepo(t)
	if err := Load(ctx, r, "2026-12-05"); err != nil {
		t.Fatal(err)
	}
	card, err := r.GetCard(ctx, 201)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := r.CardBlocks(ctx, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range blocks {
		if block.Type != "inline_poll" {
			continue
		}
		var payload struct {
			Question string `json:"question"`
		}
		if err := json.Unmarshal(block.Payload, &payload); err != nil {
			t.Fatal(err)
		}
		if payload.Question == card.Title || payload.Question == "" {
			t.Fatalf("poll question = %q, expected authored question", payload.Question)
		}
		return
	}
	t.Fatal("card 201 has no inline poll")
}
