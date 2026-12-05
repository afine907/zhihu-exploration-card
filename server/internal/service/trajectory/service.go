// Package trajectory 实现卡片库列表与我的轨迹统计。
// 统计口径统一为 cardsRead / disciplines / streakDays / preferredGrades（技术方案 4.2-⑦）。
// cardsRead 按 reading_progress.max_pct >= 80 计 [需-14]。
package trajectory

import (
	"context"
	"sort"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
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
	colls, err := s.repo.Collections(ctx, userID)
	if err != nil {
		return nil, err
	}
	collected := make(map[int64]bool, len(colls))
	for _, c := range colls {
		collected[c.CardID] = true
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
			IsDrawn: drawn[c.ID], IsCollected: collected[c.ID],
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
	GuestNotice string         `json:"guestNotice,omitempty"`
}

func (s *Svc) Trajectory(ctx context.Context, userID int64) (*TrajectoryResult, error) {
	u, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	draws, err := s.repo.UserDrawsPaged(ctx, userID, 0, 100)
	if err != nil {
		return nil, err
	}
	// 轨迹保留全部抽卡记录，不把超过首页大小的记录静默截断。
	for len(draws) > 0 && len(draws)%100 == 0 {
		more, err := s.repo.UserDrawsPaged(ctx, userID, draws[len(draws)-1].ID, 100)
		if err != nil {
			return nil, err
		}
		draws = append(draws, more...)
		if len(more) < 100 {
			break
		}
	}
	collections, err := s.repo.Collections(ctx, userID)
	if err != nil {
		return nil, err
	}
	collected := map[int64]bool{}
	for _, c := range collections {
		collected[c.CardID] = true
	}
	progress, err := s.repo.ProgressByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	res := &TrajectoryResult{Timeline: []TimelineItem{}}
	if u.IsGuest {
		res.GuestNotice = "绑定知乎账号后可长期同步阅读轨迹"
	}

	disciplines := map[string]bool{}
	gradeCount := map[domain.Grade]int{}
	days := map[string]bool{}
	readCount := 0

	for _, d := range draws {
		c, err := s.repo.GetCardByID(ctx, d.CardID)
		if err != nil {
			continue
		}
		p := progress[d.CardID]
		blocks, err := s.repo.CardBlocks(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		cover := ""
		if editorial := domain.EditorialFrom(blocks); editorial != nil {
			cover = editorial.Cover
		}
		// cardsRead 口径 [需-14]
		if p.MaxPct >= domain.ProgressCompletedPct {
			readCount++
			disciplines[c.Discipline] = true
			gradeCount[c.Grade]++
		}
		days[d.BizDate] = true
		res.Timeline = append(res.Timeline, TimelineItem{
			IsCollected: collected[d.CardID], Cover: cover,
			CardNo: c.CardNo, CardNoLabel: c.CardNoLabel(), BizDate: d.BizDate,
			Title: c.Title, Grade: string(c.Grade), GradeLabel: c.Grade.Label(), MaxPct: p.MaxPct,
		})
	}

	res.Stats = Stats{
		CardsRead:       readCount,
		Disciplines:     len(disciplines),
		TotalDrawn:      len(draws),
		StreakDays:      streak(days),
		PreferredGrades: topGrades(gradeCount, readCount),
	}
	return res, nil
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
