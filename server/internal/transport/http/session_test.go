package httpapi

import (
	"context"
	"testing"
	"time"
)

func newTestSessionStore(now time.Time) (*memSessionStore, *time.Time) {
	s := NewSessionStore().(*memSessionStore)
	clock := now
	s.now = func() time.Time { return clock }
	return s, &clock
}

// 会话到期后 Get 必须视为未命中，并惰性删除对应记录。
func TestMemSessionExpires(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	s, clock := newTestSessionStore(start)

	sid, err := s.Create(ctx, 7)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if uid, ok, _ := s.Get(ctx, sid); !ok || uid != 7 {
		t.Fatalf("未过期会话应命中，got uid=%d ok=%v", uid, ok)
	}

	// 到期时刻即视为过期（与 PG 实现的 expires_at <= now 一致）。
	*clock = start.Add(SessionTTL)
	if _, ok, _ := s.Get(ctx, sid); ok {
		t.Fatal("到期会话不应命中")
	}
	s.mu.RLock()
	_, exists := s.data[sid]
	s.mu.RUnlock()
	if exists {
		t.Fatal("过期会话应被惰性删除")
	}
}

func TestMemSessionRevokeAndRebind(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	s, clock := newTestSessionStore(start)

	sid, _ := s.Create(ctx, 1)
	if err := s.Rebind(ctx, sid, 2); err != nil {
		t.Fatalf("rebind: %v", err)
	}
	if uid, ok, _ := s.Get(ctx, sid); !ok || uid != 2 {
		t.Fatalf("rebind 后 uid=%d ok=%v", uid, ok)
	}
	if err := s.Revoke(ctx, sid); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, ok, _ := s.Get(ctx, sid); ok {
		t.Fatal("revoke 后不应命中")
	}

	// 已过期会话的 Rebind 不应把记录复活。
	sid, _ = s.Create(ctx, 1)
	*clock = start.Add(SessionTTL + time.Second)
	if err := s.Rebind(ctx, sid, 3); err != nil {
		t.Fatalf("rebind expired: %v", err)
	}
	if _, ok, _ := s.Get(ctx, sid); ok {
		t.Fatal("过期会话 Rebind 后仍不应命中")
	}
}

// 创建路径的周期性清理应能移除从未再次访问的过期会话。
func TestMemSessionPruneOnCreate(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	s, clock := newTestSessionStore(start)
	for i := 0; i < 255; i++ {
		if _, err := s.Create(ctx, int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	s.mu.RLock()
	before := len(s.data)
	s.mu.RUnlock()
	if before != 255 {
		t.Fatalf("want 255 sessions, got %d", before)
	}
	*clock = start.Add(SessionTTL + time.Second)
	if _, err := s.Create(ctx, 999); err != nil {
		t.Fatal(err)
	}
	s.mu.RLock()
	after := len(s.data)
	s.mu.RUnlock()
	if after != 1 {
		t.Fatalf("第 256 次创建应清理过期会话，got %d", after)
	}
}
