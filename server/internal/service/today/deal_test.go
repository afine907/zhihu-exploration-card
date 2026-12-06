package today

import (
	"testing"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

func poolOf(ids ...int64) []domain.PoolEntry {
	out := make([]domain.PoolEntry, len(ids))
	for i, id := range ids {
		out[i] = domain.PoolEntry{Seq: int16(i + 1), CardID: id}
	}
	return out
}

func orderIDs(order []domain.PoolEntry) []int64 {
	out := make([]int64, len(order))
	for i, p := range order {
		out[i] = p.CardID
	}
	return out
}

func sameOrder(a, b []domain.PoolEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].CardID != b[i].CardID {
			return false
		}
	}
	return true
}

// 同一用户、同一天：顺序稳定，且与池的传入顺序无关（重试/刷新/换副本结果一致）。
func TestDealOrderStablePerUserAndDate(t *testing.T) {
	pool := poolOf(101, 102, 103, 104, 105)
	shuffledInput := []domain.PoolEntry{pool[3], pool[0], pool[4], pool[2], pool[1]}

	a := dealOrder(pool, 7, "2026-12-04")
	b := dealOrder(pool, 7, "2026-12-04")
	c := dealOrder(shuffledInput, 7, "2026-12-04")
	if !sameOrder(a, b) {
		t.Fatalf("same user/date must keep order: %v vs %v", orderIDs(a), orderIDs(b))
	}
	if !sameOrder(a, c) {
		t.Fatalf("order must not depend on pool input order: %v vs %v", orderIDs(a), orderIDs(c))
	}
}

// 不同用户、不同日期：顺序不同，否则又退回「所有游客抽到同一套」。
func TestDealOrderVariesByUserAndDate(t *testing.T) {
	pool := poolOf(101, 102, 103, 104, 105, 106, 107, 108, 109, 110)
	base := dealOrder(pool, 1, "2026-12-04")
	if sameOrder(base, dealOrder(pool, 2, "2026-12-04")) {
		t.Fatalf("different users got identical order: %v", orderIDs(base))
	}
	if sameOrder(base, dealOrder(pool, 1, "2026-12-05")) {
		t.Fatalf("different dates got identical order: %v", orderIDs(base))
	}
}

// 顺序必须是池的一个排列：不增不减、不重复。
func TestDealOrderIsPermutation(t *testing.T) {
	pool := poolOf(101, 102, 103, 104, 105)
	order := dealOrder(pool, 42, "2026-12-04")
	seen := map[int64]bool{}
	for _, p := range order {
		if seen[p.CardID] {
			t.Fatalf("duplicate card %d in order", p.CardID)
		}
		seen[p.CardID] = true
	}
	if len(seen) != len(pool) {
		t.Fatalf("order size %d, want %d", len(seen), len(pool))
	}
}

// deal 取「该用户顺序里的第一张未抽卡」，已抽的跳过。
func TestDealPicksFirstUndrawnInUserOrder(t *testing.T) {
	pool := poolOf(101, 102, 103)
	order := dealOrder(pool, 7, "2026-12-04")

	got, ok := deal(pool, map[int64]bool{}, 7, "2026-12-04")
	if !ok {
		t.Fatal("expected a card, got none")
	}
	if got.CardID != order[0].CardID {
		t.Fatalf("want first in order %d, got %d", order[0].CardID, got.CardID)
	}

	got2, ok := deal(pool, map[int64]bool{order[0].CardID: true}, 7, "2026-12-04")
	if !ok || got2.CardID != order[1].CardID {
		t.Fatalf("want second in order %d, got ok=%v card=%d", order[1].CardID, ok, got2.CardID)
	}
}

// 连抽到池空：每个用户都应恰好看到池内全部卡片，不重不漏。
func TestDealCoversWholePool(t *testing.T) {
	ids := []int64{101, 102, 103, 104, 105, 106}
	pool := poolOf(ids...)
	drawn := map[int64]bool{}
	for i := 0; i < len(ids); i++ {
		got, ok := deal(pool, drawn, 9, "2026-12-04")
		if !ok {
			t.Fatalf("draw #%d: pool dried up early", i+1)
		}
		if drawn[got.CardID] {
			t.Fatalf("draw #%d: duplicate card %d", i+1, got.CardID)
		}
		drawn[got.CardID] = true
	}
	if len(drawn) != len(ids) {
		t.Fatalf("covered %d cards, want %d", len(drawn), len(ids))
	}
	if _, ok := deal(pool, drawn, 9, "2026-12-04"); ok {
		t.Fatal("expected exhausted after covering pool")
	}
}

// 空池（未编排）返回 false。
func TestDealReturnsFalseOnEmptyPool(t *testing.T) {
	if _, ok := deal(nil, map[int64]bool{}, 1, "2026-12-04"); ok {
		t.Fatal("expected false on empty pool")
	}
}

// 池内 seq 乱序输入时，顺序仍以 seq 排序为基线（不依赖 DB 返回顺序）。
func TestDealOrderNormalizesGappedSeq(t *testing.T) {
	gapped := []domain.PoolEntry{{Seq: 3, CardID: 103}, {Seq: 1, CardID: 101}, {Seq: 5, CardID: 105}}
	sorted := poolOf(101, 103, 105)
	if !sameOrder(dealOrder(gapped, 3, "2026-12-04"), dealOrder(sorted, 3, "2026-12-04")) {
		t.Fatalf("gapped pool order differs: %v vs %v",
			orderIDs(dealOrder(gapped, 3, "2026-12-04")), orderIDs(dealOrder(sorted, 3, "2026-12-04")))
	}
}

// 跨日不补抽：昨日抽过的旧卡不在今日池内，不应阻塞发牌。
func TestDealUnrelatedHistoryDoesNotBlock(t *testing.T) {
	pool := poolOf(201)
	drawn := map[int64]bool{101: true, 102: true} // 历史抽过的旧卡
	got, ok := deal(pool, drawn, 1, "2026-12-04")
	if !ok || got.CardID != 201 {
		t.Fatalf("want card 201, got ok=%v card=%d", ok, got.CardID)
	}
}

// 预置卡（priority=0）整组先于 Agent 卡（priority=1）发放。
func TestDealOrderPresetBeforeAgent(t *testing.T) {
	pool := []domain.PoolEntry{
		{Seq: 1, CardID: 201, Priority: 1},
		{Seq: 2, CardID: 101, Priority: 0},
		{Seq: 3, CardID: 202, Priority: 1},
		{Seq: 4, CardID: 102, Priority: 0},
	}
	order := dealOrder(pool, 7, "2026-12-07")
	if len(order) != len(pool) {
		t.Fatalf("order size=%d want %d", len(order), len(pool))
	}
	seenAgent := false
	for _, e := range order {
		if e.Priority == 1 {
			seenAgent = true
		} else if seenAgent {
			t.Fatalf("preset card %d appeared after agent card: %v", e.CardID, orderIDs(order))
		}
	}
	// 同优先级内仍保持确定性。
	again := dealOrder(pool, 7, "2026-12-07")
	if !sameOrder(order, again) {
		t.Fatalf("priority order not deterministic: %v vs %v", orderIDs(order), orderIDs(again))
	}
}
