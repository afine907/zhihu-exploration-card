// Package card 实现卡片正文读取、投票、收藏与阅读进度。
// 权限核心：未抽到的「当日池内卡」不可读（防 cardNo 枚举提前看到今日池），
// 但历史已发布卡可直接读（卡片库入口）。见技术方案 3.5 / 错误码 40302。
package card

import (
	"context"
	"encoding/json"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/service/today"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

func nowUTC() time.Time { return time.Now().UTC() }

// 投票选项白名单（技术方案 4.3）。
var validOptions = map[string]bool{"low": true, "optimal": true, "high": true}

// MinDistributionSample 样本不足时不下发占比（技术方案 4.3）。
const MinDistributionSample int64 = 20

type Svc struct {
	repo store.Repo
	now  func() time.Time
}

func New(repo store.Repo) *Svc { return &Svc{repo: repo, now: nowUTC} }

func (s *Svc) WithClock(f func() time.Time) *Svc { s.now = f; return s }

// Block 正文区块的对外表示。
type Block struct {
	ID           int64           `json:"id"`
	Seq          int16           `json:"seq"`
	Type         string          `json:"type"`
	Grade        string          `json:"grade,omitempty"`
	GradeLabel   string          `json:"gradeLabel,omitempty"`
	Payload      json.RawMessage `json:"payload"`
	UserVote     *string         `json:"userVote,omitempty"`
	Distribution map[string]any  `json:"distribution,omitempty"`
}

type Source struct {
	Seq          int16  `json:"seq"`
	Citation     string `json:"citation"`
	URL          string `json:"url,omitempty"`
	PeerReviewed bool   `json:"peerReviewed"`
}

type Detail struct {
	Editorial       *domain.Editorial `json:"editorial,omitempty"`
	CardNo          int32             `json:"cardNo"`
	CardNoLabel     string            `json:"cardNoLabel"`
	Grade           string            `json:"grade"`
	GradeLabel      string            `json:"gradeLabel"`
	GradeRationale  string            `json:"gradeRationale,omitempty"`
	Discipline      string            `json:"discipline"`
	SubTopic        string            `json:"subTopic,omitempty"`
	Title           string            `json:"title"`
	Summary         string            `json:"summary"`
	Verifier        string            `json:"verifier"`
	VerifiedAt      string            `json:"verifiedAt"`
	ReadingMinutes  int16             `json:"readingMinutes"`
	ReadingBoundary string            `json:"readingBoundary"`
	IsCollected     bool              `json:"isCollected"`
	IsWithdrawn     bool              `json:"isWithdrawn"`
	Blocks          []Block           `json:"blocks"`
	Sources         Sources           `json:"sources"`
	Progress        Progress          `json:"readingProgress"`
}

type Sources struct {
	Summary string   `json:"summary"`
	Count   int16    `json:"count"`
	Items   []Source `json:"items"`
}

type Progress struct {
	MaxPct    int16 `json:"maxPct"`
	Completed bool  `json:"completed"`
}

const readingBoundaryText = "本页由今日探索卡展开而成，不含评论区或「下一张」连续推送。"

// canRead 判断用户是否可读该卡。
// 规则：已抽过 → 可读；否则若该卡在「任意一天的候选池」中且用户未抽到 → 拒绝；
// 不在任何池中的已发布卡（历史卡/常青卡）→ 可读。
func (s *Svc) canRead(ctx context.Context, userID int64, c *domain.Card) (bool, error) {
	// 单卡 EXISTS 判定，替代「把用户全部已抽卡拉回来再查 map」。
	drawn, err := s.repo.IsDrawn(ctx, userID, c.ID)
	if err != nil {
		return false, err
	}
	if drawn {
		return true, nil
	}
	read, err := s.repo.ReadCardIDs(ctx, userID)
	if err != nil {
		return false, err
	}
	if read[c.ID] {
		return true, nil
	}
	inPool, err := s.repo.IsCardPooled(ctx, c.ID)
	if err != nil {
		return false, err
	}
	return !inPool, nil
}

func (s *Svc) readableCard(ctx context.Context, userID int64, cardNo int32) (*domain.Card, error) {
	c, err := s.repo.GetCard(ctx, cardNo)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CardPublished && c.Status != domain.CardWithdrawn {
		// 未发布的卡对外等同不存在，避免泄露编排中的内容
		return nil, domain.ErrCardNotFound
	}
	ok, err := s.canRead(ctx, userID, c)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.ErrCardNotUnlocked
	}
	return c, nil
}

