// Package counting 是 store.Repo 的计数装饰器，只在测试与基准里使用。
//
// 用途：把「一次请求打了多少次库」变成可断言、可比较的数字。
// 业务代码里的 N+1 很难靠端到端延迟发现（本地 PG 单次查询只要几十微秒），
// 但 Repo 调用次数是确定性的：改前 45 次、改后 6 次，一眼就能看出来。
//
// 它也可以注入每次调用的固定延迟，用来模拟跨网 PG 的 RTT，
// 让「同样的查询次数」在不同版本间具备可比的延迟口径。
package counting

import (
	"context"
	"sync"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// Store 包装真实 Repo，记录调用次数。
type Store struct {
	inner store.Repo

	mu       sync.Mutex
	total    int
	byMethod map[string]int
	delay    time.Duration
}

// New 包装一个 Repo。
func New(inner store.Repo) *Store {
	return &Store{inner: inner, byMethod: map[string]int{}}
}

// SetDelay 设置每次 Repo 调用前的固定延迟（模拟查询 RTT）。
func (s *Store) SetDelay(d time.Duration) {
	s.mu.Lock()
	s.delay = d
	s.mu.Unlock()
}

// Reset 清零统计（保留 delay 设置）。
func (s *Store) Reset() {
	s.mu.Lock()
	s.total = 0
	s.byMethod = map[string]int{}
	s.mu.Unlock()
}

// Calls 返回累计调用次数。
func (s *Store) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.total
}

// ByMethod 返回按方法拆分的调用次数快照。
func (s *Store) ByMethod() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int, len(s.byMethod))
	for k, v := range s.byMethod {
		out[k] = v
	}
	return out
}

func (s *Store) record(method string) {
	s.mu.Lock()
	s.total++
	s.byMethod[method]++
	d := s.delay
	s.mu.Unlock()
	if d > 0 {
		time.Sleep(d)
	}
}

// ---- 用户 ----

func (s *Store) CreateGuest(ctx context.Context, deviceID string) (*domain.User, error) {
	s.record("CreateGuest")
	return s.inner.CreateGuest(ctx, deviceID)
}

func (s *Store) GetUser(ctx context.Context, id int64) (*domain.User, error) {
	s.record("GetUser")
	return s.inner.GetUser(ctx, id)
}

func (s *Store) GetUserByZhihuOpenID(ctx context.Context, openID string) (*domain.User, error) {
	s.record("GetUserByZhihuOpenID")
	return s.inner.GetUserByZhihuOpenID(ctx, openID)
}

func (s *Store) CreateZhihuUser(ctx context.Context, openID, nickname, avatar string) (*domain.User, error) {
	s.record("CreateZhihuUser")
	return s.inner.CreateZhihuUser(ctx, openID, nickname, avatar)
}

func (s *Store) MarkMerged(ctx context.Context, guestID, realID int64) error {
	s.record("MarkMerged")
	return s.inner.MarkMerged(ctx, guestID, realID)
}

func (s *Store) MergeGuestInto(ctx context.Context, guestID, realID int64) error {
	s.record("MergeGuestInto")
	return s.inner.MergeGuestInto(ctx, guestID, realID)
}

func (s *Store) UpdateUserProfile(ctx context.Context, userID int64, nickname, avatar string) error {
	s.record("UpdateUserProfile")
	return s.inner.UpdateUserProfile(ctx, userID, nickname, avatar)
}

func (s *Store) UpsertZhihuAccount(ctx context.Context, acc domain.ZhihuAccount) error {
	s.record("UpsertZhihuAccount")
	return s.inner.UpsertZhihuAccount(ctx, acc)
}

func (s *Store) GetZhihuAccount(ctx context.Context, userID int64) (*domain.ZhihuAccount, error) {
	s.record("GetZhihuAccount")
	return s.inner.GetZhihuAccount(ctx, userID)
}

// ---- 候选池 ----

