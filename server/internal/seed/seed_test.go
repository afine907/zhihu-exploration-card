package seed

import (
	"context"
	"testing"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

// 每日 20 张：首次装载后池大小必须是 20，且 seq 连续。
func TestLoadSeedsTwentyCardPool(t *testing.T) {
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	const bizDate = "2026-12-04"
	if err := Load(context.Background(), r, bizDate); err != nil {
		t.Fatalf("load: %v", err)
	}

	pool, err := r.DailyPool(context.Background(), bizDate)
	if err != nil {
		t.Fatalf("daily pool: %v", err)
	}
	if len(pool) != 20 {
		t.Fatalf("want 20 pool cards, got %d", len(pool))
	}
	for i, e := range pool {
		if int(e.Seq) != i+1 {
			t.Fatalf("pool seq[%d] = %d, want %d", i, e.Seq, i+1)
		}
	}
}

// 扩容后重启：已有 5 张的库再跑一次 Load 必须只补 15 张，不重复插入、不报唯一约束错误。
func TestLoadIsIdempotentWhenPoolGrows(t *testing.T) {
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	ctx := context.Background()
	const bizDate = "2026-12-04"

	// 模拟旧版本已装载的 5 张今日池卡 + 3 张历史卡。
	for i, spec := range todayPool[:5] {
		cardID, err := insertCard(r, spec, domain.CardApproved)
		if err != nil {
			t.Fatalf("legacy card %d: %v", spec.No, err)
		}
		if err := r.PutPoolEntry(ctx, bizDate, int16(i+1), cardID, 1); err != nil {
			t.Fatalf("legacy pool entry %d: %v", spec.No, err)
		}
	}
	if _, err := r.PublishPool(ctx, bizDate); err != nil {
		t.Fatalf("publish legacy pool: %v", err)
	}
	for _, spec := range historicalCards {
		if _, err := insertCard(r, spec, domain.CardPublished); err != nil {
			t.Fatalf("legacy historical %d: %v", spec.No, err)
		}
	}

	// 新版本连续启动两次：都应成功，且最终池为 20 张。
	for i := 0; i < 2; i++ {
		if err := Load(ctx, r, bizDate); err != nil {
			t.Fatalf("load #%d: %v", i+1, err)
		}
	}

	pool, err := r.DailyPool(ctx, bizDate)
	if err != nil {
		t.Fatalf("daily pool: %v", err)
	}
	if len(pool) != 20 {
		t.Fatalf("want 20 pool cards after upgrade, got %d", len(pool))
	}
	n, err := r.CardCount(ctx)
	if err != nil {
		t.Fatalf("card count: %v", err)
	}
	if n != 23 {
		t.Fatalf("want 23 cards (20 today + 3 history), got %d", n)
	}
	if _, err := r.GetCard(ctx, 39); err != nil {
		t.Fatalf("historical card 39 should stay readable: %v", err)
	}
}
