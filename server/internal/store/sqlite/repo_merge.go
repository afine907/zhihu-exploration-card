package sqlite

import (
	"context"
	"github.com/google/uuid"
)

// MergeGuestInto 游客 → 正式账号的一次性轨迹合并（技术方案 3.3.4 / 需-12）。
// 必须整事务：失败不得部分生效。
//
// 连抽模型下的合并语义变化：不再是「同日二选一」，而是按 (user_id, card_id) 取并集；
// 两边抽过同一张卡时保留较早的 drawn_at。
func (r *Repo) MergeGuestInto(ctx context.Context, guestID, realID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// 1) 抽卡记录：卡级并集，冲突保留正式账号已有记录
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_card_draws (user_id,biz_date,card_id,pool_seq,drawn_at,client)
		SELECT ?, biz_date, card_id, pool_seq, drawn_at, client
		  FROM user_card_draws WHERE user_id=?
		ON CONFLICT(user_id,biz_date,card_id) DO NOTHING`, realID, guestID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_card_reads(user_id,card_id,biz_date,opened_at) SELECT ?,card_id,biz_date,opened_at FROM user_card_reads WHERE user_id=? ON CONFLICT(user_id,card_id) DO NOTHING`, realID, guestID); err != nil {
		return err
	}
	// 2) 收藏：并集
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_card_collections (user_id,card_id,collected_at)
		SELECT ?, card_id, collected_at FROM user_card_collections WHERE user_id=?
		ON CONFLICT(user_id,card_id) DO NOTHING`, realID, guestID); err != nil {
		return err
	}
	// 3) 阅读进度：取 max_pct 较大者
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO reading_progress (user_id,card_id,max_pct,dwell_ms,completed_at,updated_at)
		SELECT ?, card_id, max_pct, dwell_ms, completed_at, updated_at
		  FROM reading_progress WHERE user_id=?
		ON CONFLICT(user_id,card_id) DO UPDATE SET
			max_pct = MAX(reading_progress.max_pct, excluded.max_pct),
			dwell_ms = MAX(reading_progress.dwell_ms, excluded.dwell_ms),
			completed_at = COALESCE(reading_progress.completed_at, excluded.completed_at)`,
		realID, guestID); err != nil {
		return err
	}
	// 4) 投票：每题一次，冲突保留正式账号
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_card_polls (user_id,card_id,block_id,option_key,voted_at)
		SELECT ?, card_id, block_id, option_key, voted_at FROM user_card_polls WHERE user_id=?
		ON CONFLICT(user_id,block_id) DO NOTHING`, realID, guestID); err != nil {
		return err
	}
	// 评论保留原 ID；极少数幂等键重合时换命名空间，不丢任一评论。
	if _, err := tx.ExecContext(ctx, `UPDATE card_comments AS incoming SET
		client_key=CASE WHEN EXISTS(SELECT 1 FROM card_comments existing
		 WHERE existing.user_id=? AND existing.card_id=incoming.card_id AND existing.client_key=incoming.client_key)
		 THEN ? || ':' || incoming.id ELSE incoming.client_key END,
		user_id=? WHERE incoming.user_id=?`, realID, uuid.NewString(), realID, guestID); err != nil {
		return err
	}
	// 5) 标记游客已合并，禁止再用
	if _, err := tx.ExecContext(ctx, `UPDATE users SET merged_into=? WHERE id=?`, realID, guestID); err != nil {
		return err
	}
	return tx.Commit()
}
