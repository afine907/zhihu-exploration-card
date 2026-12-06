package today

import (
	"testing"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

func TestDealCanPickEveryUnseenEntry(t *testing.T) {
	pool := []domain.PoolEntry{{Seq: 1, CardID: 101}, {Seq: 3, CardID: 102}, {Seq: 5, CardID: 103}}
	drawn := map[int64]bool{102: true}
	seen := map[int64]bool{}
	for range 80 {
		got, ok := deal(pool, drawn)
		if !ok || (got.CardID != 101 && got.CardID != 103) {
			t.Fatalf("expected an eligible card, got %+v", got)
		}
		seen[got.CardID] = true
	}
	if len(seen) != 2 {
		t.Fatalf("draws always picked the same entry: %v", seen)
	}
}

func TestDealReturnsRemainingCard(t *testing.T) {
	pool := []domain.PoolEntry{{Seq: 3, CardID: 103}, {Seq: 1, CardID: 101}, {Seq: 5, CardID: 105}}
	got, ok := deal(pool, map[int64]bool{101: true, 105: true, 201: true})
	if !ok || got.CardID != 103 || got.Seq != 3 {
		t.Fatalf("expected remaining card 103 at seq 3, got %+v", got)
	}
}

func TestDealReturnsFalseWhenExhausted(t *testing.T) {
	pool := []domain.PoolEntry{{Seq: 1, CardID: 101}, {Seq: 2, CardID: 102}}
	if got, ok := deal(pool, map[int64]bool{101: true, 102: true}); ok {
		t.Fatalf("expected exhausted, got seq=%d", got.Seq)
	}
}

func TestDealReturnsFalseOnEmptyPool(t *testing.T) {
	if _, ok := deal(nil, nil); ok {
		t.Fatal("expected false on empty pool")
	}
}
