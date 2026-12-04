package today

import (
	"testing"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// deal 是纯函数：从当日池中选出「seq 最小且用户未抽过」的一张。
// 技术方案 3.3.3 / 假设 A9：固定 seq 顺序，非随机。
func TestDealPicksSmallestAvailableSeq(t *testing.T) {
	pool := []domain.PoolEntry{{Seq: 1, CardID: 101}, {Seq: 2, CardID: 102}, {Seq: 3, CardID: 103}}
	drawn := map[int64]bool{}

	got, ok := deal(pool, drawn)
	if !ok {
		t.Fatal("expected a card, got none")
	}
	if got.Seq != 1 || got.CardID != 101 {
		t.Fatalf("want seq=1 card=101, got seq=%d card=%d", got.Seq, got.CardID)
	}
}

// 已抽第一张后，应发第二张，且跳过已抽的。
func TestDealSkipsAlreadyDrawn(t *testing.T) {
	pool := []domain.PoolEntry{{Seq: 1, CardID: 101}, {Seq: 2, CardID: 102}, {Seq: 3, CardID: 103}}
	drawn := map[int64]bool{101: true}

	got, ok := deal(pool, drawn)
	if !ok {
		t.Fatal("expected a card")
	}
	if got.Seq != 2 || got.CardID != 102 {
		t.Fatalf("want seq=2 card=102, got seq=%d card=%d", got.Seq, got.CardID)
	}
}

// 池中所有卡都已抽过 → 返回 false（对应 40904 池空）。
func TestDealReturnsFalseWhenExhausted(t *testing.T) {
	pool := []domain.PoolEntry{{Seq: 1, CardID: 101}, {Seq: 2, CardID: 102}}
	drawn := map[int64]bool{101: true, 102: true}

	if got, ok := deal(pool, drawn); ok {
		t.Fatalf("expected exhausted, got seq=%d", got.Seq)
	}
}

// 空池（未编排）同样返回 false。
func TestDealReturnsFalseOnEmptyPool(t *testing.T) {
	if _, ok := deal(nil, map[int64]bool{}); ok {
		t.Fatal("expected false on empty pool")
	}
}

// 池内 seq 乱序输入时，仍需按 seq 升序发牌（不依赖 DB 返回顺序）。
func TestDealIsOrderIndependent(t *testing.T) {
	pool := []domain.PoolEntry{{Seq: 3, CardID: 103}, {Seq: 1, CardID: 101}, {Seq: 2, CardID: 102}}

	got, ok := deal(pool, map[int64]bool{})
	if !ok {
		t.Fatal("expected a card")
	}
	if got.Seq != 1 {
		t.Fatalf("want seq=1 regardless of input order, got seq=%d", got.Seq)
	}
}

// 跳号池（seq=1,3,5，seq2 被撤稿移除）也要正确发牌，不要求 seq 连续。
func TestDealHandlesGappedSeq(t *testing.T) {
	pool := []domain.PoolEntry{{Seq: 1, CardID: 101}, {Seq: 3, CardID: 103}, {Seq: 5, CardID: 105}}

	got, ok := deal(pool, map[int64]bool{101: true})
	if !ok {
		t.Fatal("expected a card")
	}
	if got.Seq != 3 || got.CardID != 103 {
		t.Fatalf("want seq=3 card=103, got seq=%d card=%d", got.Seq, got.CardID)
	}
}

// 跨日不补抽：昨日抽过的卡不进入今日池，因此 deals 只看当日池 + 该用户对该卡的历史记录。
// 这里验证「池与已抽集合的交集为空时正常发第一张」。
func TestDealUnrelatedHistoryDoesNotBlock(t *testing.T) {
	pool := []domain.PoolEntry{{Seq: 1, CardID: 201}}
	drawn := map[int64]bool{101: true, 102: true} // 历史抽过的旧卡

	got, ok := deal(pool, drawn)
	if !ok || got.CardID != 201 {
		t.Fatalf("want card 201, got ok=%v card=%d", ok, got.CardID)
	}
}
