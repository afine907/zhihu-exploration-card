// Package store 定义存储端口（端口/适配器）。领域服务只依赖该接口，
// 生产用 PostgreSQL 实现，测试用 SQLite 内存实现（真实 SQL + 事务 + 唯一约束）。
package store

import (
	"context"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// Repo 聚合仓储。TDD 阶段先定义接口，实现由适配器补。
type Repo interface {
	// ---- 用户 ----
	CreateGuest(ctx context.Context, deviceID string) (*domain.User, error)
	GetUser(ctx context.Context, id int64) (*domain.User, error)
	GetUserByZhihuOpenID(ctx context.Context, openID string) (*domain.User, error)
	CreateZhihuUser(ctx context.Context, openID, nickname, avatar string) (*domain.User, error)
	MarkMerged(ctx context.Context, guestID, realID int64) error
	// MergeGuestInto 游客→正式账号的一次性轨迹合并，必须整事务（需-12）。
	MergeGuestInto(ctx context.Context, guestID, realID int64) error

	// ---- 知乎账号 ----
	// UpdateUserProfile 登录时刷新昵称与头像（用户在知乎侧改名/换头像后要同步）。
	UpdateUserProfile(ctx context.Context, userID int64, nickname, avatar string) error
	// UpsertZhihuAccount 覆盖写入知乎身份与 OAuth 令牌（同一用户只保留最新令牌）。
	UpsertZhihuAccount(ctx context.Context, acc domain.ZhihuAccount) error
	// GetZhihuAccount 未绑定时返回 domain.ErrZhihuNotLinked。
	GetZhihuAccount(ctx context.Context, userID int64) (*domain.ZhihuAccount, error)

	// ---- 候选池 ----
	// PutPoolEntry 人工编排入池：写 daily_pool + 把卡置为 scheduled。
	PutPoolEntry(ctx context.Context, bizDate string, seq int16, cardID int64, lockedBy int64) error
	// PublishPool 日切任务：把当日池内 scheduled 卡置为 published。
	// 缺少这一步时 DailyPool（JOIN status=published）会返回空池 —— 这是 TDD 捕获的 BUG-1。
	PublishPool(ctx context.Context, bizDate string) (int, error)
	DailyPool(ctx context.Context, bizDate string) ([]domain.PoolEntry, error)

	// ---- 卡 ----
	GetCard(ctx context.Context, cardNo int32) (*domain.Card, error)
	GetCardByID(ctx context.Context, id int64) (*domain.Card, error)
	CardBlocks(ctx context.Context, cardID int64) ([]domain.Block, error)
	// IsCardPooled 该卡是否被编排进任何一天的候选池。
	// 用于越权判定：在池中但用户未抽到 → 40302，防 cardNo 枚举。
	IsCardPooled(ctx context.Context, cardID int64) (bool, error)
	BlockPayload(ctx context.Context, blockID int64) ([]byte, error)
	CardSources(ctx context.Context, cardID int64) ([]domain.Source, error)
	PublishedCards(ctx context.Context, grades []domain.Grade, afterCardNo int32, limit int) ([]domain.Card, error)
	GradeFacets(ctx context.Context) (map[domain.Grade]int, error)

	// 阅读历史只在明确打开正文时写入；重复阅读不创建重复历史。
	RecordRead(ctx context.Context, userID, cardID int64, bizDate string, at time.Time) error
	ReadCardIDs(ctx context.Context, userID int64) (map[int64]bool, error)
	UserReadsPaged(ctx context.Context, userID, beforeID int64, limit int) ([]domain.Draw, error)
	// DealDraw 在同一事务内串行检查每日额度、已读排除及请求幂等。
	DealDraw(ctx context.Context, userID int64, bizDate string, cardID int64, seq int16, at time.Time, key string) (*domain.Draw, bool, error)
	// ---- 抽卡 ----
	// InsertDraw 返回 domain.ErrCardNotUnlocked 之外的唯一冲突时返回 store.ErrDuplicateDraw
	InsertDraw(ctx context.Context, userID int64, bizDate string, cardID int64, seq int16, at time.Time, client string) (*domain.Draw, error)
	UserDrawsByDate(ctx context.Context, userID int64, bizDate string) ([]domain.Draw, error)
	UserDrawsPaged(ctx context.Context, userID int64, beforeID int64, limit int) ([]domain.Draw, error)
	DrawedCardIDs(ctx context.Context, userID int64) (map[int64]bool, error)

	// ---- 投票 ----
	InsertPoll(ctx context.Context, p domain.Poll) error
	GetPoll(ctx context.Context, userID, blockID int64) (*domain.Poll, error)
	IncrPollCounter(ctx context.Context, blockID int64, option string) error
	PollCounters(ctx context.Context, blockID int64) (map[string]int64, error)

	// ---- 收藏 ----
	ToggleCollection(ctx context.Context, userID, cardID int64) (collected bool, err error)
	IsCollected(ctx context.Context, userID, cardID int64) (bool, error)
	Collections(ctx context.Context, userID int64) ([]domain.Collection, error)

	// 评论按 ID 倒序分页；clientKey 保证超时重试不会重复发布。
	Comments(ctx context.Context, cardID, beforeID int64, limit int) ([]domain.Comment, int, error)
	InsertComment(ctx context.Context, userID, cardID int64, clientKey, body string) (*domain.Comment, error)

	// ---- 阅读进度 ----
	UpsertProgress(ctx context.Context, p domain.ReadingProgress) error
	ProgressByUser(ctx context.Context, userID int64) (map[int64]domain.ReadingProgress, error)

	// ---- 批量读（今日页 / 轨迹页 / 卡详情） ----
	// 下面这些端口存在的唯一理由是消除 N+1：语义与对应的单条查询一致，
	// 只是把「每张卡一次」压成「一次一批」。空入参必须短路成空结果，不发 SQL。
	//
	// GetCardsByIDs 缺失的 id 不出现在返回 map 里（不视为错误）。
	GetCardsByIDs(ctx context.Context, ids []int64) (map[int64]*domain.Card, error)
	// BlocksByCardIDs 按 card_id 分组，组内按 seq 升序。
	BlocksByCardIDs(ctx context.Context, ids []int64) (map[int64][]domain.Block, error)
	// IsDrawn 单卡抽卡判定，替代「拉全部已抽卡再查 map」。
	IsDrawn(ctx context.Context, userID, cardID int64) (bool, error)
	// UserCardState 一次取用户的收藏与阅读进度（两张表合并）。
	UserCardState(ctx context.Context, userID int64) (map[int64]UserCardState, error)
	// PollCountersByBlockIDs 一次取多个投票块的计数。
	PollCountersByBlockIDs(ctx context.Context, blockIDs []int64) (map[int64]map[string]int64, error)
	// TrajectoryStats 轨迹统计聚合，避免把全部抽卡记录读进内存。
	TrajectoryStats(ctx context.Context, userID int64) (TrajectoryStats, error)
}
