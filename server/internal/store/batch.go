package store

import "github.com/afine907/zhihu-exploration-card/server/internal/domain"

// 本文件定义批量读端口的返回类型。
//
// 背景：今日页与轨迹页原本对每张卡各查一次卡与一次 block（5+2N 次往返），
// 抽到 20 张时单次请求 ≈45 次 SQL。批量端口把这类循环查询压成常数次，
// 语义与单条查询完全一致（同一次请求内的一致性由事务外的只读语义保证）。

// UserCardState 用户在某张卡上的收藏与阅读进度，合并两张表的一次查询结果。
type UserCardState struct {
	Collected bool
	MaxPct    int16
}

// TrajectoryStats 轨迹统计的聚合结果。
// 用 SQL 聚合替代「把全部抽卡记录读进内存再在 Go 里数」，避免 O(抽卡数) 的查询与内存。
type TrajectoryStats struct {
	TotalDrawn  int
	CardsRead   int
	Disciplines int
	// Days 是所有抽过卡的业务日期（去重），连续天数在服务层按它推算。
	Days []string
	// GradeCount 只统计「已读完」的卡，用于偏好等级占比。
	GradeCount map[domain.Grade]int
}

// UniqueIDs 去重并保持首次出现顺序；空入参返回 nil，供批量查询先行短路。
func UniqueIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
