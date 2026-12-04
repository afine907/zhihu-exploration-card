package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

// UpdateUserProfile 刷新昵称/头像；空字符串表示「上游没给」，保留原值。
func (r *Repo) UpdateUserProfile(ctx context.Context, userID int64, nickname, avatar string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET
			nickname   = COALESCE(NULLIF(?,''), nickname),
			avatar_url = COALESCE(NULLIF(?,''), avatar_url)
		WHERE id = ?`, nickname, avatar, userID)
	return err
}

// UpsertZhihuAccount 同一用户只保留一份令牌，重复登录直接覆盖。
func (r *Repo) UpsertZhihuAccount(ctx context.Context, acc domain.ZhihuAccount) error {
	var expires any
	if !acc.TokenExpiresAt.IsZero() {
		expires = acc.TokenExpiresAt.UTC().Format(tsLayout)
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO zhihu_accounts
			(user_id, uid, hash_id, fullname, avatar_url, headline, description,
			 access_token, token_expires_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET
			uid              = excluded.uid,
			hash_id          = excluded.hash_id,
			fullname         = excluded.fullname,
			avatar_url       = excluded.avatar_url,
			headline         = excluded.headline,
			description      = excluded.description,
			access_token     = excluded.access_token,
			token_expires_at = excluded.token_expires_at,
			updated_at       = excluded.updated_at`,
		acc.UserID, acc.UID, acc.HashID, acc.Fullname, acc.AvatarURL,
		acc.Headline, acc.Description, acc.AccessToken, expires,
		time.Now().UTC().Format(tsLayout))
	return err
}

// GetZhihuAccount 未绑定时返回 domain.ErrZhihuNotLinked（而不是 sql.ErrNoRows），
// 让上层错误码映射只需要认识领域错误。
func (r *Repo) GetZhihuAccount(ctx context.Context, userID int64) (*domain.ZhihuAccount, error) {
	var (
		acc     domain.ZhihuAccount
		expires sql.NullString
		updated string
	)
	err := r.db.QueryRowContext(ctx, `
		SELECT user_id, uid, COALESCE(hash_id,''), fullname, COALESCE(avatar_url,''),
		       COALESCE(headline,''), COALESCE(description,''), access_token,
		       token_expires_at, updated_at
		  FROM zhihu_accounts WHERE user_id = ?`, userID).
		Scan(&acc.UserID, &acc.UID, &acc.HashID, &acc.Fullname, &acc.AvatarURL,
			&acc.Headline, &acc.Description, &acc.AccessToken, &expires, &updated)
	if err == sql.ErrNoRows {
		return nil, domain.ErrZhihuNotLinked
	}
	if err != nil {
		return nil, err
	}
	if expires.Valid {
		acc.TokenExpiresAt = parseTS(expires.String)
	}
	acc.UpdatedAt = parseTS(updated)
	return &acc, nil
}
