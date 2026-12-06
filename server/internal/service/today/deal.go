package today

import (
	"math/rand/v2"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// deal 从当日还可抽的卡中等概率挑选一张。池内 seq 只用于标记编排位置。
func deal(pool []domain.PoolEntry, drawn map[int64]bool) (domain.PoolEntry, bool) {
	eligible := make([]domain.PoolEntry, 0, len(pool))
	for _, p := range pool {
		if !drawn[p.CardID] {
			eligible = append(eligible, p)
		}
	}
	if len(eligible) == 0 {
		return domain.PoolEntry{}, false
	}
	return eligible[rand.IntN(len(eligible))], true
}
