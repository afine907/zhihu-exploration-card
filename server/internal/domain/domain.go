// Package domain 定义业务实体、枚举与错误。
// 不依赖 Gin / GORM / HTTP，保证测试可以在无 IO 的情况下验证业务规则。
package domain

import (
	"errors"
	"time"
)

// Grade 认知分级六级，与设计系统 exploration_card_design_system.md 一一对应。
type Grade string

const (
	GradeVerified    Grade = "verified"    // 实证
	GradeConsensus   Grade = "consensus"   // 共识
	GradeContested   Grade = "contested"   // 争议
	GradeSpeculative Grade = "speculative" // 推测
	GradeLegend      Grade = "legend"      // 传说
	GradeFiction     Grade = "fiction"     // 虚构
)

// gradeLabels 中文展示文案。后端下发 label 便于双端对齐，但前端以枚举为准。
var gradeLabels = map[Grade]string{
	GradeVerified: "实证", GradeConsensus: "共识", GradeContested: "争议",
	GradeSpeculative: "推测", GradeLegend: "传说", GradeFiction: "虚构",
}

func (g Grade) Valid() bool   { _, ok := gradeLabels[g]; return ok }
func (g Grade) Label() string { return gradeLabels[g] }

// CardStatus 卡片生命周期，见技术方案 3.3.2。
type CardStatus string

const (
	CardDraft         CardStatus = "draft"
	CardPendingReview CardStatus = "pending_review"
	CardApproved      CardStatus = "approved"
	CardScheduled     CardStatus = "scheduled"
	CardPublished     CardStatus = "published"
	CardWithdrawn     CardStatus = "withdrawn"
	CardArchived      CardStatus = "archived"
)

// DrawState 当日抽卡状态，见技术方案 3.3.1（v0.2 连抽模型）。
type DrawState string

const (
	StateNotReady  DrawState = "not_ready" // 当日整池未编排
	StateFresh     DrawState = "fresh"     // drawnCount = 0
	StatePartial   DrawState = "partial"   // 0 < drawnCount < poolSize
	StateExhausted DrawState = "exhausted" // drawnCount = poolSize
)

// Card 一张探索卡。
type Card struct {
	ID             int64
	CardNo         int32
	Status         CardStatus
	Grade          Grade
	Discipline     string
	SubTopic       string
	Title          string
	Summary        string
	LeadText       string
	ReadingMinutes int16
	Verifier       string
	VerifiedAt     time.Time
	GradeRationale string
	SourceCount    int16
	PublishedAt    *time.Time
}

// CardNoLabel 展示用编号，补零到 3 位。
func (c Card) CardNoLabel() string {
	n := c.CardNo
	if n < 10 {
		return "NO. 00" + itoa(n)
	}
	if n < 100 {
		return "NO. 0" + itoa(n)
	}
	return "NO. " + itoa(n)
}

func itoa(n int32) string {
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

// Block 正文结构化区块，前端按 Type 分发渲染。
type Block struct {
	ID      int64
	CardID  int64
	Seq     int16
	Type    string // lead / paragraph / mechanism_card / conclusion / inline_poll / quote / source_ref
	Grade   Grade  // 仅 conclusion 使用
	Payload []byte // JSON
}

// Source 溯源文献。
type Source struct {
	ID           int64
	CardID       int64
	Seq          int16
	Citation     string
	URL          string
	PeerReviewed bool
}

// User 账号（含游客）。
type User struct {
	ID          int64
	IsGuest     bool
	DeviceID    string
	ZhihuOpenID string
	Nickname    string
	AvatarURL   string
	MergedInto  *int64
}

// Draw 一条抽卡记录。唯一键 (UserID, CardID)，见技术方案 3.2。
type Draw struct {
	ID      int64
	UserID  int64
	BizDate string // YYYY-MM-DD
	CardID  int64
	PoolSeq int16
	DrawnAt time.Time
	Client  string
}

// PoolEntry 当日候选池的一项。
type PoolEntry struct {
	BizDate  string
	Seq      int16
	CardID   int64
	Priority int16
}

// Poll 投票记录，每人每题一次。
type Poll struct {
	UserID    int64
	BlockID   int64
	OptionKey string
	VotedAt   time.Time
}

// Collection 收藏。
type Collection struct {
	UserID      int64
	CardID      int64
	CollectedAt time.Time
}

// Comment 为卡片下的纯文本讨论，用户身份字段仅用于服务端判定。
type Comment struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"-"`
	Author    string    `json:"author"`
	AvatarURL string    `json:"avatarUrl,omitempty"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	IsMine    bool      `json:"isMine"`
}

// ReadingProgress 阅读进度，max_pct 单调不回退 [需-14]。
type ReadingProgress struct {
	UserID      int64
	CardID      int64
	MaxPct      int16
	DwellMs     int64
	CompletedAt *time.Time
}

// ProgressCompletedPct 「已阅读」阈值 [需-14]。
const ProgressCompletedPct int16 = 80

// DailyDrawLimit 每个上海自然日最多发十张卡，刷新或并发请求不增加额度。
const DailyDrawLimit = 10

// GuestDrawLimit 游客每个自然日的免费体验额度。抽满后引导登录知乎账号，
// 登录时游客轨迹会被合并进正式账号，当日额度随即恢复为 DailyDrawLimit。
// 该上限由 store 在发牌事务内强制，并发请求无法突破。
const GuestDrawLimit = 3

// 领域错误哨兵。HTTP 层单点映射为业务错误码（技术方案 4.4）。
var (
	ErrDailyDrawLimit  = errors.New("daily draw limit")
	ErrGuestDrawLimit  = errors.New("guest draw limit")        // 40304
	ErrTodayNotReady   = errors.New("today not ready")         // 40903
	ErrPoolExhausted   = errors.New("pool exhausted")          // 40904
	ErrCardNotFound    = errors.New("card not found")          // 40401
	ErrCardNotUnlocked = errors.New("card not unlocked")       // 40302
	ErrGuestForbidden  = errors.New("guest forbidden")         // 40301
	ErrAlreadyVoted    = errors.New("already voted")           // 40902
	ErrIdemConflict    = errors.New("idempotency conflict")    // 42201
	ErrIdemInProgress  = errors.New("idempotency in progress") // 40901
	ErrInvalidOption   = errors.New("invalid option")          // 40001
	ErrInvalidParam    = errors.New("invalid param")           // 40001
	ErrUnauthenticated = errors.New("unauthenticated")         // 40101
	ErrMergedAccount   = errors.New("account already merged")  // 40001
	// ErrZhihuNotLinked 当前会话用户没有绑定知乎账号（游客，或登录态已过期）。
	ErrZhihuNotLinked = errors.New("zhihu account not linked")
)
