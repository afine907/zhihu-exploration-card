package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// ---------- 收藏 ----------

// ToggleCollection 用单条语句完成「存在则删、不存在则插」，
// 避免 SELECT + 分支在并发下出现双插/双删。
func (r *Repo) ToggleCollection(ctx context.Context, userID, cardID int64) (bool, error) {
	// 先尝试删除；删到了说明原本已收藏。
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM user_card_collections WHERE user_id=$1 AND card_id=$2`, userID, cardID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return false, nil
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO user_card_collections (user_id, card_id, collected_at)
		VALUES ($1, $2, now())
		ON CONFLICT (user_id, card_id) DO NOTHING`, userID, cardID)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repo) IsCollected(ctx context.Context, userID, cardID int64) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM user_card_collections WHERE user_id=$1 AND card_id=$2)`,
		userID, cardID).Scan(&exists)
	return exists, err
}

func (r *Repo) Collections(ctx context.Context, userID int64) ([]domain.Collection, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT user_id, card_id, collected_at
		  FROM user_card_collections WHERE user_id=$1 ORDER BY collected_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Collection
	for rows.Next() {
		var c domain.Collection
		if err := rows.Scan(&c.UserID, &c.CardID, &c.CollectedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---------- 阅读进度 ----------

// UpsertProgress max_pct / dwell_ms 单调不回退。
// PG 没有 SQLite 的 MAX(a,b) 双参形式，改用 GREATEST。
func (r *Repo) UpsertProgress(ctx context.Context, p domain.ReadingProgress) error {
	var completed any
	if p.MaxPct >= domain.ProgressCompletedPct {
		completed = timeNow()
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO reading_progress (user_id, card_id, max_pct, dwell_ms, completed_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (user_id, card_id) DO UPDATE SET
			max_pct      = GREATEST(reading_progress.max_pct, EXCLUDED.max_pct),
			dwell_ms     = GREATEST(reading_progress.dwell_ms, EXCLUDED.dwell_ms),
			completed_at = COALESCE(reading_progress.completed_at, EXCLUDED.completed_at),
			updated_at   = EXCLUDED.updated_at`,
		p.UserID, p.CardID, p.MaxPct, p.DwellMs, completed)
	return err
}

func (r *Repo) ProgressByUser(ctx context.Context, userID int64) (map[int64]domain.ReadingProgress, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT user_id, card_id, max_pct, dwell_ms, completed_at
		  FROM reading_progress WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]domain.ReadingProgress{}
	for rows.Next() {
		var p domain.ReadingProgress
		var completed sql.NullTime
		if err := rows.Scan(&p.UserID, &p.CardID, &p.MaxPct, &p.DwellMs, &completed); err != nil {
			return nil, err
		}
		if completed.Valid {
			t := completed.Time
			p.CompletedAt = &t
		}
		m[p.CardID] = p
	}
	return m, rows.Err()
}

var _ = errors.Is
