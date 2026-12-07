package postgres

import (
	"context"
	"github.com/google/uuid"
	"time"
)

func timeNow() time.Time { return time.Now().UTC() }

// MergeGuestInto 游客 → 正式账号的一次性轨迹合并，整事务。
// 语义与 SQLite 适配器完全一致：卡级并集、进度取大、冲突保留正式账号。
func (r *Repo) MergeGuestInto(ctx context.Context, guestID, realID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// 0) 先锁住游客行再复制。DealDraw 也是先 FOR UPDATE users 再写抽卡，
	// 不先锁会出现「复制快照看不到未提交的抽卡 → 这笔卡永远丢失」的窗口。
	if _, err := tx.ExecContext(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, guestID); err != nil {
		return err
	}

	// 1) 抽卡记录：冲突保留正式账号已有记录
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_card_draws (user_id, biz_date, card_id, pool_seq, drawn_at, client)
		SELECT $1, biz_date, card_id, pool_seq, drawn_at, client
		  FROM user_card_draws WHERE user_id=$2
		ON CONFLICT (user_id, biz_date, card_id) DO NOTHING`, realID, guestID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_card_reads(user_id,card_id,biz_date,opened_at) SELECT $1,card_id,biz_date,opened_at FROM user_card_reads WHERE user_id=$2 ON CONFLICT(user_id,card_id) DO NOTHING`, realID, guestID); err != nil {
		return err
	}
	// 2) 收藏
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_card_collections (user_id, card_id, collected_at)
		SELECT $1, card_id, collected_at FROM user_card_collections WHERE user_id=$2
		ON CONFLICT (user_id, card_id) DO NOTHING`, realID, guestID); err != nil {
		return err
	}
	// 3) 阅读进度：取大
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO reading_progress (user_id, card_id, max_pct, dwell_ms, completed_at, updated_at)
		SELECT $1, card_id, max_pct, dwell_ms, completed_at, updated_at
		  FROM reading_progress WHERE user_id=$2
		ON CONFLICT (user_id, card_id) DO UPDATE SET
			max_pct = GREATEST(reading_progress.max_pct, EXCLUDED.max_pct),
			dwell_ms = GREATEST(reading_progress.dwell_ms, EXCLUDED.dwell_ms),
			completed_at = COALESCE(reading_progress.completed_at, EXCLUDED.completed_at)`,
		realID, guestID); err != nil {
		return err
	}
	// 4) 投票
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_card_polls (user_id, card_id, block_id, option_key, voted_at)
		SELECT $1, card_id, block_id, option_key, voted_at FROM user_card_polls WHERE user_id=$2
		ON CONFLICT (user_id, block_id) DO NOTHING`, realID, guestID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE card_comments AS incoming SET
		client_key=CASE WHEN EXISTS(SELECT 1 FROM card_comments existing
		 WHERE existing.user_id=$1 AND existing.card_id=incoming.card_id AND existing.client_key=incoming.client_key)
		 THEN $2::text || ':' || incoming.id::text ELSE incoming.client_key END,
		user_id=$1 WHERE incoming.user_id=$3`, realID, uuid.NewString(), guestID); err != nil {
		return err
	}
	// 5) 标记游客已合并
	if _, err := tx.ExecContext(ctx, `UPDATE users SET merged_into=$1 WHERE id=$2`, realID, guestID); err != nil {
		return err
	}
	return tx.Commit()
}
