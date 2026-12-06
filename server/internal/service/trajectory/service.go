// Package trajectory 实现卡片库列表与我的轨迹统计。
// 统计口径统一为 cardsRead / disciplines / streakDays / preferredGrades（技术方案 4.2-⑦）。
// cardsRead 按 reading_progress.max_pct >= 80 计 [需-14]。
//
// 性能约定：统计走 SQL 聚合（store.TrajectoryStats），时间线按游标分页并批量取卡/block。
// 早期实现会把用户全部抽卡记录读进内存再逐条查卡（一年 7300 抽 ≈1.46 万次 SQL），
// 长历史用户单请求就能打满数据库，因此这里不允许再出现「无 limit 的全量遍历」。
package trajectory

import (
	"context"
	"sort"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// DefaultTrajectoryLimit 轨迹首页条数；MaxTrajectoryLimit 是单页上限。
const (
	DefaultTrajectoryLimit = 20
	MaxTrajectoryLimit     = 50
)

type Svc struct{ repo store.Repo }

func New(repo store.Repo) *Svc { return &Svc{repo: repo} }

type LibraryItem struct {
	CardNo         int32  `json:"cardNo"`
	CardNoLabel    string `json:"cardNoLabel"`
	BizDate        string `json:"bizDate"`
	Grade          string `json:"grade"`
	GradeLabel     string `json:"gradeLabel"`
	Discipline     string `json:"discipline"`
	Title          string `json:"title"`
	Summary        string `json:"summary"`
	ReadingMinutes int16  `json:"readingMinutes"`
	IsDrawn        bool   `json:"isDrawn"`
	IsCollected    bool   `json:"isCollected"`
}

type LibraryResult struct {
	Items       []LibraryItem  `json:"items"`
	NextCursor  *int32         `json:"nextCursor"`
	HasMore     bool           `json:"hasMore"`
	GradeFacets map[string]int `json:"gradeFacets"`
}

// Library 卡片库列表。游标用 cardNo 递减（已发布卡按卡号倒序）。
func (s *Svc) Library(ctx context.Context, userID int64, grades []domain.Grade, cursor int32, limit int) (*LibraryResult, error) {
	// 多取一条判断 hasMore
	cards, err := s.repo.PublishedCards(ctx, grades, cursor, limit+1)
	if err != nil {
		return nil, err
	}
	hasMore := len(cards) > limit
	if hasMore {
		cards = cards[:limit]
	}

	drawn, err := s.repo.DrawedCardIDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	// 收藏与阅读进度一次取回（原来 Collections + ProgressByUser 两次查询）。
	states, err := s.repo.UserCardState(ctx, userID)
	if err != nil {
		return nil, err
	}

	res := &LibraryResult{Items: []LibraryItem{}, HasMore: hasMore}
	for _, c := range cards {
		bizDate := ""
		if c.PublishedAt != nil {
			bizDate = c.PublishedAt.Format("2006-01-02")
		}
		res.Items = append(res.Items, LibraryItem{
			CardNo: c.CardNo, CardNoLabel: c.CardNoLabel(), BizDate: bizDate,
			Grade: string(c.Grade), GradeLabel: c.Grade.Label(), Discipline: c.Discipline,
			Title: c.Title, Summary: c.Summary, ReadingMinutes: c.ReadingMinutes,
			IsDrawn: drawn[c.ID], IsCollected: states[c.ID].Collected,
		})
	}
	if hasMore && len(res.Items) > 0 {
		last := res.Items[len(res.Items)-1].CardNo
		res.NextCursor = &last
	}

	facets, err := s.repo.GradeFacets(ctx)
	if err != nil {
		return nil, err
	}
	res.GradeFacets = map[string]int{}
	for g, n := range facets {
		res.GradeFacets[string(g)] = n
	}
	return res, nil
}

type GradeRatio struct {
	Grade      string  `json:"grade"`
	GradeLabel string  `json:"gradeLabel"`
	Ratio      float64 `json:"ratio"`
}

type Stats struct {
	CardsRead       int          `json:"cardsRead"`
	Disciplines     int          `json:"disciplines"`
	StreakDays      int          `json:"streakDays"`
	TotalDrawn      int          `json:"totalDrawn"`
	PreferredGrades []GradeRatio `json:"preferredGrades"`
}

type TimelineItem struct {
	IsCollected bool   `json:"isCollected"`
	Cover       string `json:"cover,omitempty"`
	CardNo      int32  `json:"cardNo"`
	CardNoLabel string `json:"cardNoLabel"`
	BizDate     string `json:"bizDate"`
	Title       string `json:"title"`
	Grade       string `json:"grade"`
	GradeLabel  string `json:"gradeLabel"`
	MaxPct      int16  `json:"maxPct"`
}

type TrajectoryResult struct {
	Stats       Stats          `json:"stats"`
	Timeline    []TimelineItem `json:"timeline"`
	NextCursor  *int64         `json:"nextCursor"`
	HasMore     bool           `json:"hasMore"`
	GuestNotice string         `json:"guestNotice,omitempty"`
}

// Trajectory 返回轨迹统计与一页时间线。
// cursor 为上一页的 nextCursor（0 表示第一页）；stats 始终基于全量聚合，不受分页影响。
func (s *Svc) Trajectory(ctx context.Context, userID int64, cursor int64, limit int) (*TrajectoryResult, error) {
	limit = clampLimit(limit)
	if cursor < 0 {
		cursor = 0
	}

	u, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	raw, err := s.repo.TrajectoryStats(ctx, userID)
	if err != nil {
		return nil, err
	}

	// 多取一条判断 hasMore
	draws, err := s.repo.UserDrawsPaged(ctx, userID, cursor, limit+1)
	if err != nil {
		return nil, err
	}
	hasMore := len(draws) > limit
	if hasMore {
		draws = draws[:limit]
	}
	var nextCursor *int64
	if hasMore && len(draws) > 0 {
		last := draws[len(draws)-1].ID
		nextCursor = &last
	}

	cardIDs := make([]int64, 0, len(draws))
	for _, d := range draws {
		cardIDs = append(cardIDs, d.CardID)
	}
	cards, err := s.repo.GetCardsByIDs(ctx, cardIDs)
	if err != nil {
		return nil, err
	}
	blocks, err := s.repo.BlocksByCardIDs(ctx, cardIDs)
	if err != nil {
		return nil, err
	}
	states, err := s.repo.UserCardState(ctx, userID)
	if err != nil {
		return nil, err
	}

	res := &TrajectoryResult{Timeline: []TimelineItem{}, NextCursor: nextCursor, HasMore: hasMore}
	if u.IsGuest {
		res.GuestNotice = "绑定知乎账号后可长期同步阅读轨迹"
	}

	for _, d := range draws {
		c := cards[d.CardID]
		if c == nil {
			continue
		}
		st := states[d.CardID]
		cover := ""
		if editorial := domain.EditorialFrom(blocks[c.ID]); editorial != nil {
			cover = editorial.Cover
		}
		res.Timeline = append(res.Timeline, TimelineItem{
			IsCollected: st.Collected, Cover: cover,
			CardNo: c.CardNo, CardNoLabel: c.CardNoLabel(), BizDate: d.BizDate,
			Title: c.Title, Grade: string(c.Grade), GradeLabel: c.Grade.Label(), MaxPct: st.MaxPct,
		})
	}

	days := make(map[string]bool, len(raw.Days))
	for _, d := range raw.Days {
		days[d] = true
	}
	res.Stats = Stats{
		CardsRead:       raw.CardsRead,
		Disciplines:     raw.Disciplines,
		TotalDrawn:      raw.TotalDrawn,
		StreakDays:      streak(days),
		PreferredGrades: topGrades(raw.GradeCount, raw.CardsRead),
	}
	return res, nil
}

// clampLimit 把分页参数收进合法区间（非法值不报错，保持老客户端兼容）。
func clampLimit(limit int) int {
	if limit <= 0 {
		return DefaultTrajectoryLimit
	}
	if limit > MaxTrajectoryLimit {
		return MaxTrajectoryLimit
	}
	return limit
}

// streak 连续抽卡天数（当日至少抽过一张即算），从最近一天往前推。
func streak(days map[string]bool) int {
	if len(days) == 0 {
		return 0
	}
	keys := make([]string, 0, len(days))
	for k := range days {
		keys = append(keys, k)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))

	cur, err := time.Parse("2006-01-02", keys[0])
	if err != nil {
		return 0
	}
	n := 0
	for {
		if !days[cur.Format("2006-01-02")] {
			break
		}
		n++
		cur = cur.AddDate(0, 0, -1)
	}
	return n
}

func topGrades(counts map[domain.Grade]int, total int) []GradeRatio {
	out := []GradeRatio{}
	if total == 0 {
		return out
	}
	type kv struct {
		g domain.Grade
		n int
	}
	var list []kv
	for g, n := range counts {
		list = append(list, kv{g, n})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].n != list[j].n {
			return list[i].n > list[j].n
		}
		return list[i].g < list[j].g // 平票时按枚举名定序，保证输出稳定
	})
	for i, e := range list {
		if i >= 2 {
			break
		}
		out = append(out, GradeRatio{
			Grade: string(e.g), GradeLabel: e.g.Label(),
			Ratio: float64(int(float64(e.n)/float64(total)*100+0.5)) / 100,
		})
	}
	return out
}
