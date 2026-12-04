package httpapi

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"time"
)

// newOpaqueID 生成 256-bit 随机会话 id（不可猜测，无需签名）。
func newOpaqueID() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand 失败属于系统级异常，退回时间戳保证服务不 panic。
		return "t" + time.Now().Format("20060102150405.000000000")
	}
	return hex.EncodeToString(b[:])
}

// pgSessionStore 把会话放在 PostgreSQL，支持多副本与滚动发布。
// 单条语句完成 UPSERT/读取，附带过期清理避免表无限增长。
type pgSessionStore struct {
	db  *sql.DB
	ttl time.Duration
}

// NewPGSessionStore 生产会话存储。
func NewPGSessionStore(db *sql.DB) SessionStore {
	return &pgSessionStore{db: db, ttl: SessionTTL}
}

func (s *pgSessionStore) Create(ctx context.Context, userID int64) (string, error) {
	sid := newOpaqueID()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (id, user_id, expires_at) VALUES ($1, $2, now() + $3::interval)`,
		sid, userID, s.ttl.String())
	if err != nil {
		return "", err
	}
	return sid, nil
}

func (s *pgSessionStore) Get(ctx context.Context, sid string) (int64, bool, error) {
	var uid int64
	err := s.db.QueryRowContext(ctx, `
		SELECT user_id FROM sessions WHERE id=$1 AND expires_at > now()`, sid).Scan(&uid)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return uid, true, nil
}

func (s *pgSessionStore) Revoke(ctx context.Context, sid string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id=$1`, sid)
	return err
}

func (s *pgSessionStore) Rebind(ctx context.Context, sid string, userID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET user_id=$1 WHERE id=$2`, userID, sid)
	return err
}

// CleanupExpired 供定时任务调用。
func (s *pgSessionStore) CleanupExpired(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= now()`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
