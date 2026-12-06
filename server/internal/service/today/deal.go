package today

import (
	"hash/fnv"
	"math/rand"
	"sort"
	"strconv"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// sortedPool 按「优先级升序、同优先级 seq 升序」返回池的副本。
// 预置卡（priority=0）先于 Agent 卡（priority=1）发牌。
func sortedPool(pool []domain.PoolEntry) []domain.PoolEntry {
	sorted := make([]domain.PoolEntry, len(pool))
	copy(sorted, pool)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Priority != sorted[j].Priority {
			return sorted[i].Priority < sorted[j].Priority
		}
		return sorted[i].Seq < sorted[j].Seq
	})
	return sorted
}

// dealOrder 返回某个用户当日的发牌顺序。
//
// 每天 20 张卡是同一套，但顺序按 (userID, bizDate) 做确定性洗牌：
//   - 不同账号抽到的第一张不同，抽卡才有「相遇」感，也不会所有游客看到同一套进度；
//   - 同一用户当天刷新、重试、换副本，顺序不变，客服与日志仍可复现。
//
// v0.5 起先按优先级分组：预置卡（0）整组排在 Agent 卡（1）之前，
// 组内再按 (userID, bizDate) 洗牌。这样新用户先看到预置插画卡，
// 读完预置卡后自然进入 Agent 生产的卡片，同时保留「同组内相遇感」。
func dealOrder(pool []domain.PoolEntry, userID int64, bizDate string) []domain.PoolEntry {
	ordered := sortedPool(pool)
	h := fnv.New64a()
	_, _ = h.Write([]byte(strconv.FormatInt(userID, 10)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(bizDate))
	r := rand.New(rand.NewSource(int64(h.Sum64())))
	for start := 0; start < len(ordered); {
		end := start + 1
		for end < len(ordered) && ordered[end].Priority == ordered[start].Priority {
			end++
		}
		group := ordered[start:end]
		r.Shuffle(len(group), func(i, j int) {
			group[i], group[j] = group[j], group[i]
		})
		start = end
	}
	return ordered
}

// dealSorted 从已排好的顺序中选出「第一张该用户未抽过」的卡。
// 返回 false 表示池空或已抽完，调用方映射为 domain.ErrPoolExhausted。
func dealSorted(order []domain.PoolEntry, drawn map[int64]bool) (domain.PoolEntry, bool) {
	for _, p := range order {
		if !drawn[p.CardID] {
			return p, true
		}
	}
	return domain.PoolEntry{}, false
}

// deal 从当日池中按该用户当日的顺序选出下一张。
//
// 纯函数、无 IO：入参池与已抽集合都由调用方提供，便于表驱动测试。
// 单次发牌用；重试循环里应改用 dealOrder + dealSorted，避免重复洗牌。
func deal(pool []domain.PoolEntry, drawn map[int64]bool, userID int64, bizDate string) (domain.PoolEntry, bool) {
	if len(pool) == 0 {
		return domain.PoolEntry{}, false
	}
	return dealSorted(dealOrder(pool, userID, bizDate), drawn)
}
