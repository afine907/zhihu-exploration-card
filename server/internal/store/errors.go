package store

import "errors"

// ErrDuplicateDraw 抽卡唯一键 (user_id, card_id) 冲突。
// 并发语义：这不是错误，而是「这张卡已被（自己或并发请求）抽走」，调用方应换下一张重试。
// 见技术方案 3.4 与 5.3——v0.2 该冲突的处理方向与 v0.1 完全相反。
var ErrDuplicateDraw = errors.New("duplicate draw")

// ErrDuplicatePoolSeq 候选池 (biz_date, seq) 冲突。
var ErrDuplicatePoolSeq = errors.New("duplicate pool seq")

// ErrDuplicateVote 同一 block 重复投票。
var ErrDuplicateVote = errors.New("duplicate vote")
