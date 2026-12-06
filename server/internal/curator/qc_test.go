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
		d.Conclusions = []conclusionDraft{{Grade: "consensus", Text: "多份来源支持这一结论"}, {Grade: "consensus", Text: "机制在多数场景成立"}}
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

	t.Run("conclusion stronger than card", func(t *testing.T) {
		d := validDraft(t)
		d.Grade = "contested"
		d.Conclusions = []conclusionDraft{{Grade: "verified", Text: "多份来源支持强结论"}, {Grade: "verified", Text: "机制在多数场景成立"}}
		if issues := validateDraft(&d, ev); len(issues) == 0 {
			t.Fatal("want grade consistency issue")
		}
	})

	t.Run("html rejected", func(t *testing.T) {
		d := validDraft(t)
		d.Lead = "正常的导语" + strings.Repeat("这是填充", 8) + "<script>alert(1)</script>"
		if issues := validateDraft(&d, ev); len(issues) == 0 {
			t.Fatal("want html issue")
		}
	})

	t.Run("poll options", func(t *testing.T) {
		d := validDraft(t)
		d.Poll.Options = []string{"A", "A", "B"}
		if issues := validateDraft(&d, ev); len(issues) == 0 {
			t.Fatal("want poll issue")
		}
	})
}
