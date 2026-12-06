package trajectory

import (
	"context"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/service/card"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

// collectAll 按游标翻完所有页，返回完整时间线。
// 语义从「一次性返回全部」改成「分页但一条不少」，因此不变量在测试里要显式验证。
func collectAll(t *testing.T, svc *Svc, userID int64) []TimelineItem {
	t.Helper()
	var all []TimelineItem
	var cursor int64
	for page := 0; page < 100; page++ {
		res, err := svc.Trajectory(context.Background(), userID, cursor, 20)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Timeline) > 20 {
			t.Fatalf("单页超过 limit：%d", len(res.Timeline))
		}
		all = append(all, res.Timeline...)
		if !res.HasMore {
			if res.NextCursor != nil {
				t.Fatal("hasMore=false 时不应再给 nextCursor")
			}
			return all
		}
		if res.NextCursor == nil {
			t.Fatal("hasMore=true 时必须给 nextCursor")
		}
		if *res.NextCursor == cursor {
			t.Fatal("nextCursor 未前进，会导致死循环")
		}
		cursor = *res.NextCursor
	}
	t.Fatal("翻页次数异常，疑似游标不收敛")
	return nil
}

func TestAllReadHistoryRemainsAndCollectionOnlyAddsBadge(t *testing.T) {
	ctx := context.Background()
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	u, err := r.CreateZhihuUser(ctx, "local-test-user", "测试用户", "")
	if err != nil {
		t.Fatal(err)
	}
	var firstID int64
	for i := 1; i <= 102; i++ {
		id, err := r.SeedCard(sqlitestore.SeedCard{CardNo: int32(i), Status: domain.CardPublished, Grade: domain.GradeConsensus, Title: "卡片", Discipline: "科普"})
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			firstID = id
		}
		err = r.RecordRead(ctx, u.ID, id, "2026-12-05", time.Now())
		if err != nil {
			t.Fatal(err)
		}
	}
	svc := New(r)

	all := collectAll(t, svc, u.ID)
	if len(all) != 102 {
		t.Fatalf("分页后必须仍能取到全部 102 张，实际 %d", len(all))
	}
	for _, item := range all {
		if item.IsCollected {
			t.Fatal("抽卡不能自动收藏")
		}
	}

	// stats 必须基于全量聚合，不受分页影响
	first, err := svc.Trajectory(ctx, u.ID, 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	if first.Stats.TotalDrawn != 102 {
		t.Fatalf("totalDrawn 应为全量 102，实际 %d", first.Stats.TotalDrawn)
	}

	if _, err := card.New(r).ToggleCollect(ctx, u.ID, 1); err != nil {
		t.Fatal(err)
	}
	all = collectAll(t, svc, u.ID)
	stars := 0
	for _, item := range all {
		if item.IsCollected {
			stars++
		}
	}
	if len(all) != 102 || stars != 1 {
		t.Fatalf("收藏只能新增角标，不应删除其他抽卡记录（len=%d stars=%d）", len(all), stars)
	}

	if _, err := r.ToggleCollection(ctx, u.ID, firstID); err != nil {
		t.Fatal(err)
	}
	if all = collectAll(t, svc, u.ID); len(all) != 102 {
		t.Fatal("取消收藏不应删除抽卡记录")
	}
}

func TestTrajectoryLimitClamped(t *testing.T) {
	ctx := context.Background()
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	u, err := r.CreateZhihuUser(ctx, "clamp-user", "测试用户", "")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 60; i++ {
		id, err := r.SeedCard(sqlitestore.SeedCard{CardNo: int32(i), Status: domain.CardPublished, Grade: domain.GradeConsensus, Title: "卡片", Discipline: "科普"})
		if err != nil {
			t.Fatal(err)
		}
		if err := r.RecordRead(ctx, u.ID, id, "2026-12-05", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	svc := New(r)

	cases := []struct {
		limit int
		want  int
	}{
		{limit: 0, want: DefaultTrajectoryLimit}, // 0 → 默认 20
		{limit: -3, want: DefaultTrajectoryLimit},
		{limit: 1, want: 1},
		{limit: 999, want: MaxTrajectoryLimit}, // 超上限 → 50
	}
	for _, c := range cases {
		res, err := svc.Trajectory(ctx, u.ID, 0, c.limit)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Timeline) != c.want {
			t.Fatalf("limit=%d 期望 %d 条，实际 %d", c.limit, c.want, len(res.Timeline))
		}
	}
}

func TestTrajectoryStatsAggregation(t *testing.T) {
	ctx := context.Background()
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	u, err := r.CreateZhihuUser(ctx, "stats-user", "测试用户", "")
	if err != nil {
		t.Fatal(err)
	}
	// 两天抽了三张，两张打开正文，其中一张读完。
	type seed struct {
		cardNo     int32
		discipline string
		maxPct     int16
		day        string
	}
	seeds := []seed{
		{1, "科普", 100, "2026-12-05"},
		{2, "科普", 30, "2026-12-04"},
		{3, "历史", 0, "2026-12-04"},
	}
	for _, s := range seeds {
		id, err := r.SeedCard(sqlitestore.SeedCard{CardNo: s.cardNo, Status: domain.CardPublished, Grade: domain.GradeConsensus, Title: "卡片", Discipline: s.discipline})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.InsertDraw(ctx, u.ID, s.day, id, int16(s.cardNo), time.Now(), "h5"); err != nil {
			t.Fatal(err)
		}
		if s.maxPct > 0 {
			if err := r.RecordRead(ctx, u.ID, id, s.day, time.Now()); err != nil {
				t.Fatal(err)
			}
			if err := r.UpsertProgress(ctx, domain.ReadingProgress{UserID: u.ID, CardID: id, MaxPct: s.maxPct}); err != nil {
				t.Fatal(err)
			}
		}
	}

	res, err := New(r).Trajectory(ctx, u.ID, 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.TotalDrawn != 2 {
		t.Fatalf("totalDrawn=%d want 2", res.Stats.TotalDrawn)
	}
	if res.Stats.CardsRead != 2 || len(res.Timeline) != 2 {
		t.Fatalf("cardsRead=%d timeline=%d want 2 opened cards", res.Stats.CardsRead, len(res.Timeline))
	}
	if res.Stats.Disciplines != 1 {
		t.Fatalf("disciplines=%d want 1（只统计打开正文的卡）", res.Stats.Disciplines)
	}
	if res.Stats.StreakDays != 2 {
		t.Fatalf("streakDays=%d want 2（12-04 与 12-05 连续）", res.Stats.StreakDays)
	}
}
