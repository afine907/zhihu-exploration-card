package domain

import "time"

// ZhihuAccount 是一个用户绑定的知乎身份与 OAuth 令牌。
//
// 为什么单独一张表而不是塞进 users：
//   - access_token 是高敏数据，读写频率与用户资料不同，单独存储便于审计与按需清理；
//   - 令牌会过期并被替换，而 users 行的生命周期更长；
//   - 解绑操作只需删一行，不影响用户本身的轨迹数据。
//
// 令牌只存在于服务端，任何接口都不得把它下发给前端。
type ZhihuAccount struct {
	UserID         int64
	UID            string
	HashID         string
	Fullname       string
	AvatarURL      string
	Headline       string
	Description    string
	AccessToken    string
	TokenExpiresAt time.Time
	UpdatedAt      time.Time
}

// Expired 判断 OAuth 令牌是否已过期。
// expires_at 为零值表示上游没有给有效期，此时按「未过期」处理，由上游 401 兜底。
func (a ZhihuAccount) Expired(now time.Time) bool {
	return !a.TokenExpiresAt.IsZero() && now.After(a.TokenExpiresAt)
}
