package today

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
)

func TestTenDrawsConcurrentAcrossServiceInstances(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-06", 20, 100)
	u, _ := r.CreateGuest(context.Background(), "quota-concurrent")
	var wg sync.WaitGroup
	var mu sync.Mutex
	successful := 0
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// 各实例没有共享进程锁；额度由同一个数据库事务守住。
			_, err := newSvcAt(r, "2026-12-06").Draw(context.Background(), u.ID, fmt.Sprintf("click-%d", i))
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				successful++
			} else if err != domain.ErrDailyDrawLimit {
				t.Errorf("unexpected %v", err)
			}
		}(i)
	}
	wg.Wait()
	if successful != 10 {
		t.Fatalf("successful draws=%d, want 10", successful)
	}
	v, err := newSvcAt(r, "2026-12-06").View(context.Background(), u.ID)
	if err != nil || v.DrawnCount != 10 || v.Remaining != 0 || v.Reason != "daily_limit" {
		t.Fatalf("bad persisted view: %+v %v", v, err)
	}
}

func TestConcurrentSameKeyConsumesOneAndReplaysAtLimit(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-06", 20, 100)
	u, _ := r.CreateGuest(context.Background(), "same-key")
	ctx := context.Background()
	var wg sync.WaitGroup
	var first sync.Once
	var firstCardNo int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := newSvcAt(r, "2026-12-06").Draw(ctx, u.ID, "same")
			if err != nil || v.JustDrawn == nil {
				t.Errorf("replay: %+v %v", v, err)
				return
			}
			first.Do(func() { firstCardNo = v.JustDrawn.CardNo })
			if v.JustDrawn.CardNo != firstCardNo {
				t.Errorf("same request key got a different card: %d and %d", firstCardNo, v.JustDrawn.CardNo)
			}
		}()
	}
	wg.Wait()
	for i := 1; i < 10; i++ {
		if _, err := newSvcAt(r, "2026-12-06").Draw(ctx, u.ID, fmt.Sprintf("more-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	replay, err := newSvcAt(r, "2026-12-06").Draw(ctx, u.ID, "same")
	if err != nil || !replay.IdempotentReplay || replay.DrawnCount != 10 || replay.JustDrawn.CardNo != firstCardNo {
		t.Fatalf("quota retry charged twice: %+v %v", replay, err)
	}
}

func TestReadExclusionAndUnreadReturnAfterMidnight(t *testing.T) {
	r := newTestRepo(t)
	seedPool(t, r, "2026-12-06", 20, 100)
	ctx := context.Background()
	u, _ := r.CreateGuest(ctx, "midnight-reader")
	svc := newSvcAt(r, "2026-12-06")
	read, err := svc.Draw(ctx, u.ID, "day1-read")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 10; i++ {
		if _, err := svc.Draw(ctx, u.ID, fmt.Sprintf("day1-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.RecordRead(ctx, u.ID, read.JustDrawn.CardID, "2026-12-06", time.Now()); err != nil {
		t.Fatal(err)
	}
	v, err := newSvcAt(r, "2026-12-07").View(ctx, u.ID)
	if err != nil || v.DrawnCount != 0 || v.Remaining != 10 || v.AvailableCount != 19 {
		t.Fatalf("midnight: %+v %v", v, err)
	}
	// 尚未发布的未来人工池不泄露。
	seedPool(t, r, "2026-12-09", 2, 500)
	for i := 0; i < 10; i++ {
		next, err := newSvcAt(r, "2026-12-07").Draw(ctx, u.ID, fmt.Sprintf("day2-%d", i))
		if err != nil || next.JustDrawn.CardNo >= 500 || next.JustDrawn.CardID == read.JustDrawn.CardID {
			t.Fatalf("bad draw after midnight: %+v %v", next, err)
		}
	}
}
