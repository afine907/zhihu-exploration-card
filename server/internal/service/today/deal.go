package today

import (
	"hash/fnv"
	"math/rand"
	"sort"
	"strconv"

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

// dealOrder 返回某个用户当日的发牌顺序。
//
// 每天 20 张卡是同一套，但顺序按 (userID, bizDate) 做确定性洗牌：
//   - 不同账号抽到的第一张不同，抽卡才有「相遇」感，也不会所有游客看到同一套进度；
//   - 同一用户当天刷新、重试、换副本，顺序不变，客服与日志仍可复现。
//
// 先按 seq 排序再洗牌，保证结果不依赖数据库返回顺序；
// 唯一性仍由 uk_draw_user_card 保证，这里的顺序只决定「下一张是哪张」。
func dealOrder(pool []domain.PoolEntry, userID int64, bizDate string) []domain.PoolEntry {
	ordered := sortedPool(pool)
	h := fnv.New64a()
	_, _ = h.Write([]byte(strconv.FormatInt(userID, 10)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(bizDate))
	r := rand.New(rand.NewSource(int64(h.Sum64())))
	r.Shuffle(len(ordered), func(i, j int) {
		ordered[i], ordered[j] = ordered[j], ordered[i]
	})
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
