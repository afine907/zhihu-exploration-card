package postgres

import (
	"context"
	"database/sql"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// UpdateUserProfile 刷新昵称/头像；空字符串表示「上游没给」，保留原值。
func (r *Repo) UpdateUserProfile(ctx context.Context, userID int64, nickname, avatar string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET
			nickname   = COALESCE(NULLIF($1,''), nickname),
			avatar_url = COALESCE(NULLIF($2,''), avatar_url)
		WHERE id = $3`, nickname, avatar, userID)
	return err
}

// UpsertZhihuAccount 同一用户只保留一份令牌，重复登录直接覆盖。
func (r *Repo) UpsertZhihuAccount(ctx context.Context, acc domain.ZhihuAccount) error {
	var expires any
	if !acc.TokenExpiresAt.IsZero() {
		expires = acc.TokenExpiresAt.UTC()
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO zhihu_accounts
			(user_id, uid, hash_id, fullname, avatar_url, headline, description,
			 access_token, token_expires_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,now())
		ON CONFLICT(user_id) DO UPDATE SET
			uid              = EXCLUDED.uid,
			hash_id          = EXCLUDED.hash_id,
			fullname         = EXCLUDED.fullname,
			avatar_url       = EXCLUDED.avatar_url,
			headline         = EXCLUDED.headline,
			description      = EXCLUDED.description,
			access_token     = EXCLUDED.access_token,
			token_expires_at = EXCLUDED.token_expires_at,
			updated_at       = now()`,
		acc.UserID, acc.UID, acc.HashID, acc.Fullname, acc.AvatarURL,
		acc.Headline, acc.Description, acc.AccessToken, expires)
	return err
}

// GetZhihuAccount 未绑定时返回 domain.ErrZhihuNotLinked。
func (r *Repo) GetZhihuAccount(ctx context.Context, userID int64) (*domain.ZhihuAccount, error) {
	var (
		acc     domain.ZhihuAccount
		expires sql.NullTime
	)
	err := r.db.QueryRowContext(ctx, `
		SELECT user_id, uid, COALESCE(hash_id,''), fullname, COALESCE(avatar_url,''),
		       COALESCE(headline,''), COALESCE(description,''), access_token,
		       token_expires_at, updated_at
		  FROM zhihu_accounts WHERE user_id = $1`, userID).
		Scan(&acc.UserID, &acc.UID, &acc.HashID, &acc.Fullname, &acc.AvatarURL,
			&acc.Headline, &acc.Description, &acc.AccessToken, &expires, &acc.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, domain.ErrZhihuNotLinked
	}
	if err != nil {
		return nil, err
	}
	if expires.Valid {
		acc.TokenExpiresAt = expires.Time
	}
	return &acc, nil
}
