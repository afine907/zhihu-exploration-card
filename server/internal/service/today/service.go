// Package today 实现当日候选池与连抽（技术方案 3.3.1 / 3.3.3 / 3.4）。
// 每日最多十抽；抽卡与阅读历史分开，已读卡不再发放。
// 额度与请求幂等都由 Repo.DealDraw 的数据库事务保证。
package today

import (
	"context"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// BizDateLayout 业务日期格式。
const BizDateLayout = "2006-01-02"

// 日切按自然日 0 点（Asia/Shanghai）。早期方案曾定在 04:00 以避免跨零点阅读被切断，
// 产品最终要求「每日 0 点重置」，因此 BizDate 与 NextResetAt 都以 00:00 为界。
//
// BizDateAt 由 main 的 seed 归属日与服务共用，避免两处各写一套时区逻辑。

// Svc 当日卡组服务。
type Svc struct {
	repo store.Repo
	now  func() time.Time
	// 兼容原装配接口；抽卡幂等已移至 Repo.DealDraw 的同一事务。
	idem IdemStore
}

func New(repo store.Repo) *Svc {
	return &Svc{repo: repo, now: time.Now, idem: NewMemIdemStore()}
}

// WithIdemStore 注入幂等存储（生产用 NewPGIdemStore）。
// 传 nil 表示沿用默认进程内实现，避免调用方漏配导致空指针。
func (s *Svc) WithIdemStore(st IdemStore) *Svc {
	if st != nil {
		s.idem = st
	}
	return s
}

// WithClock 注入时钟，供日切测试使用。
func (s *Svc) WithClock(f func() time.Time) *Svc {
	s.now = f
	return s
}

// BizDate 返回业务日期（Asia/Shanghai 自然日）。
func (s *Svc) BizDate() string {
	return BizDateAt(s.now())
}

// BizDateAt 把任意时刻换算成 Asia/Shanghai 的业务日期。
func BizDateAt(at time.Time) string {
	return at.In(shanghai()).Format(BizDateLayout)
}

// NextResetAt 下一次日切时刻：Asia/Shanghai 次日 00:00。
func (s *Svc) NextResetAt() time.Time {
	t := s.now().In(shanghai())
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, shanghai()).AddDate(0, 0, 1)
}

func shanghai() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		// Windows 缺少 tzdata 时退化为固定 +08:00，避免服务启动失败
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

// CardBack 卡背展示信息。按技术方案 3.3.1 规则 1，不含真实卡号。
type CardBack struct {
	CardNoLabel string `json:"cardNoLabel"`
	BrandMark   string `json:"brandMark"`
}

// DrawnCard 已抽到的卡片摘要。
type DrawnCard struct {
	Editorial      *domain.Editorial `json:"editorial,omitempty"`
	CardNo         int32             `json:"cardNo"`
	CardNoLabel    string            `json:"cardNoLabel"`
	DrawSeq        int               `json:"drawSeq"`
	DrawnAt        string            `json:"drawnAt"`
	Grade          string            `json:"grade"`
	GradeLabel     string            `json:"gradeLabel"`
	Discipline     string            `json:"discipline"`
	SubTopic       string            `json:"subTopic,omitempty"`
	Title          string            `json:"title"`
	Summary        string            `json:"summary"`
	ReadingMinutes int16             `json:"readingMinutes"`
	Verifier       string            `json:"verifier"`
	VerifiedAt     string            `json:"verifiedAt"`
	SourceCount    int16             `json:"sourceCount"`
	IsCollected    bool              `json:"isCollected"`
	IsWithdrawn    bool              `json:"isWithdrawn"`
	ProgressMaxPct int16             `json:"progressMaxPct"`
	Completed      bool              `json:"completed"`
}

// JustDrawn 本次新抽到的卡。
type JustDrawn struct {
	CardNo      int32  `json:"cardNo"`
	CardNoLabel string `json:"cardNoLabel"`
	DrawSeq     int    `json:"drawSeq"`
	Title       string `json:"title"`
	// CardID 必须参与 JSON 编解码：幂等记录以 JSON 持久化，
	// 用 json:"-" 会让回放时 CardID 丢失（已被 TestDrawIdempotentReplay 捕获）。
	// 对外不暴露，由传输层 todayPayload 统一剥离。
	CardID int64 `json:"cardId"`
}

// View 今日页渲染快照（技术方案 4.2-①）。
type View struct {
	BizDate        string      `json:"bizDate"`
	DrawState      string      `json:"drawState"`
	PoolSize       int         `json:"poolSize"`
	DrawnCount     int         `json:"drawnCount"`
	Remaining      int         `json:"remaining"`
	DrawnCards     []DrawnCard `json:"drawnCards"`
	JustDrawn      *JustDrawn  `json:"justDrawn"`
	CardBack       CardBack    `json:"cardBack"`
	NextResetAt    string      `json:"nextResetAt"`
	NextReadyAt    string      `json:"nextReadyAt,omitempty"`
	Reason         string      `json:"reason,omitempty"`
	DailyLimit     int         `json:"dailyLimit"`
	AvailableCount int         `json:"availableCount"`

	// 内部字段，不参与 JSON
	IdempotentReplay bool `json:"-"`
}

const placeholderCardNo = "NO. ???"

// View 读取当前用户今日状态，不做任何写入。
func (s *Svc) View(ctx context.Context, userID int64) (*View, error) {
	return s.view(ctx, userID, 0, false)
}

