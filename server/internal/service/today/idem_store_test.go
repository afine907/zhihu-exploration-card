package today

import (
	"context"
	"testing"
	"time"
)

// 内存幂等记录到期后必须视为未命中，避免单机长期运行 map 无限增长。
func TestMemIdemStoreExpires(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	s := NewMemIdemStore().(*memIdemStore)
	now := start
	s.now = func() time.Time { return now }

	if err := s.Save(ctx, 7, "key-1", &View{}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, ok, err := s.Lookup(ctx, 7, "key-1"); err != nil || !ok {
		t.Fatalf("未过期记录应命中：ok=%v err=%v", ok, err)
	}

	now = start.Add(memIdemTTL)
	if _, ok, _ := s.Lookup(ctx, 7, "key-1"); ok {
		t.Fatal("到期记录不应命中")
	}
	s.mu.Lock()
	_, exists := s.data[idemKey(7, "key-1")]
	s.mu.Unlock()
	if exists {
		t.Fatal("过期记录应被惰性删除")
	}
}

// 不同用户/不同 key 互不影响，且写入路径的周期性清理能移除过期记录。
func TestMemIdemStorePruneOnSave(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	s := NewMemIdemStore().(*memIdemStore)
	now := start
	s.now = func() time.Time { return now }

	for i := 0; i < 255; i++ {
		if err := s.Save(ctx, 1, "key-"+itoa64(int64(i)), &View{}); err != nil {
			t.Fatal(err)
		}
	}
	now = start.Add(memIdemTTL + time.Second)
	if err := s.Save(ctx, 1, "key-255", &View{}); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	size := len(s.data)
	s.mu.Unlock()
	if size != 1 {
		t.Fatalf("第 256 次写入应清理过期记录，got %d", size)
	}
	if _, ok, _ := s.Lookup(ctx, 1, "key-255"); !ok {
		t.Fatal("新记录应命中")
	}
}
