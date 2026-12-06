package trajectory

import (
	"context"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store/counting"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

// 预算：轨迹首页（1 年 = 7300 抽）最多 8 次 Repo 调用。
// 历史值 ≈14604 次（1 + N/100 分页 + 2 + 2N），长历史用户单请求就能打满数据库。
const budgetTrajectory = 8

// BenchmarkTrajectoryYear 用 7300 条阅读记录验证长时间线的分页预算。
func BenchmarkTrajectoryYear(b *testing.B) {
	ctx := context.Background()
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		b.Fatalf("init sqlite repo: %v", err)
	}
	b.Cleanup(func() { _ = r.Close() })

	u, err := r.CreateZhihuUser(ctx, "bench-trajectory", "基准用户", "")
	if err != nil {
		b.Fatal(err)
	}

	// 每张卡对同一用户只能被抽一次（uk_draw_user_card），
	// 因此 365 天 × 20 抽需要 7300 张不同的卡。
	var ids []int64
	for i := 0; i < 365*20; i++ {
		id, err := r.SeedCard(sqlitestore.SeedCard{
			CardNo: int32(1000 + i), Status: domain.CardPublished, Grade: domain.GradeVerified,
			Title: "基准卡", Discipline: "认知科学",
		})
		if err != nil {
			b.Fatal(err)
		}
		ids = append(ids, id)
	}

	start := time.Date(2025, 12, 6, 10, 0, 0, 0, time.UTC)
	for day := 0; day < 365; day++ {
		bizDate := start.AddDate(0, 0, -day).Format("2006-01-02")
		for i := 0; i < 20; i++ {
			id := ids[day*20+i]
			if _, err := r.InsertDraw(ctx, u.ID, bizDate, id, int16(i+1), start.AddDate(0, 0, -day), "h5"); err != nil {
				b.Fatal(err)
			}
			if err := r.RecordRead(ctx, u.ID, id, bizDate, start.AddDate(0, 0, -day)); err != nil {
				b.Fatal(err)
			}
			if i%4 == 0 {
				// 1/4 的卡读完，让 stats 的聚合分支真正有数据
				if err := r.UpsertProgress(ctx, domain.ReadingProgress{UserID: u.ID, CardID: id, MaxPct: 100}); err != nil {
					b.Fatal(err)
				}
			}
		}
	}

	counter := counting.New(r)
	svc := New(counter)

	// 预热
	if _, err := svc.Trajectory(ctx, u.ID, 0, DefaultTrajectoryLimit); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	var queries int
	for i := 0; i < b.N; i++ {
		counter.Reset()
		res, err := svc.Trajectory(ctx, u.ID, 0, DefaultTrajectoryLimit)
		if err != nil {
			b.Fatal(err)
		}
		if res.Stats.TotalDrawn != 7300 {
			b.Fatalf("stats 必须基于全量聚合，实际 totalDrawn=%d", res.Stats.TotalDrawn)
		}
		q := counter.Calls()
		if q > budgetTrajectory {
			b.Fatalf("轨迹 Repo 调用 %d 次，超出预算 %d：疑似又退化成逐条查询", q, budgetTrajectory)
		}
		queries += q
	}
	b.StopTimer()
	b.ReportMetric(float64(queries)/float64(b.N), "queries/op")
	b.ReportMetric(float64(budgetTrajectory), "budget")
}
