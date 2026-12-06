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

// 预置内容端到端：未抽卡不泄露封面；抽到后可读 3 图 + 2 题；来源不冒充同行评审。
func TestPresetPoolUnlockAndVoting(t *testing.T) {
	ctx := context.Background()
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for i := 0; i < 2; i++ {
		if err := Load(ctx, r, "2026-12-05"); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := r.DailyPool(ctx, "2026-12-05")
	if err != nil || len(pool) != presetCardCount {
		t.Fatalf("pool=%d err=%v", len(pool), err)
	}
	u, err := r.CreateGuest(ctx, "preset-test")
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

	// 池里全是预置卡，第一抽必定带封面元数据。
	view, err = draw.Draw(ctx, u.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.DrawnCards) != 1 || view.DrawnCards[0].Editorial == nil {
		t.Fatal("抽出的预置卡应返回封面")
	}
	illustratedNo := view.DrawnCards[0].CardNo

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