func (s *Store) PutPoolEntry(ctx context.Context, bizDate string, seq int16, cardID int64, lockedBy int64) error {
	s.record("PutPoolEntry")
	return s.inner.PutPoolEntry(ctx, bizDate, seq, cardID, lockedBy)
}

func (s *Store) PublishPool(ctx context.Context, bizDate string) (int, error) {
	s.record("PublishPool")
	return s.inner.PublishPool(ctx, bizDate)
}

func (s *Store) DailyPool(ctx context.Context, bizDate string) ([]domain.PoolEntry, error) {
	s.record("DailyPool")
	return s.inner.DailyPool(ctx, bizDate)
}

// ---- 卡 ----

func (s *Store) GetCard(ctx context.Context, cardNo int32) (*domain.Card, error) {
	s.record("GetCard")
	return s.inner.GetCard(ctx, cardNo)
}

func (s *Store) GetCardByID(ctx context.Context, id int64) (*domain.Card, error) {
	s.record("GetCardByID")
	return s.inner.GetCardByID(ctx, id)
}

func (s *Store) CardBlocks(ctx context.Context, cardID int64) ([]domain.Block, error) {
	s.record("CardBlocks")
	return s.inner.CardBlocks(ctx, cardID)
}

func (s *Store) IsCardPooled(ctx context.Context, cardID int64) (bool, error) {
	s.record("IsCardPooled")
	return s.inner.IsCardPooled(ctx, cardID)
}

func (s *Store) BlockPayload(ctx context.Context, blockID int64) ([]byte, error) {
	s.record("BlockPayload")
	return s.inner.BlockPayload(ctx, blockID)
}

func (s *Store) CardSources(ctx context.Context, cardID int64) ([]domain.Source, error) {
	s.record("CardSources")
	return s.inner.CardSources(ctx, cardID)
}

func (s *Store) PublishedCards(ctx context.Context, grades []domain.Grade, afterCardNo int32, limit int) ([]domain.Card, error) {
	s.record("PublishedCards")
	return s.inner.PublishedCards(ctx, grades, afterCardNo, limit)
}

func (s *Store) GradeFacets(ctx context.Context) (map[domain.Grade]int, error) {
	s.record("GradeFacets")
	return s.inner.GradeFacets(ctx)
}

// ---- 抽卡 ----

func (s *Store) RecordRead(ctx context.Context, userID, cardID int64, bizDate string, at time.Time) error {
	s.record("RecordRead")
	return s.inner.RecordRead(ctx, userID, cardID, bizDate, at)
}

func (s *Store) ReadCardIDs(ctx context.Context, userID int64) (map[int64]bool, error) {
	s.record("ReadCardIDs")
	return s.inner.ReadCardIDs(ctx, userID)
}

func (s *Store) UserReadsPaged(ctx context.Context, userID int64, beforeID int64, limit int) ([]domain.Draw, error) {
	s.record("UserReadsPaged")
	return s.inner.UserReadsPaged(ctx, userID, beforeID, limit)
}

func (s *Store) DealDraw(ctx context.Context, userID int64, bizDate string, cardID int64, seq int16, at time.Time, key string) (*domain.Draw, bool, error) {
	s.record("DealDraw")
	return s.inner.DealDraw(ctx, userID, bizDate, cardID, seq, at, key)
}

func (s *Store) InsertDraw(ctx context.Context, userID int64, bizDate string, cardID int64, seq int16, at time.Time, client string) (*domain.Draw, error) {
	s.record("InsertDraw")
	return s.inner.InsertDraw(ctx, userID, bizDate, cardID, seq, at, client)
}

func (s *Store) UserDrawsByDate(ctx context.Context, userID int64, bizDate string) ([]domain.Draw, error) {
	s.record("UserDrawsByDate")
	return s.inner.UserDrawsByDate(ctx, userID, bizDate)
}

func (s *Store) UserDrawsPaged(ctx context.Context, userID int64, beforeID int64, limit int) ([]domain.Draw, error) {
	s.record("UserDrawsPaged")
	return s.inner.UserDrawsPaged(ctx, userID, beforeID, limit)
}

