package postgres

import (
	"context"
	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

const commentSelect = `SELECT c.id,c.user_id,u.nickname,COALESCE(u.avatar_url,''),c.body,c.created_at FROM card_comments c JOIN users u ON u.id=c.user_id `

func (r *Repo) Comments(ctx context.Context, cardID, beforeID int64, limit int) ([]domain.Comment, int, error) {
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM card_comments WHERE card_id=$1`, cardID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.QueryContext(ctx, commentSelect+`WHERE c.card_id=$1 AND ($2::bigint=0 OR c.id<$2) ORDER BY c.id DESC LIMIT $3`, cardID, beforeID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []domain.Comment{}
	for rows.Next() {
		var item domain.Comment
		if err := rows.Scan(&item.ID, &item.UserID, &item.Author, &item.AvatarURL, &item.Body, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *Repo) InsertComment(ctx context.Context, userID, cardID int64, clientKey, body string) (*domain.Comment, error) {
	_, err := r.db.ExecContext(ctx, `INSERT INTO card_comments(card_id,user_id,client_key,body) VALUES($1,$2,$3,$4) ON CONFLICT(user_id,card_id,client_key) DO NOTHING`, cardID, userID, clientKey, body)
	if err != nil {
		return nil, err
	}
	var item domain.Comment
	err = r.db.QueryRowContext(ctx, commentSelect+`WHERE c.card_id=$1 AND c.user_id=$2 AND c.client_key=$3`, cardID, userID, clientKey).Scan(&item.ID, &item.UserID, &item.Author, &item.AvatarURL, &item.Body, &item.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &item, nil
}
