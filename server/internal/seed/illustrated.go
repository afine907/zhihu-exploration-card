package seed

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

//go:embed illustrated.json
var illustratedJSON []byte

const (
	// presetCardCount 默认预置内容固定 15 张插画卡（NO.101–115）。
	presetCardCount = 15
	// legacyPresetMinNo/MaxNo 旧版默认内容卡号区间：
	// NO.039–041 历史卡 + NO.042–061 每日池。只清这一段，绝不碰 101–115 与编排生成的卡。
	legacyPresetMinNo int32 = 39
	legacyPresetMaxNo int32 = 61
)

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

// Load 装载默认预置内容：15 张插画卡（NO.101–115）。
//
// 启动时先下线旧版预置卡（NO.039–061）及其抽卡/阅读/收藏/投票/评论记录；
// 用户、登录会话与知乎绑定保留。随后逐卡幂等补齐 15 张卡、写入当日池并发布。
// 已存在的卡不会覆盖正文（避免误改人工校对过的内容），只补池条目。
func Load(ctx context.Context, repo store.Seeder, bizDate string) error {
	var stories []storySpec
	if err := json.Unmarshal(illustratedJSON, &stories); err != nil {
		return err
	}
	if len(stories) != presetCardCount {
		return fmt.Errorf("预置内容应为 %d 张，实际 %d 张", presetCardCount, len(stories))
	}

	pruned, err := repo.PruneLegacyPreset(ctx, legacyPresetMinNo, legacyPresetMaxNo)
	if err != nil {
		return fmt.Errorf("prune legacy preset: %w", err)
	}
	if pruned.Cards > 0 {
		log.Printf("seed: 已下线旧版预置内容 cards=%d draws=%d reads=%d collections=%d polls=%d comments=%d",
			pruned.Cards, pruned.Draws, pruned.Reads, pruned.Collections, pruned.Polls, pruned.Comments)
	}

	expected := make([]int32, 0, presetCardCount)
	for _, spec := range stories {
		expected = append(expected, spec.CardNo)
	}
	pool, err := repo.DailyPool(ctx, bizDate)
	if err != nil {
		return err
	}
	// curator 编排的池包含 priority=1 的 Agent 卡，seed 不再接管当日编排。
	curatorOwned := false
	for _, entry := range pool {
		if entry.Priority == 1 {
			curatorOwned = true
			break
		}
	}
	// 只校验已有编排与期望一致的前缀，不要求池已满：
	// seed 中断后重启可以补齐剩余条目，而顺序被改过的池仍然拒绝覆盖。
	if !curatorOwned {
		for i, entry := range pool {
			card, err := repo.GetCardByID(ctx, entry.CardID)
			if err != nil {
				return err
			}
			if i >= len(expected) || int(entry.Seq) != i+1 || card.CardNo != expected[i] {
				return fmt.Errorf("%s 已有其他编排，未覆盖；请使用新的测试数据库或未编排日期", bizDate)
			}
		}
	} else {
		log.Printf("seed: %s 已有 curator 编排，跳过预置池写入", bizDate)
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
		if curatorOwned {
			continue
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
	if curatorOwned {
		return nil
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