func (s *Svc) GetCard(ctx context.Context, userID int64, cardNo int32) (*Detail, error) {
	c, err := s.readableCard(ctx, userID, cardNo)
	if err != nil {
		return nil, err
	}
	return s.buildDetail(ctx, userID, c)
}

func (s *Svc) buildDetail(ctx context.Context, userID int64, c *domain.Card) (*Detail, error) {
	blocks, err := s.repo.CardBlocks(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	sources, err := s.repo.CardSources(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	// 收藏与阅读进度一次取回（原来 IsCollected + ProgressByUser 两次查询）。
	states, err := s.repo.UserCardState(ctx, userID)
	if err != nil {
		return nil, err
	}
	st := states[c.ID]

	d := &Detail{
		Editorial: domain.EditorialWithTranslation(blocks),
		CardNo:    c.CardNo, CardNoLabel: c.CardNoLabel(),
		Grade: string(c.Grade), GradeLabel: c.Grade.Label(), GradeRationale: c.GradeRationale,
		Discipline: c.Discipline, SubTopic: c.SubTopic, Title: c.Title, Summary: c.Summary,
		Verifier: c.Verifier, VerifiedAt: c.VerifiedAt.Format("2006-01-02"),
		ReadingMinutes: c.ReadingMinutes, ReadingBoundary: readingBoundaryText,
		IsCollected: st.Collected, IsWithdrawn: c.Status != domain.CardPublished,
		Blocks: []Block{},
		Sources: Sources{
			Count:   c.SourceCount,
			Items:   []Source{},
			Summary: "参考来源 " + itoa16(c.SourceCount) + " 项；署名、出处与证据类型见下方。",
		},
	}
	if st.MaxPct > 0 {
		d.Progress = Progress{MaxPct: st.MaxPct, Completed: st.MaxPct >= domain.ProgressCompletedPct}
	}

	// 一次取回所有投票块的计数，避免每个 inline_poll 各查一次。
	var pollBlockIDs []int64
	for _, b := range blocks {
		if b.Type == "inline_poll" {
			pollBlockIDs = append(pollBlockIDs, b.ID)
		}
	}
	var pollCounters map[int64]map[string]int64
	if len(pollBlockIDs) > 0 {
		pollCounters, err = s.repo.PollCountersByBlockIDs(ctx, pollBlockIDs)
		if err != nil {
			return nil, err
		}
	}

	for _, b := range blocks {
		if b.Type == "editorial_en" {
			continue
		}
		ob := Block{ID: b.ID, Seq: b.Seq, Type: b.Type, Payload: json.RawMessage(b.Payload)}
		if b.Grade != "" {
			ob.Grade = string(b.Grade)
			ob.GradeLabel = b.Grade.Label()
		}
		if b.Type == "inline_poll" {
			vote, err := s.repo.GetPoll(ctx, userID, b.ID)
			if err != nil {
				return nil, err
			}
			if vote != nil {
				v := vote.OptionKey
				ob.UserVote = &v
			}
			ob.Distribution = distributionFrom(pollCounters[b.ID])
		}
		d.Blocks = append(d.Blocks, ob)
	}
	for _, src := range sources {
		d.Sources.Items = append(d.Sources.Items, Source{
			Seq: src.Seq, Citation: src.Citation, URL: src.URL, PeerReviewed: src.PeerReviewed,
		})
	}
	return d, nil
}

// VoteResult 投票结果。
type VoteResult struct {
	UserVote     string         `json:"userVote"`
	IsCorrect    bool           `json:"isCorrect"`
	Repeated     bool           `json:"repeated,omitempty"`
	Distribution map[string]any `json:"distribution"`
}

// Vote 提交内嵌思考投票。重复投票不报错，静默返回首次选择（技术方案 2.6.4）。
func (s *Svc) Vote(ctx context.Context, userID int64, cardNo int32, blockID int64, option string) (*VoteResult, error) {
	if !validOptions[option] {
		return nil, domain.ErrInvalidOption
	}
	c, err := s.repo.GetCard(ctx, cardNo)
	if err != nil {
		return nil, err
	}
	ok, err := s.canRead(ctx, userID, c)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.ErrCardNotUnlocked
	}

	blocks, err := s.repo.CardBlocks(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	belongs := false
	for _, block := range blocks {
		if block.ID == blockID && block.Type == "inline_poll" {
			belongs = true
			break
		}
	}
	if !belongs {
		return nil, domain.ErrInvalidParam
	}
	existing, err := s.repo.GetPoll(ctx, userID, blockID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		dist, err := s.distribution(ctx, blockID)
		if err != nil {
			return nil, err
		}
		return &VoteResult{
			UserVote: existing.OptionKey, IsCorrect: s.isCorrect(ctx, blockID, existing.OptionKey),
			Repeated: true, Distribution: dist,
		}, nil
	}

	if err := s.repo.InsertPoll(ctx, domain.Poll{UserID: userID, BlockID: blockID, OptionKey: option}); err != nil {
		if err == store.ErrDuplicateVote {
			// 并发重复投票：退化为「采用已有选择」，与串行重复路径一致
			cur, gerr := s.repo.GetPoll(ctx, userID, blockID)
			if gerr != nil || cur == nil {
				return nil, domain.ErrAlreadyVoted
			}
			dist, _ := s.distribution(ctx, blockID)
			return &VoteResult{UserVote: cur.OptionKey, IsCorrect: s.isCorrect(ctx, blockID, cur.OptionKey),
				Repeated: true, Distribution: dist}, nil
		}
		return nil, err
	}
	if err := s.repo.IncrPollCounter(ctx, blockID, option); err != nil {
		return nil, err
	}
	dist, err := s.distribution(ctx, blockID)
	if err != nil {
		return nil, err
	}
	return &VoteResult{UserVote: option, IsCorrect: s.isCorrect(ctx, blockID, option), Distribution: dist}, nil
}

// distribution 返回各选项占比；样本 < MinDistributionSample 时返回 nil（不展示）。
func (s *Svc) distribution(ctx context.Context, blockID int64) (map[string]any, error) {
	counters, err := s.repo.PollCounters(ctx, blockID)
	if err != nil {
		return nil, err
	}
	return distributionFrom(counters), nil
}

// distributionFrom 由已取回的计数算占比，供批量读取路径复用。
func distributionFrom(counters map[string]int64) map[string]any {
	var total int64
	for _, v := range counters {
		total += v
	}
	if total < MinDistributionSample {
		return nil
	}
	out := map[string]any{"total": total}
	for k := range validOptions {
		out[k] = round2(float64(counters[k]) / float64(total))
	}
	return out
}

func round2(f float64) float64 {
	return float64(int(f*100+0.5)) / 100
}

// isCorrect 读取 block payload 的 correctKey 字段判断。
func (s *Svc) isCorrect(ctx context.Context, blockID int64, option string) bool {
	payload, err := s.repo.BlockPayload(ctx, blockID)
	if err != nil {
		return false
	}
	var p struct {
		CorrectKey string `json:"correctKey"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return false
	}
	return p.CorrectKey != "" && p.CorrectKey == option
}

// SaveProgress 上报阅读进度，max_pct 单调不回退。
func (s *Svc) SaveProgress(ctx context.Context, userID int64, cardNo int32, pct int16, dwellMs int64) error {
	if pct < 0 || pct > 100 || dwellMs < 0 {
		return domain.ErrInvalidParam
	}
	c, err := s.repo.GetCard(ctx, cardNo)
	if err != nil {
		return err
	}
	ok, err := s.canRead(ctx, userID, c)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrCardNotUnlocked
	}
	return s.repo.UpsertProgress(ctx, domain.ReadingProgress{
		UserID: userID, CardID: c.ID, MaxPct: pct, DwellMs: dwellMs,
	})
}

// ToggleCollect 收藏/取消收藏。游客禁止（技术方案 3.5 权限矩阵）。
func (s *Svc) ToggleCollect(ctx context.Context, userID int64, cardNo int32) (bool, error) {
	u, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return false, err
	}
	if u.IsGuest {
		return false, domain.ErrGuestForbidden
	}
	c, err := s.repo.GetCard(ctx, cardNo)
	if err != nil {
		return false, err
	}
	if c.Status != domain.CardPublished && c.Status != domain.CardWithdrawn {
		return false, domain.ErrCardNotFound
	}
	allowed, err := s.canRead(ctx, userID, c)
	if err != nil {
		return false, err
	}
	if !allowed {
		return false, domain.ErrCardNotUnlocked
	}
	return s.repo.ToggleCollection(ctx, userID, c.ID)
}

func itoa16(n int16) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// OpenReading 是明确的用户阅读动作，GET 详情不产生历史副作用。
func (s *Svc) OpenReading(ctx context.Context, userID int64, cardNo int32) (*Detail, error) {
	c, err := s.readableCard(ctx, userID, cardNo)
	if err != nil {
		return nil, err
	}
	d, err := s.buildDetail(ctx, userID, c)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if err := s.repo.RecordRead(ctx, userID, c.ID, today.BizDateAt(now), now); err != nil {
		return nil, err
	}
	return d, nil
}
