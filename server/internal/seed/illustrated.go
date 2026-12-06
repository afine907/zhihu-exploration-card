package seed

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

//go:embed illustrated.json
var illustratedJSON []byte

type storySpec struct {
	Reflection struct {
		Question    string   `json:"question"`
		Options     []string `json:"options"`
		Answer      int      `json:"answer"`
		Explanation string   `json:"explanation"`
	} `json:"reflection"`
	CardNo    int32            `json:"cardNo"`
	Grade     domain.Grade     `json:"grade"`
	Title     string           `json:"title"`
	Summary   string           `json:"summary"`
	Category  string           `json:"category"`
	Editorial domain.Editorial `json:"editorial"`
	Options   []string         `json:"options"`
	Answer    int              `json:"answer"`
	Stages    []struct {
		Title string `json:"title"`
		Text  string `json:"text"`
		Image string `json:"image"`
		Alt   string `json:"alt"`
	} `json:"stages"`
	Sources []struct {
		Citation string `json:"citation"`
		URL      string `json:"url"`
	} `json:"sources"`
}

// LoadIllustrated 用独立卡号装载 15 张插画专题 + 5 张原演示卡，保持每日 20 张。
// 已有日期的编排不会被覆盖；必须由开发者明确启用 illustrated 内容集。
func LoadIllustrated(ctx context.Context, repo store.Seeder, bizDate string) error {
	var stories []storySpec
	if err := json.Unmarshal(illustratedJSON, &stories); err != nil {
		return err
	}
	if len(stories) != 15 {
		return fmt.Errorf("插画专题应为 15 张")
	}
	expected := make([]int32, 0, 20)
	for _, spec := range stories {
		expected = append(expected, spec.CardNo)
	}
	for _, spec := range todayPool[:5] {
		expected = append(expected, spec.No)
	}
	pool, err := repo.DailyPool(ctx, bizDate)
	if err != nil {
		return err
	}
	for i, entry := range pool {
		card, err := repo.GetCardByID(ctx, entry.CardID)
		if err != nil {
			return err
		}
		if i >= len(expected) || int(entry.Seq) != i+1 || card.CardNo != expected[i] {
			return fmt.Errorf("%s 已有其他编排，未覆盖；请使用新的测试数据库或未编排日期", bizDate)
		}
	}
	for i, spec := range stories {
		if len(spec.Options) != 3 || spec.Answer < 0 || spec.Answer >= 3 || len(spec.Stages) != 3 {
			return fmt.Errorf("插画卡 %d 格式不正确", spec.CardNo)
		}
		card, err := repo.GetCard(ctx, spec.CardNo)
		var id int64
		if err == nil {
			id = card.ID
		} else if err == domain.ErrCardNotFound {
			id, err = insertStory(repo, spec)
			if err != nil {
				return err
			}
		} else {
			return err
		}
		pooled, err := repo.IsCardPooled(ctx, id)
		if err != nil {
			return err
		}
		if !pooled {
			if err := repo.PutPoolEntry(ctx, bizDate, int16(i+1), id, 1); err != nil {
				return err
			}
		}
	}
	for i, spec := range todayPool[:5] {
		id, err := ensureCard(ctx, repo, spec, domain.CardApproved)
		if err != nil {
			return err
		}
		pooled, err := repo.IsCardPooled(ctx, id)
		if err != nil {
			return err
		}
		if !pooled {
			if err := repo.PutPoolEntry(ctx, bizDate, int16(i+16), id, 1); err != nil {
				return err
			}
		}
	}
	_, err = repo.PublishPool(ctx, bizDate)
	return err
}

func insertStory(repo store.Seeder, spec storySpec) (int64, error) {
	id, err := repo.SeedCard(store.SeedCard{CardNo: spec.CardNo, Status: domain.CardApproved,
		Grade: spec.Grade, Title: spec.Title, Summary: spec.Summary, Discipline: spec.Category,
		ReadingMinutes: 2, Verifier: "内容稿整理", SourceCount: int16(len(spec.Sources))})
	if err != nil {
		return 0, err
	}
	if err := repo.SetCardMeta(spec.CardNo, "看山知识小刊", "据所列来源整理；插画为机制演绎，具体适用边界见正文。"); err != nil {
		return 0, err
	}
	seq := int16(0)
	add := func(typ string, payload any) error {
		seq++
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		_, err = repo.SeedBlock(id, seq, typ, "", string(raw))
		return err
	}
	if err := add("editorial", spec.Editorial); err != nil {
		return 0, err
	}
	keys := []string{"low", "optimal", "high"}
	options := make([]map[string]string, 0, 3)
	for i, label := range spec.Options {
		options = append(options, map[string]string{"key": keys[i], "label": label})
	}
	if err := add("inline_poll", map[string]any{"eyebrow": "阅读前，先猜一次", "question": spec.Title,
		"options": options, "correctKey": keys[spec.Answer], "resultTitle": "沿着故事找答案", "resultBody": spec.Summary}); err != nil {
		return 0, err
	}
	for _, stage := range spec.Stages {
		if err := add("illustration", map[string]string{"title": stage.Title, "text": stage.Text, "src": stage.Image, "alt": stage.Alt}); err != nil {
			return 0, err
		}
	}
	if err := add("conclusion", map[string]string{"text": spec.Summary}); err != nil {
		return 0, err
	}
	if spec.Reflection.Question != "" {
		if len(spec.Reflection.Options) != 3 || spec.Reflection.Answer < 0 || spec.Reflection.Answer > 2 {
			return 0, fmt.Errorf("延伸题格式不正确: %d", spec.CardNo)
		}
		choices := make([]map[string]string, 0, 3)
		for i, label := range spec.Reflection.Options {
			choices = append(choices, map[string]string{"key": keys[i], "label": label})
		}
		if err := add("inline_poll", map[string]any{"position": "end", "eyebrow": "再想一步，把发现用起来", "question": spec.Reflection.Question, "options": choices, "correctKey": keys[spec.Reflection.Answer], "resultBody": spec.Reflection.Explanation}); err != nil {
			return 0, err
		}
	}
	for i, src := range spec.Sources {
		if err := repo.SeedSource(id, int16(i+1), src.Citation, src.URL, false); err != nil {
			return 0, err
		}
	}
	return id, nil
}
