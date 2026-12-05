package sqlite

import (
	"context"
	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"time"
)

const commentSelect = `SELECT c.id,c.user_id,u.nickname,COALESCE(u.avatar_url,''),c.body,c.created_at FROM card_comments c JOIN users u ON u.id=c.user_id `

func (r *Repo) Comments(ctx context.Context, cardID, beforeID int64, limit int) ([]domain.Comment, int, error) {
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM card_comments WHERE card_id=?`, cardID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.QueryContext(ctx, commentSelect+`WHERE c.card_id=? AND (?=0 OR c.id<?) ORDER BY c.id DESC LIMIT ?`, cardID, beforeID, beforeID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []domain.Comment{}
	for rows.Next() {
		var item domain.Comment
		var at string
		if err := rows.Scan(&item.ID, &item.UserID, &item.Author, &item.AvatarURL, &item.Body, &at); err != nil {
			return nil, 0, err
		}
		item.CreatedAt = parseTS(at)
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *Repo) InsertComment(ctx context.Context, userID, cardID int64, clientKey, body string) (*domain.Comment, error) {
	_, err := r.db.ExecContext(ctx, `INSERT INTO card_comments(card_id,user_id,client_key,body,created_at) VALUES(?,?,?,?,?) ON CONFLICT(user_id,card_id,client_key) DO NOTHING`, cardID, userID, clientKey, body, time.Now().UTC().Format(tsLayout))
	if err != nil {
		return nil, err
	}
	var item domain.Comment
	var at string
	err = r.db.QueryRowContext(ctx, commentSelect+`WHERE c.card_id=? AND c.user_id=? AND c.client_key=?`, cardID, userID, clientKey).Scan(&item.ID, &item.UserID, &item.Author, &item.AvatarURL, &item.Body, &at)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = parseTS(at)
	return &item, nil
}
