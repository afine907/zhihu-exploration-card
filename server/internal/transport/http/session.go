package httpapi

import (
	"context"
	"sync"
	"time"
)

// SessionStore 是会话端口。内存实现用于测试/单机，
// PostgreSQL 实现用于多副本部署（容器重启不掉登录态）。
//
// 语义要求：
//   - Create 返回不可猜测的 opaque id（由实现负责生成）
//   - Get 在过期后必须视为不存在
//   - Rebind 让会话指向新 userID（游客合并用）
type SessionStore interface {
	Create(ctx context.Context, userID int64) (string, error)
	Get(ctx context.Context, sid string) (int64, bool, error)
	Revoke(ctx context.Context, sid string) error
	Rebind(ctx context.Context, sid string, userID int64) error
}

// SessionTTL 会话有效期，与 Cookie Max-Age 保持一致。
const SessionTTL = 30 * 24 * time.Hour

// ---------- 内存实现 ----------

type memSessionStore struct {
	mu   sync.RWMutex
	data map[string]int64
}

// NewSessionStore 内存会话（单机/测试）。
func NewSessionStore() SessionStore {
	return &memSessionStore{data: make(map[string]int64)}
}

func (s *memSessionStore) Create(_ context.Context, userID int64) (string, error) {
	id := newOpaqueID()
	s.mu.Lock()
	s.data[id] = userID
	s.mu.Unlock()
	return id, nil
}

func (s *memSessionStore) Get(_ context.Context, sid string) (int64, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	uid, ok := s.data[sid]
	return uid, ok, nil
}

func (s *memSessionStore) Revoke(_ context.Context, sid string) error {
	s.mu.Lock()
	delete(s.data, sid)
	s.mu.Unlock()
	return nil
}

func (s *memSessionStore) Rebind(_ context.Context, sid string, userID int64) error {
	s.mu.Lock()
	if _, ok := s.data[sid]; ok {
		s.data[sid] = userID
	}
	s.mu.Unlock()
	return nil
}
