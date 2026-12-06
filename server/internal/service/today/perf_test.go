package today

import (
	"context"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store/counting"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

// 性能预算：一次今日页读取（20 张已抽）最多 7 次 Repo 调用。
//
// 历史值 45 次（5 + 2N，N=20）。预算跟着结构走而不是跟着机器走，
// 所以这个断言在 CI 的任意机器上都稳定；真正的延迟由 scripts/perf_ab.sh 量。
const (
	budgetTodayView = 7
	budgetTodayDraw = 12
)

const benchBizDate = "2026-12-06"

func benchSvc(b *testing.B, drawn int) (*Svc, *counting.Store, int64) {
	b.Helper()
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		b.Fatalf("init sqlite repo: %v", err)
	}
	b.Cleanup(func() { _ = r.Close() })

	ctx := context.Background()
	var ids []int64
	for i := 0; i < 20; i++ {
		no := int32(100 + i)
		id, err := r.SeedCard(sqlitestore.SeedCard{
			CardNo: no, Status: domain.CardApproved, Grade: domain.GradeVerified,
			Title: "基准卡", Summary: "摘要", Discipline: "认知科学",
			ReadingMinutes: 3, Verifier: "知乎专业编辑部", SourceCount: 2,
		})
		if err != nil {
			b.Fatalf("seed card: %v", err)
		}
		if err := r.PutPoolEntry(ctx, benchBizDate, int16(i+1), id, 1); err != nil {
			b.Fatalf("put pool: %v", err)
		}
		ids = append(ids, id)
	}
	if _, err := r.PublishPool(ctx, benchBizDate); err != nil {
		b.Fatalf("publish pool: %v", err)
	}

	u, err := r.CreateGuest(ctx, "bench-device")
	if err != nil {
		b.Fatalf("create guest: %v", err)
	}
	for i := 0; i < drawn; i++ {
		if _, err := r.InsertDraw(ctx, u.ID, benchBizDate, ids[i], int16(i+1), time.Now(), "h5"); err != nil {
			b.Fatalf("insert draw: %v", err)
		}
	}

	counter := counting.New(r)
	at, err := time.Parse(time.RFC3339, benchBizDate+"T10:00:00+08:00")
	if err != nil {
		b.Fatal(err)
	}
	svc := New(counter).WithClock(func() time.Time { return at })
	return svc, counter, u.ID
}

// BenchmarkTodayView20 今日页读取：20 张已抽。
func BenchmarkTodayView20(b *testing.B) {
	svc, counter, uid := benchSvc(b, 19)
	ctx := context.Background()

	// 预热：把惰性初始化（连接、预编译语句）排除在测量之外
	if _, err := svc.View(ctx, uid); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	var queries int
	for i := 0; i < b.N; i++ {
		counter.Reset()
		if _, err := svc.View(ctx, uid); err != nil {
			b.Fatal(err)
		}
		q := counter.Calls()
		if q > budgetTodayView {
			b.Fatalf("今日页 Repo 调用 %d 次，超出预算 %d：疑似又退化成 N+1", q, budgetTodayView)
		}
		queries += q
	}
	b.StopTimer()
	b.ReportMetric(float64(queries)/float64(b.N), "queries/op")
	b.ReportMetric(float64(budgetTodayView), "budget")
}

// BenchmarkTodayDraw 抽卡全流程：新访客登录 + 今日页 + 抽一张 + 返回整页快照。
func BenchmarkTodayDraw(b *testing.B) {
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		b.Fatalf("init sqlite repo: %v", err)
	}
	b.Cleanup(func() { _ = r.Close() })

	ctx := context.Background()
	for i := 0; i < 20; i++ {
		id, err := r.SeedCard(sqlitestore.SeedCard{
			CardNo: int32(200 + i), Status: domain.CardApproved, Grade: domain.GradeVerified,
			Title: "基准卡", Summary: "摘要", Discipline: "认知科学",
			ReadingMinutes: 3, Verifier: "知乎专业编辑部", SourceCount: 2,
		})
		if err != nil {
			b.Fatalf("seed card: %v", err)
		}
		if err := r.PutPoolEntry(ctx, benchBizDate, int16(i+1), id, 1); err != nil {
			b.Fatalf("put pool: %v", err)
		}
	}
	if _, err := r.PublishPool(ctx, benchBizDate); err != nil {
		b.Fatalf("publish pool: %v", err)
	}

	counter := counting.New(r)
	at, _ := time.Parse(time.RFC3339, benchBizDate+"T10:00:00+08:00")
	svc := New(counter).WithClock(func() time.Time { return at })

	b.ResetTimer()
	var queries int
	for i := 0; i < b.N; i++ {
		// 每轮换一个访客，保证总是「从空抽到第 1 张」的路径
		u, err := r.CreateGuest(ctx, "bench-"+time.Now().Format("150405.000000")+itoa64(int64(i)))
		if err != nil {
			b.Fatal(err)
		}
		counter.Reset()
		if _, err := svc.Draw(ctx, u.ID, ""); err != nil {
			b.Fatal(err)
		}
		q := counter.Calls()
		if q > budgetTodayDraw {
			b.Fatalf("抽卡 Repo 调用 %d 次，超出预算 %d", q, budgetTodayDraw)
		}
		queries += q
	}
	b.StopTimer()
	b.ReportMetric(float64(queries)/float64(b.N), "queries/op")
	b.ReportMetric(float64(budgetTodayDraw), "budget")
}
