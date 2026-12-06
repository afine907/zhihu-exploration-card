package store

import (
	"context"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// MinGeneratedCardNo 生成卡号下限：避开 #10 的旧预置卡清理区间（39–61）。
const MinGeneratedCardNo int32 = 116

// CuratorStore 是内容生产流水线（cmd/curator）的写入端口。
//
// 刻意与面向 API 的 Repo 分开：生产服务只依赖这组方法，
// API 进程不会因为内容生产逻辑而扩大依赖面。
type CuratorStore interface {
	Ping(ctx context.Context) error

	// ---- 运行台账 ----
	// StartRun 以 biz_date 为幂等键；已存在时覆盖为新的 running 记录。
	StartRun(ctx context.Context, bizDate string, target int) (int64, error)
	FinishRun(ctx context.Context, id int64, status, stage, errMsg string, c RunCounts) error
	GetRun(ctx context.Context, bizDate string) (*Run, error)

	// TryLock 获取按业务日粒度的单实例锁。ok=false 表示已有进程在跑。
	TryLock(ctx context.Context, key string) (release func(), ok bool, err error)

	// ---- 证据 ----
	InsertEvidence(ctx context.Context, runID int64, ev []Evidence) ([]int64, error)
	EvidenceByIDs(ctx context.Context, ids []int64) ([]Evidence, error)

	// ---- 卡片 ----
	InsertGeneratedCard(ctx context.Context, c GenCard) (int64, error)
	// RunCardIDs 返回该 run 已落库的 approved 卡；重跑时用于接续上次成果。
	RunCardIDs(ctx context.Context, runID int64) ([]int64, error)

	// ---- 候选池 ----
	// ReplaceDailyPool 单事务写池并把新鲜卡置为 scheduled；复用卡保持 published。
	ReplaceDailyPool(ctx context.Context, bizDate string, freshIDs, cardIDs []int64, force bool) (int, error)
	PublishPoolAt(ctx context.Context, bizDate string, at time.Time) (int, error)
	PoolCardIDs(ctx context.Context, bizDate string) ([]int64, error)
	// PresetCandidateIDs 返回 priority=0 的预置卡，按「最久未入池」轮转。
	PresetCandidateIDs(ctx context.Context, limit int) ([]int64, error)
	RecycleCandidateIDs(ctx context.Context, targetDate time.Time, cooldownDays, limit int) ([]int64, error)
}

// RunCounts 一次生产运行的计数摘要。
type RunCounts struct {
	Target    int
	Produced  int
	Passed    int
	Pooled    int
	Recycled  int
	QuotaUsed int
}

// Run 一条生产运行记录。
type Run struct {
	ID        int64
	BizDate   string
	Status    string
	Stage     string
	Target    int
	Produced  int
	Passed    int
	Pooled    int
	Recycled  int
	Error     string
	StartedAt time.Time
	Finished  *time.Time
}

// 运行状态。
const (
	RunRunning  = "running"
	RunOK       = "succeeded"
	RunDegraded = "degraded"
	RunFailed   = "failed"
)

// Evidence 一条从知乎 CLI 采集到的原始证据。
type Evidence struct {
	ID          int64
	Provider    string
	Query       string
	URL         string
	Title       string
	Author      string
	ContentText string
	ContentHash string
	FetchedAt   time.Time
}

// Block 待写入 card_blocks 的结构化区块。
type Block struct {
	Seq     int16
	Type    string
	Grade   string
	Payload []byte
}

// Source 待写入 card_sources 的溯源条目。
type Source struct {
	Seq          int16
	Citation     string
	URL          string
	PeerReviewed bool
}

// GenCard 一张由 Agent 生成的待入库卡片。
type GenCard struct {
	CardNo         int32
	Status         domain.CardStatus
	Grade          domain.Grade
	Discipline     string
	SubTopic       string
	Title          string
	Summary        string
	Lead           string
	ReadingMinutes int16
	Verifier       string
	VerifiedAt     time.Time
	Rationale      string
	SourceCount    int16
	Origin         string
	RunID          int64
	ContentHash    string
	Blocks         []Block
	Sources        []Source
	EvidenceIDs    []int64
}