func (s *Svc) view(ctx context.Context, userID int64, justCardID int64, replay bool) (*View, error) {
	u, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.MergedInto != nil {
		return nil, domain.ErrMergedAccount
	}

	bizDate := s.BizDate()
	pool, err := s.repo.DailyPool(ctx, bizDate)
	if err != nil {
		return nil, err
	}

	v := &View{
		BizDate:     bizDate,
		PoolSize:    len(pool),
		DailyLimit:  domain.DailyDrawLimit,
		DrawnCards:  []DrawnCard{},
		CardBack:    CardBack{CardNoLabel: placeholderCardNo, BrandMark: "ZHIHU · EXPLORE"},
		NextResetAt: s.NextResetAt().Format(time.RFC3339),
	}

	if len(pool) == 0 {
		v.DrawState = string(domain.StateNotReady)
		v.Reason = "scheduling"
		v.NextReadyAt = v.NextResetAt
		return v, nil
	}

	draws, err := s.repo.UserDrawsByDate(ctx, userID, bizDate)
	if err != nil {
		return nil, err
	}
	v.DrawnCount = len(draws)
	read, err := s.repo.ReadCardIDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	drawn := map[int64]bool{}
	for _, d := range draws {
		drawn[d.CardID] = true
	}
	for _, p := range pool {
		if !read[p.CardID] && !drawn[p.CardID] {
			v.AvailableCount++
		}
	}
	v.Remaining = min(max(0, domain.DailyDrawLimit-v.DrawnCount), v.AvailableCount)
	if v.Remaining == 0 {
		if v.DrawnCount >= domain.DailyDrawLimit {
			v.Reason = "daily_limit"
		} else {
			v.Reason = "caught_up"
		}
	}

	collected := map[int64]bool{}
	progress := map[int64]domain.ReadingProgress{}
	if v.DrawnCount > 0 {
		colls, err := s.repo.Collections(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, c := range colls {
			collected[c.CardID] = true
		}
		progress, err = s.repo.ProgressByUser(ctx, userID)
		if err != nil {
			return nil, err
		}
	}

	for i, d := range draws {
		card, err := s.repo.GetCardByID(ctx, d.CardID)
		if err != nil {
			continue // 卡被物理删除时跳过，不让单个坏数据阻断整页
		}
		dc := DrawnCard{
			CardNo:         card.CardNo,
			CardNoLabel:    card.CardNoLabel(),
			DrawSeq:        i + 1,
			DrawnAt:        d.DrawnAt.Format(time.RFC3339),
			Grade:          string(card.Grade),
			GradeLabel:     card.Grade.Label(),
			Discipline:     card.Discipline,
			SubTopic:       card.SubTopic,
			Title:          card.Title,
			Summary:        card.Summary,
			ReadingMinutes: card.ReadingMinutes,
			Verifier:       card.Verifier,
			VerifiedAt:     card.VerifiedAt.Format(BizDateLayout),
			SourceCount:    card.SourceCount,
			IsCollected:    collected[card.ID],
			IsWithdrawn:    card.Status != domain.CardPublished,
		}
		blocks, err := s.repo.CardBlocks(ctx, card.ID)
		if err != nil {
			return nil, err
		}
		dc.Editorial = domain.EditorialFrom(blocks)
		if p, ok := progress[card.ID]; ok {
			dc.ProgressMaxPct = p.MaxPct
			dc.Completed = p.MaxPct >= domain.ProgressCompletedPct
		}
		v.DrawnCards = append(v.DrawnCards, dc)

		if card.ID == justCardID {
			v.JustDrawn = &JustDrawn{
				CardNo: card.CardNo, CardNoLabel: card.CardNoLabel(),
				DrawSeq: i + 1, Title: card.Title, CardID: card.ID,
			}
		}
	}

	switch {
	case v.Remaining <= 0:
		v.DrawState = string(domain.StateExhausted)
	case v.DrawnCount <= 0:
		v.DrawState = string(domain.StateFresh)
	default:
		v.DrawState = string(domain.StatePartial)
	}
	v.IdempotentReplay = replay
	return v, nil
}

// Draw 抽一张当日未抽过的卡。
// 幂等语义（技术方案 4.2-②）：同一 key 重放返回上次结果，不额外消耗。
func (s *Svc) Draw(ctx context.Context, userID int64, idemKey string) (*View, error) {

	u, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.MergedInto != nil {
		return nil, domain.ErrMergedAccount
	}

	bizDate := s.BizDate()
	pool, err := s.repo.DailyPool(ctx, bizDate)
	if err != nil {
		return nil, err
	}
	if len(pool) == 0 {
		return nil, domain.ErrTodayNotReady
	}

	draws, err := s.repo.UserDrawsByDate(ctx, userID, bizDate)
	if err != nil {
		return nil, err
	}
	drawn := make(map[int64]bool, len(draws))
	for _, d := range draws {
		drawn[d.CardID] = true
	}
	read, err := s.repo.ReadCardIDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	for id := range read {
		drawn[id] = true
	}

	// 有界重试：并发请求可能抢走同一张卡，冲突后换下一张（技术方案 3.4）。
	// 重试上限 = 池容量，不可能无界循环。
	for attempt := 0; attempt < len(pool); attempt++ {
		next, ok := deal(pool, drawn)
		if !ok {
			next = pool[0]
		}
		draw, replay, err := s.repo.DealDraw(ctx, userID, bizDate, next.CardID, next.Seq, s.now().UTC(), idemKey)
		if err == nil {
			v, verr := s.view(ctx, userID, draw.CardID, replay)
			if verr != nil {
				return nil, verr
			}

			return v, nil
		}
		if err != store.ErrDuplicateDraw {
			return nil, err
		}
		if !ok {
			return nil, domain.ErrPoolExhausted
		}
		drawn[next.CardID] = true // 被并发请求抽走，试下一张
	}
	return nil, domain.ErrPoolExhausted
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
