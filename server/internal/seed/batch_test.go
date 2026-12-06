package seed

import (
	"context"
	"testing"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

// countingSeeder 统计逐卡查询次数，用来证明稳态启动走的是批量预读。
type countingSeeder struct {
	store.Seeder
	getCards   int
	poolChecks int
}

func (c *countingSeeder) GetCard(ctx context.Context, cardNo int32) (*domain.Card, error) {
	c.getCards++
	return c.Seeder.GetCard(ctx, cardNo)
}

func (c *countingSeeder) IsCardPooled(ctx context.Context, cardID int64) (bool, error) {
	c.poolChecks++
	return c.Seeder.IsCardPooled(ctx, cardID)
}

// 首次装载后，同一天再次 Load 不应再触发逐卡 GetCard / IsCardPooled。
func TestLoadSteadyStateUsesBatchLookups(t *testing.T) {
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	ctx := context.Background()
	const bizDate = "2026-12-04"
	if err := Load(ctx, r, bizDate); err != nil {
		t.Fatalf("first load: %v", err)
	}

	counting := &countingSeeder{Seeder: r}
	if err := Load(ctx, counting, bizDate); err != nil {
		t.Fatalf("second load: %v", err)
	}
	if counting.getCards != 0 {
		t.Fatalf("稳态重启不应逐卡 GetCard，got %d 次", counting.getCards)
	}
	if counting.poolChecks != 0 {
		t.Fatalf("同一天稳态重启不应逐卡 IsCardPooled，got %d 次", counting.poolChecks)
	}
	if n, err := r.CardCount(ctx); err != nil || n != 23 {
		t.Fatalf("want 23 cards, got %d (err=%v)", n, err)
	}
}

// 预读只覆盖已发布卡；插到一半（approved 未入池）的卡仍须被 GetCard 兜底修复。
func TestLoadRepairsPartiallyInsertedCard(t *testing.T) {
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	ctx := context.Background()
	const bizDate = "2026-12-04"
	if _, err := insertCard(r, todayPool[0], domain.CardApproved); err != nil {
		t.Fatalf("insert partial card: %v", err)
	}
	if err := Load(ctx, r, bizDate); err != nil {
		t.Fatalf("load: %v", err)
	}
	pool, err := r.DailyPool(ctx, bizDate)
	if err != nil {
		t.Fatalf("daily pool: %v", err)
	}
	if len(pool) != 20 {
		t.Fatalf("want 20 pool cards, got %d", len(pool))
	}
	if n, _ := r.CardCount(ctx); n != 23 {
		t.Fatalf("want 23 cards, got %d", n)
	}
}