func (s *Store) DrawedCardIDs(ctx context.Context, userID int64) (map[int64]bool, error) {
	s.record("DrawedCardIDs")
	return s.inner.DrawedCardIDs(ctx, userID)
}

// ---- 投票 ----

func (s *Store) InsertPoll(ctx context.Context, p domain.Poll) error {
	s.record("InsertPoll")
	return s.inner.InsertPoll(ctx, p)
}

func (s *Store) GetPoll(ctx context.Context, userID, blockID int64) (*domain.Poll, error) {
	s.record("GetPoll")
	return s.inner.GetPoll(ctx, userID, blockID)
}

func (s *Store) IncrPollCounter(ctx context.Context, blockID int64, option string) error {
	s.record("IncrPollCounter")
	return s.inner.IncrPollCounter(ctx, blockID, option)
}

func (s *Store) PollCounters(ctx context.Context, blockID int64) (map[string]int64, error) {
	s.record("PollCounters")
	return s.inner.PollCounters(ctx, blockID)
}

// ---- 收藏 ----

func (s *Store) ToggleCollection(ctx context.Context, userID, cardID int64) (bool, error) {
	s.record("ToggleCollection")
	return s.inner.ToggleCollection(ctx, userID, cardID)
}

func (s *Store) IsCollected(ctx context.Context, userID, cardID int64) (bool, error) {
	s.record("IsCollected")
	return s.inner.IsCollected(ctx, userID, cardID)
}

func (s *Store) Collections(ctx context.Context, userID int64) ([]domain.Collection, error) {
	s.record("Collections")
	return s.inner.Collections(ctx, userID)
}

// ---- 评论 ----

func (s *Store) Comments(ctx context.Context, cardID, beforeID int64, limit int) ([]domain.Comment, int, error) {
	s.record("Comments")
	return s.inner.Comments(ctx, cardID, beforeID, limit)
}

func (s *Store) InsertComment(ctx context.Context, userID, cardID int64, clientKey, body string) (*domain.Comment, error) {
	s.record("InsertComment")
	return s.inner.InsertComment(ctx, userID, cardID, clientKey, body)
}

// ---- 阅读进度 ----

func (s *Store) UpsertProgress(ctx context.Context, p domain.ReadingProgress) error {
	s.record("UpsertProgress")
	return s.inner.UpsertProgress(ctx, p)
}

func (s *Store) ProgressByUser(ctx context.Context, userID int64) (map[int64]domain.ReadingProgress, error) {
	s.record("ProgressByUser")
	return s.inner.ProgressByUser(ctx, userID)
}

// ---- 批量读 ----

func (s *Store) GetCardsByIDs(ctx context.Context, ids []int64) (map[int64]*domain.Card, error) {
	s.record("GetCardsByIDs")
	return s.inner.GetCardsByIDs(ctx, ids)
}

func (s *Store) BlocksByCardIDs(ctx context.Context, ids []int64) (map[int64][]domain.Block, error) {
	s.record("BlocksByCardIDs")
	return s.inner.BlocksByCardIDs(ctx, ids)
}

func (s *Store) IsDrawn(ctx context.Context, userID, cardID int64) (bool, error) {
	s.record("IsDrawn")
	return s.inner.IsDrawn(ctx, userID, cardID)
}

func (s *Store) UserCardState(ctx context.Context, userID int64) (map[int64]store.UserCardState, error) {
	s.record("UserCardState")
	return s.inner.UserCardState(ctx, userID)
}

func (s *Store) PollCountersByBlockIDs(ctx context.Context, blockIDs []int64) (map[int64]map[string]int64, error) {
	s.record("PollCountersByBlockIDs")
	return s.inner.PollCountersByBlockIDs(ctx, blockIDs)
}

func (s *Store) TrajectoryStats(ctx context.Context, userID int64) (store.TrajectoryStats, error) {
	s.record("TrajectoryStats")
	return s.inner.TrajectoryStats(ctx, userID)
}
