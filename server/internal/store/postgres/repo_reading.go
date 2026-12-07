package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

func (r *Repo) ReadCardIDs(ctx context.Context, userID int64) (map[int64]bool, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT card_id FROM user_card_reads WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
func (r *Repo) UserReadsPaged(ctx context.Context, userID, beforeID int64, limit int) ([]domain.Draw, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,user_id,biz_date::text,card_id,0,opened_at,'reading' FROM user_card_reads WHERE user_id=$1 AND ($2::bigint=0 OR id<$2) ORDER BY id DESC LIMIT $3`, userID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDraws(rows)
}
func lockReader(ctx context.Context, tx *sql.Tx, userID int64) error {
	var merged sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT merged_into FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(&merged); err != nil {
		return err
	}
	if merged.Valid {
		return domain.ErrMergedAccount
	}
	return nil
}
func (r *Repo) RecordRead(ctx context.Context, userID, cardID int64, bizDate string, at time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockReader(ctx, tx, userID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO user_card_reads(user_id,card_id,biz_date,opened_at) VALUES($1,$2,$3,$4) ON CONFLICT(user_id,card_id) DO NOTHING`, userID, cardID, bizDate, at.UTC()); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repo) DealDraw(ctx context.Context, userID int64, bizDate string, cardID int64, seq int16, at time.Time, key string) (*domain.Draw, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	if err := lockReader(ctx, tx, userID); err != nil {
		return nil, false, err
	}
	if key != "" {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT draw_id FROM draw_requests WHERE user_id=$1 AND request_key=$2`, userID, key).Scan(&id)
		if err == nil {
			d := domain.Draw{}
			err = tx.QueryRowContext(ctx, `SELECT id,user_id,biz_date::text,card_id,pool_seq,drawn_at,COALESCE(client,'') FROM user_card_draws WHERE id=$1`, id).Scan(&d.ID, &d.UserID, &d.BizDate, &d.CardID, &d.PoolSeq, &d.DrawnAt, &d.Client)
			if err != nil {
				return nil, false, err
			}
			return &d, true, tx.Commit()
		}
		if err != sql.ErrNoRows {
			return nil, false, err
		}
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_card_draws WHERE user_id=$1 AND biz_date=$2`, userID, bizDate).Scan(&count); err != nil {
		return nil, false, err
	}
	// 游客免费额度：与每日额度同在事务内校验，并发请求无法突破。
	var guest bool
	if err := tx.QueryRowContext(ctx, `SELECT is_guest FROM users WHERE id=$1`, userID).Scan(&guest); err != nil {
		return nil, false, err
	}
	if guest && count >= domain.GuestDrawLimit {
		return nil, false, domain.ErrGuestDrawLimit
	}
	if count >= domain.DailyDrawLimit {
		return nil, false, domain.ErrDailyDrawLimit
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_card_reads WHERE user_id=$1 AND card_id=$2`, userID, cardID).Scan(&count); err != nil {
		return nil, false, err
	}
	if count > 0 {
		return nil, false, store.ErrDuplicateDraw
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO user_card_draws(user_id,biz_date,card_id,pool_seq,drawn_at,client) VALUES($1,$2,$3,$4,$5,'h5') RETURNING id`, userID, bizDate, cardID, seq, at.UTC()).Scan(&id)
	if err != nil {
		if isUniqueErr(err) {
			return nil, false, store.ErrDuplicateDraw
		}
		return nil, false, err
	}
	if key != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO draw_requests(user_id,request_key,draw_id) VALUES($1,$2,$3)`, userID, key, id); err != nil {
			return nil, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return &domain.Draw{ID: id, UserID: userID, BizDate: bizDate, CardID: cardID, PoolSeq: seq, DrawnAt: at, Client: "h5"}, false, nil
}
