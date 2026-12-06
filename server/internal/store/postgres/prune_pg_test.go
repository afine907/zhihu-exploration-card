package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// 旧版预置内容清理：外键顺序（draw_requests → draws → 其余按 card_id → daily_pool → cards）
// 与「用户/会话保留、区间外卡片不动」的契约由 PG 真实外键验证。
func TestPruneLegacyPresetKeepsUsersAndOtherCards(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	const bizDate = "2026-12-05"

	legacyID := seedOneCard(t, r, 42)
	if err := r.PutPoolEntry(ctx, bizDate, 1, legacyID, 1); err != nil {
		t.Fatalf("pool legacy: %v", err)
	}
	if _, err := r.PublishPool(ctx, bizDate); err != nil {
		t.Fatalf("publish legacy: %v", err)
	}
	u, err := r.CreateGuest(ctx, "prune-reader")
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
		t.Fatalf("collect legacy: %v", err)
	}

	presetID := seedOneCard(t, r, 101)
	curatedID := seedOneCard(t, r, 116)

	res, err := r.PruneLegacyPreset(ctx, 39, 61)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if res.Cards != 1 || res.Draws != 1 || res.Reads != 1 || res.Collections != 1 {
		t.Fatalf("unexpected prune counts: %+v", res)
	}

	if _, err := r.GetCard(ctx, 42); !errors.Is(err, domain.ErrCardNotFound) {
		t.Fatalf("legacy card should be gone, got %v", err)
	}
	for _, id := range []int64{presetID, curatedID} {
		if _, err := r.GetCardByID(ctx, id); err != nil {
			t.Fatalf("card %d should survive prune: %v", id, err)
		}
	}
	draws, err := r.UserDrawsByDate(ctx, u.ID, bizDate)
	if err != nil || len(draws) != 0 {
		t.Fatalf("legacy draws should be pruned, got %d (err=%v)", len(draws), err)
	}
	reads, err := r.ReadCardIDs(ctx, u.ID)
	if err != nil || len(reads) != 0 {
		t.Fatalf("legacy reads should be pruned, got %d (err=%v)", len(reads), err)
	}
	if collected, err := r.IsCollected(ctx, u.ID, legacyID); err != nil || collected {
		t.Fatalf("legacy collection should be pruned, got %v (err=%v)", collected, err)
	}
	if _, err := r.GetUser(ctx, u.ID); err != nil {
		t.Fatalf("user should be kept: %v", err)
	}

	again, err := r.PruneLegacyPreset(ctx, 39, 61)
	if err != nil {
		t.Fatalf("second prune: %v", err)
	}
	if again.Cards != 0 {
		t.Fatalf("second prune should be a no-op, got %+v", again)
	}
}
