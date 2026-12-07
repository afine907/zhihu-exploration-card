package store

import (
	"context"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// SeedCard 是装载演示/测试内容的入参。放在 store 包是为了让 seed 包
// 只依赖端口而不依赖任一具体适配器（SQLite / PostgreSQL）。
type SeedCard struct {
	CardNo         int32
	Status         domain.CardStatus
	Grade          domain.Grade
	Title          string
	Summary        string
	Discipline     string
	ReadingMinutes int16
	Verifier       string
	SourceCount    int16
}

// PruneResult 是一次旧版预置内容清理删除的行数，用于启动日志与测试断言。
// 只统计被删除的内容相关行；users / sessions / zhihu_accounts 一律不动。
type PruneResult struct {
	Cards       int64
	Draws       int64
	Reads       int64
	Collections int64
	Polls       int64
	Comments    int64
	Progress    int64
}

// Seeder 内容装载端口。生产的人工编排后台走的是同一组写入语义，
// 这里抽成接口后 seed.Load 可以对 SQLite 与 PostgreSQL 同时生效，
// 从而让「两种适配器行为一致」成为可被同一份断言验证的事实。
type Seeder interface {
	Repo
	SeedCard(c SeedCard) (int64, error)
	SetCardMeta(cardNo int32, subTopic, rationale string) error
	SeedBlock(cardID int64, seq int16, typ, grade, payload string) (int64, error)
	SeedPollBlock(cardID int64, seq int16) (int64, error)
	SeedSource(cardID int64, seq int16, citation, url string, peerReviewed ...bool) error
	SeedPollVotes(blockID int64, option string, n int64) error
	SetCardStatus(ctx context.Context, cardID int64, status domain.CardStatus) error
	// CardCount 已装载的卡片总数，用于让 Load 具备幂等性：
	// 容器每次启动都会跑 seed，重复插入会撞 card_no 唯一约束并让服务起不来。
	CardCount(ctx context.Context) (int, error)
	// PruneLegacyPreset 删除 [minNo,maxNo] 区间的旧版预置卡及其全部依赖行
	// （抽卡、阅读、收藏、投票、评论、池编排等），保留用户、会话与知乎绑定。
	// 只用于一次性下线旧默认内容；区间外（含 101–115 与编排生成的卡）绝不动。
	PruneLegacyPreset(ctx context.Context, minNo, maxNo int32) (PruneResult, error)
}
