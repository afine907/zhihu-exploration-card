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

// memSession 带过期时间；内存实现长期运行时必须能淘汰过期会话，否则 map 只增不减。
type memSession struct {
	userID    int64
	expiresAt time.Time
}

type memSessionStore struct {
	mu      sync.RWMutex
	data    map[string]memSession
	now     func() time.Time
	creates uint64
}

// NewSessionStore 内存会话（单机/测试）。
func NewSessionStore() SessionStore {
	return &memSessionStore{data: make(map[string]memSession), now: time.Now}
}

// pruneLocked 删除所有已过期会话；调用方需持有写锁。
func (s *memSessionStore) pruneLocked(now time.Time) {
	for sid, sess := range s.data {
		if !now.Before(sess.expiresAt) {
			delete(s.data, sid)
		}
	}
}

func (s *memSessionStore) Create(_ context.Context, userID int64) (string, error) {
	id := newOpaqueID()
	now := s.now()
	s.mu.Lock()
	s.data[id] = memSession{userID: userID, expiresAt: now.Add(SessionTTL)}
	s.creates++
	// 每 256 次创建顺带清一次，避免从未被再次访问的过期会话长期驻留。
	if s.creates%256 == 0 {
		s.pruneLocked(now)
	}
	s.mu.Unlock()
	return id, nil
}

func (s *memSessionStore) Get(_ context.Context, sid string) (int64, bool, error) {
	now := s.now()
	s.mu.RLock()
	sess, ok := s.data[sid]
	s.mu.RUnlock()
	if !ok {
		return 0, false, nil
	}
	if !now.Before(sess.expiresAt) {
		// 惰性删除；双检防止与并发的 Rebind 互相踩踏。
		s.mu.Lock()
		if cur, exists := s.data[sid]; exists && !s.now().Before(cur.expiresAt) {
			delete(s.data, sid)
		}
		s.mu.Unlock()
		return 0, false, nil
	}
	return sess.userID, true, nil
}

func (s *memSessionStore) Revoke(_ context.Context, sid string) error {
	s.mu.Lock()
	delete(s.data, sid)
	s.mu.Unlock()
	return nil
}

func (s *memSessionStore) Rebind(_ context.Context, sid string, userID int64) error {
	now := s.now()
	s.mu.Lock()
	sess, ok := s.data[sid]
	if ok && now.Before(sess.expiresAt) {
		sess.userID = userID
		s.data[sid] = sess
	} else if ok {
		delete(s.data, sid)
	}
	s.mu.Unlock()
	return nil
}
