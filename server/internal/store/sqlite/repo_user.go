package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// ---------- 收藏 ----------

func (r *Repo) ToggleCollection(ctx context.Context, userID, cardID int64) (bool, error) {
	var exists int
	err := r.db.QueryRowContext(ctx,
		`SELECT 1 FROM user_card_collections WHERE user_id=? AND card_id=?`, userID, cardID).Scan(&exists)
	switch {
	case err == nil:
		_, e := r.db.ExecContext(ctx, `DELETE FROM user_card_collections WHERE user_id=? AND card_id=?`, userID, cardID)
		return false, e
	case err == sql.ErrNoRows:
		_, e := r.db.ExecContext(ctx,
			`INSERT INTO user_card_collections (user_id,card_id,collected_at) VALUES (?,?,?)`,
			userID, cardID, time.Now().UTC().Format(tsLayout))
		return true, e
	default:
		return false, err
	}
}

func (r *Repo) IsCollected(ctx context.Context, userID, cardID int64) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT 1 FROM user_card_collections WHERE user_id=? AND card_id=?`, userID, cardID).Scan(&n)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (r *Repo) Collections(ctx context.Context, userID int64) ([]domain.Collection, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT user_id,card_id,collected_at FROM user_card_collections WHERE user_id=? ORDER BY collected_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Collection
	for rows.Next() {
		var c domain.Collection
		var at string
		if err := rows.Scan(&c.UserID, &c.CardID, &at); err != nil {
			return nil, err
		}
		c.CollectedAt = parseTS(at)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---------- 阅读进度 ----------

// UpsertProgress max_pct 单调不回退（技术方案 3.4 一致性策略）。
func (r *Repo) UpsertProgress(ctx context.Context, p domain.ReadingProgress) error {
	now := time.Now().UTC().Format(tsLayout)
	var completed any
	if p.MaxPct >= domain.ProgressCompletedPct {
		completed = now
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO reading_progress (user_id,card_id,max_pct,dwell_ms,completed_at,updated_at)
		VALUES (?,?,?,?,?,?)
		ON CONFLICT(user_id,card_id) DO UPDATE SET
			max_pct      = MAX(reading_progress.max_pct, excluded.max_pct),
			dwell_ms     = MAX(reading_progress.dwell_ms, excluded.dwell_ms),
			completed_at = COALESCE(reading_progress.completed_at, excluded.completed_at),
			updated_at   = excluded.updated_at`,
		p.UserID, p.CardID, p.MaxPct, p.DwellMs, completed, now)
	return err
}

func (r *Repo) ProgressByUser(ctx context.Context, userID int64) (map[int64]domain.ReadingProgress, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT user_id,card_id,max_pct,dwell_ms,completed_at FROM reading_progress WHERE user_id=?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]domain.ReadingProgress{}
	for rows.Next() {
		var p domain.ReadingProgress
		var completed sql.NullString
		if err := rows.Scan(&p.UserID, &p.CardID, &p.MaxPct, &p.DwellMs, &completed); err != nil {
			return nil, err
		}
		if completed.Valid {
			t := parseTS(completed.String)
			p.CompletedAt = &t
		}
		m[p.CardID] = p
	}
	return m, rows.Err()
}
