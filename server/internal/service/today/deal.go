package today

import (
	"sort"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// sortedPool 按 seq 升序返回池的副本。
// 发牌重试时只在循环外排一次序（原来每次 deal 都重排整池）。
func sortedPool(pool []domain.PoolEntry) []domain.PoolEntry {
	sorted := make([]domain.PoolEntry, len(pool))
	copy(sorted, pool)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Seq < sorted[j].Seq })
	return sorted
}

// dealSorted 从已按 seq 升序的池中选出「seq 最小且该用户未抽过」的一张。
// 返回 false 表示池空或已抽完，调用方映射为 domain.ErrPoolExhausted。
func dealSorted(sorted []domain.PoolEntry, drawn map[int64]bool) (domain.PoolEntry, bool) {
	for _, p := range sorted {
		if !drawn[p.CardID] {
			return p, true
		}
	}
	return domain.PoolEntry{}, false
}

// deal 从当日池中选出「seq 最小且该用户未抽过」的一张。
// 对应技术方案 3.3.3 发牌算法与假设 A9（固定 seq 顺序，非随机）。
//
// 纯函数、无 IO：入参池与已抽集合都由调用方提供，便于表驱动测试。
// 单次发牌用；重试循环里应改用 sortedPool + dealSorted，避免重复排序。
func deal(pool []domain.PoolEntry, drawn map[int64]bool) (domain.PoolEntry, bool) {
	if len(pool) == 0 {
		return domain.PoolEntry{}, false
	}
	return dealSorted(sortedPool(pool), drawn)
}
