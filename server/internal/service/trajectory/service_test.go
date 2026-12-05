package trajectory

import (
	"context"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/service/card"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

func TestAllDrawsRemainAndCollectionOnlyAddsBadge(t *testing.T) {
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
		_, err = r.InsertDraw(ctx, u.ID, "2026-12-05", id, int16(i), time.Now(), "h5")
		if err != nil {
			t.Fatal(err)
		}
	}
	svc := New(r)
	view, err := svc.Trajectory(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Timeline) != 102 || view.Stats.TotalDrawn != 102 {
		t.Fatal("轨迹不得截断为最近50或100张")
	}
	for _, item := range view.Timeline {
		if item.IsCollected {
			t.Fatal("抽卡不能自动收藏")
		}
	}
	if _, err := card.New(r).ToggleCollect(ctx, u.ID, 1); err != nil {
		t.Fatal(err)
	}
	view, err = svc.Trajectory(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	stars := 0
	for _, item := range view.Timeline {
		if item.IsCollected {
			stars++
		}
	}
	if len(view.Timeline) != 102 || stars != 1 {
		t.Fatal("收藏只能新增角标，不应删除其他抽卡记录")
	}
	_, err = r.ToggleCollection(ctx, u.ID, firstID)
	if err != nil {
		t.Fatal(err)
	}
	view, _ = svc.Trajectory(ctx, u.ID)
	if len(view.Timeline) != 102 {
		t.Fatal("取消收藏不应删除抽卡记录")
	}
}
