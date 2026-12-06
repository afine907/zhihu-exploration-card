package seed

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/service/card"
	"github.com/afine907/zhihu-exploration-card/server/internal/service/today"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

func TestIllustratedPoolUnlockAndVoting(t *testing.T) {
	ctx := context.Background()
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for i := 0; i < 2; i++ {
		if err := LoadIllustrated(ctx, r, "2026-12-05"); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := r.DailyPool(ctx, "2026-12-05")
	if err != nil || len(pool) != 20 {
		t.Fatalf("pool=%d err=%v", len(pool), err)
	}
	u, err := r.CreateGuest(ctx, "illustrated-test")
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.FixedZone("CST", 8*3600)) }
	draw := today.New(r).WithClock(clock)
	view, err := draw.View(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "editorial") || strings.Contains(string(raw), ".webp") {
		t.Fatal("未抽卡时泄露了封面元数据")
	}
	svc := card.New(r)
	if _, err := svc.GetCard(ctx, u.ID, 101); err != domain.ErrCardNotUnlocked {
		t.Fatalf("locked: %v", err)
	}
	// 20 张里只有 5 张旧卡，至多抽 6 张就一定有一张插画卡。
	var illustratedNo int32
	for i := 0; i < 6 && illustratedNo == 0; i++ {
		if view, err = draw.Draw(ctx, u.ID, ""); err != nil {
			t.Fatal(err)
		}
		for _, drawn := range view.DrawnCards {
			if drawn.Editorial != nil {
				if drawn.Grade != string(domain.GradeVerified) {
					t.Fatalf("插画卡封面应按主结论标实证，实际为 %s", drawn.Grade)
				}
				illustratedNo = drawn.CardNo
				break
			}
		}
	}
	if illustratedNo == 0 {
		t.Fatal("已抽出的插画卡应返回封面")
	}
	detail, err := svc.GetCard(ctx, u.ID, illustratedNo)
	if err != nil {
		t.Fatal(err)
	}
	images := 0
	var poll int64
	var answer struct {
		CorrectKey string `json:"correctKey"`
	}
	for _, b := range detail.Blocks {
		if b.Type == "illustration" {
			images++
		}
		if b.Type == "inline_poll" && poll == 0 {
			poll = b.ID
			if err := json.Unmarshal(b.Payload, &answer); err != nil {
				t.Fatal(err)
			}
		}
	}
	if images != 3 || poll == 0 {
		t.Fatal("应包含三张连续插图及互动题")
	}
	result, err := svc.Vote(ctx, u.ID, illustratedNo, poll, answer.CorrectKey)
	if err != nil || !result.IsCorrect || result.Distribution != nil {
		t.Fatalf("真实投票结果不正确: %+v %v", result, err)
	}
	if strings.Contains(detail.Sources.Summary, "经同行评审") {
		t.Fatal("不能把全部来源标成同行评审")
	}
	for _, source := range detail.Sources.Items {
		if source.PeerReviewed {
			t.Fatal("署名科普来源不能自动标成同行评审论文")
		}
	}
}

func TestIllustratedDoesNotOverwriteExistingPool(t *testing.T) {
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ctx := context.Background()
	if err := Load(ctx, r, "2026-12-05"); err != nil {
		t.Fatal(err)
	}
	if err := LoadIllustrated(ctx, r, "2026-12-05"); err == nil {
		t.Fatal("已有编排应拒绝覆盖")
	}
	count, _ := r.CardCount(ctx)
	if count != 23 {
		t.Fatalf("拒绝覆盖时不应插入新卡，got %d", count)
	}
}
