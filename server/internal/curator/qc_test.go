package curator

import (
	"context"
	"strings"
	"testing"

	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

func validDraft(t *testing.T) cardDraft {
	t.Helper()
	ev := []store.Evidence{
		{ID: 1, Title: "回答一", URL: "https://www.zhihu.com/question/1/answer/1", Author: "甲"},
		{ID: 2, Title: "论文", URL: "https://example.org/paper/1", Author: "乙"},
	}
	d, err := (fixtureGenerator{}).Generate(context.Background(), GenerateRequest{Topic: "心流状态是怎么产生的？", Evidence: ev})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestValidateDraftAcceptsFixtureCard(t *testing.T) {
	d := validDraft(t)
	if issues := validateDraft(&d, evidenceMap([]store.Evidence{
		{ID: 1, URL: "https://www.zhihu.com/question/1/answer/1"},
		{ID: 2, URL: "https://example.org/paper/1"},
	})); len(issues) != 0 {
		t.Fatalf("fixture card should pass, got %v", issues)
	}
}

func TestValidateDraftRules(t *testing.T) {
	ev := evidenceMap([]store.Evidence{
		{ID: 1, URL: "https://www.zhihu.com/question/1/answer/1"},
		{ID: 2, URL: "https://www.zhihu.com/question/1/answer/2"},
	})

	t.Run("title length", func(t *testing.T) {
		d := validDraft(t)
		d.Title = "短"
		if issues := validateDraft(&d, ev); len(issues) == 0 {
			t.Fatal("want title issue")
		}
	})

	t.Run("grade capped without external source", func(t *testing.T) {
		d := validDraft(t)
		d.Grade = "verified"
		issues := validateDraft(&d, ev)
		if len(issues) != 0 {
			t.Fatalf("unexpected issues: %v", issues)
		}
		if d.Grade != "consensus" {
			t.Fatalf("grade=%s want consensus without external source", d.Grade)
		}
	})

	t.Run("unknown source id", func(t *testing.T) {
		d := validDraft(t)
		d.SourceIDs = []int64{1, 99}
		if issues := validateDraft(&d, ev); len(issues) == 0 {
			t.Fatal("want source issue")
		}
	})

	t.Run("stage boundary missing", func(t *testing.T) {
		d := validDraft(t)
		d.Stages[2].Text = "这一段的长度需要在四十五到一百字之间，但这里故意不写任何表示边界或者不确定性的词语，看看规则会不会把它拦下来，同时保证长度足够触发检查而不是只触发长度规则。"
		// 去掉边界词后再检查
		d.Stages[2].Text = strings.NewReplacer("但", "", "仍", "", "可能", "", "边界", "", "不确定", "", "取决于", "", "至少", "", "并非", "").Replace(d.Stages[2].Text)
		if issues := validateDraft(&d, ev); len(issues) == 0 {
			t.Fatal("want boundary issue")
		}
	})

	t.Run("html rejected", func(t *testing.T) {
		d := validDraft(t)
		d.Stages[0].Text = d.Stages[0].Text + "<script>alert(1)</script>"
		if issues := validateDraft(&d, ev); len(issues) == 0 {
			t.Fatal("want html issue")
		}
	})

	t.Run("poll options", func(t *testing.T) {
		d := validDraft(t)
		d.PrePoll.Options = []string{"A", "A", "B"}
		if issues := validateDraft(&d, ev); len(issues) == 0 {
			t.Fatal("want poll issue")
		}
	})
}
