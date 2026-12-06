package curator

import (
	"context"

	"github.com/afine907/zhihu-exploration-card/server/internal/llm"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	"github.com/afine907/zhihu-exploration-card/server/internal/zhihucli"
)

// Source 知乎内容源。生产用 zhihucli.Client，测试/fixture 用 fakeSource。
type Source interface {
	Hot(ctx context.Context, limit int) ([]zhihucli.Item, error)
	SearchZhihu(ctx context.Context, query string, count int) ([]zhihucli.Item, error)
	SearchGlobal(ctx context.Context, query string, count int) ([]zhihucli.Item, error)
	QuestionAnswers(ctx context.Context, questionURL string, limit int) ([]zhihucli.Item, error)
	Quota(ctx context.Context) ([]zhihucli.Quota, error)
}

// GenerateRequest 一次写作请求。证据已由采集阶段固定，Writer 只选不搜。
type GenerateRequest struct {
	Topic    string
	Issue    string
	Feedback []string
	Evidence []store.Evidence
}

// Generator 卡片生成器。生产用 llm.Client，fixture 用确定性实现。
type Generator interface {
	Generate(ctx context.Context, req GenerateRequest) (cardDraft, error)
}

// conclusionDraft 一条分级结论。
type conclusionDraft struct {
	Grade string `json:"grade"`
	Text  string `json:"text"`
}

// pollDraft 读前/读后的三选一。
type pollDraft struct {
	Question     string   `json:"question"`
	Options      []string `json:"options"`
	CorrectIndex int      `json:"correctIndex"`
	ResultBody   string   `json:"resultBody"`
}

// stageDraft 三幕之一：标题 + 45–100 字正文。
type stageDraft struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// reflectionDraft v2 的两道三选一；pre 用 resultBody，post 用 explanation。
type reflectionDraft struct {
	Question     string   `json:"question"`
	Options      []string `json:"options"`
	CorrectIndex int      `json:"correctIndex"`
	ResultBody   string   `json:"resultBody,omitempty"`
	Explanation  string   `json:"explanation,omitempty"`
}

// cardDraft 是 Agent 输出的语义字段；block 与引用由服务端生成。
type cardDraft struct {
	Title          string `json:"title"`
	ShortTitle     string `json:"shortTitle"`
	Discipline     string `json:"discipline"`
	SubTopic       string `json:"subTopic"`
	Grade          string `json:"grade"`
	GradeRationale string `json:"gradeRationale"`
	Summary        string `json:"summary"`
	ReadingMinutes int    `json:"readingMinutes"`
	Lead           string `json:"lead"`
	Mechanism      struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	} `json:"mechanism"`
	Conclusions []conclusionDraft `json:"conclusions"`
	Poll        pollDraft         `json:"poll"`
	SourceIDs   []int64           `json:"sourceIds"`
	SourceURLs  []string          `json:"sourceUrls,omitempty"`

	// v2：文字版三幕小刊
	Eyebrow   string          `json:"eyebrow,omitempty"`
	Issue     string          `json:"issue,omitempty"`
	Hook      string          `json:"hook,omitempty"`
	Stages    []stageDraft    `json:"stages,omitempty"`
	Takeaway  string          `json:"takeaway,omitempty"`
	PrePoll   reflectionDraft `json:"prePoll,omitempty"`
	PostPoll  reflectionDraft `json:"postPoll,omitempty"`
	ImageNote string          `json:"imageNote,omitempty"`
}

// topic 一个候选议题及其证据。
type topic struct {
	Query    string
	Evidence []store.Evidence
}

// Result 一次运行的对外摘要（stdout JSON）。
type Result struct {
	BizDate      string  `json:"bizDate"`
	Status       string  `json:"status"`
	Stage        string  `json:"stage"`
	Target       int     `json:"target"`
	Topics       int     `json:"topics"`
	Produced     int     `json:"produced"`
	Passed       int     `json:"passed"`
	Pooled       int     `json:"pooled"`
	Recycled     int     `json:"recycled"`
	QuotaCalls   int     `json:"quotaCalls"`
	DurationMs   int64   `json:"durationMs"`
	FirstCardNo  int32   `json:"firstCardNo,omitempty"`
	ReviewSample []int64 `json:"reviewSample,omitempty"`
}

// llmGenerator 用 LLM 产出 cardDraft。
type llmGenerator struct {
	client *llm.Client
}

func (g *llmGenerator) Generate(ctx context.Context, req GenerateRequest) (cardDraft, error) {
	var draft cardDraft
	_, err := g.client.CompleteJSON(ctx, writerSystemPrompt, writerUserPrompt(req), &draft)
	return draft, err
}
