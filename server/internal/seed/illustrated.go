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
	// PresetCardCount 是预置内容总数：NO.101–115（刊号 01–15）、
	// NO.081–095（刊号 16–30）与 NO.201–230（刊号 31–60）。
	PresetCardCount = 60
	presetCardCount = PresetCardCount
	// 补充卡号区间：这些卡由内容稿整卡写入，已存在时允许补齐缺失区块。
	supplementalMinNo int32 = 81
	supplementalMaxNo int32 = 95
	// 第二批补充卡号区间（刊号 31–60）。
	supplemental2MinNo int32 = 201
	supplemental2MaxNo int32 = 230
	// legacyPresetMinNo/MaxNo 旧版默认内容卡号区间：
	// NO.039–041 历史卡 + NO.042–061 每日池。只清这一段，绝不碰 101–115 与编排生成的卡。
	legacyPresetMinNo int32 = 39
	legacyPresetMaxNo int32 = 61
)

// isSupplemental 判断卡号是否属于「由内容稿整卡写入」的补充区间。
// 这些卡在库中已存在时允许补齐缺失区块，旧卡（101–115）则只补英文与池条目。
func isSupplemental(no int32) bool {
	return (no >= supplementalMinNo && no <= supplementalMaxNo) ||
		(no >= supplemental2MinNo && no <= supplemental2MaxNo)
}

type storySpec struct {
	Reflection struct {
		Question    string   `json:"question"`
		Options     []string `json:"options"`
		Answer      int      `json:"answer"`
		Explanation string   `json:"explanation"`
	} `json:"reflection"`
	CardNo   int32        `json:"cardNo"`
	Grade    domain.Grade `json:"grade"`
	Title    string       `json:"title"`
	Summary  string       `json:"summary"`
	Category string       `json:"category"`
	// Question 是文初猜题的问句；早期内容稿缺省时回落到 title。
	Question  string                       `json:"question"`
	Editorial domain.Editorial             `json:"editorial"`
	English   *domain.EditorialTranslation `json:"english"`
	Options   []string                     `json:"options"`
	Answer    int                          `json:"answer"`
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

// Load 装载默认预置内容（NO.101–115、NO.081–095 与 NO.201–230，共 60 张）。
//
// 启动时先下线旧版预置卡（NO.039–061）及其抽卡/阅读/收藏/投票/评论记录；
// 用户、登录会话与知乎绑定保留。随后补齐预置卡并扩充当前预置池。
// 已存在的卡不会覆盖正文（避免误改人工校对过的内容），只补池条目。
func Load(ctx context.Context, repo store.Seeder, bizDate string) error {
	var stories []storySpec
	if err := json.Unmarshal(illustratedJSON, &stories); err != nil {
		return err
	}
	if len(stories) != presetCardCount {
		return fmt.Errorf("预置内容应为 %d 张，实际 %d 张", presetCardCount, len(stories))
	}
	for _, spec := range stories {
		if len(spec.Options) != 3 || spec.Answer < 0 || spec.Answer >= 3 || len(spec.Stages) != 3 {
			return fmt.Errorf("插画卡 %d 格式不正确", spec.CardNo)
		}
		if !isSupplemental(spec.CardNo) {
			continue
		}
		card, err := repo.GetCard(ctx, spec.CardNo)
		if err == domain.ErrCardNotFound {
			continue
		}
		if err != nil {
			return err
		}
		if card.Title != spec.Title {
			return fmt.Errorf("新预置卡号 %d 已被占用", spec.CardNo)
		}
		blocks, err := repo.CardBlocks(ctx, card.ID)
		if err != nil {
			return err
		}
		for _, block := range blocks {
			if block.Seq == 1 {
				var editorial domain.Editorial
				if block.Type != "editorial" || json.Unmarshal(block.Payload, &editorial) != nil || editorial.Issue != spec.Editorial.Issue {
					return fmt.Errorf("新预置卡号 %d 的刊号与资源不匹配", spec.CardNo)
				}
			}
		}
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
	poolDate := bizDate
	if len(pool) > 0 {
		poolDate = pool[0].BizDate
	}
	// 仅扩充与预置顺序一致的现有前缀。其他当期编排仍由原流程管理。
	curatorOwned := false
	for i, entry := range pool {
		card, err := repo.GetCardByID(ctx, entry.CardID)
		if err != nil {
			return err
		}
		if entry.Priority == 1 || i >= len(expected) || int(entry.Seq) != i+1 || card.CardNo != expected[i] {
			curatorOwned = true
			break
		}
	}
	if curatorOwned {
		log.Printf("seed: %s 已有 curator 编排，跳过预置池写入", bizDate)
	}
	for i, spec := range stories {
		card, err := repo.GetCard(ctx, spec.CardNo)
		var id int64
		status := domain.CardApproved
		supplemental := isSupplemental(spec.CardNo)
		if err == nil {
			id = card.ID
			status = card.Status
			if supplemental {
				if err := writeStory(ctx, repo, id, spec); err != nil {
					return err
				}
			}
		} else if err == domain.ErrCardNotFound {
			id, err = insertStory(repo, spec)
			if err != nil {
				return err
			}
		} else {
			return err
		}
		if err := backfillEnglish(ctx, repo, id, spec.English); err != nil {
			return err
		}
		if curatorOwned {
			if supplemental && status == domain.CardApproved {
				if err := repo.SetCardStatus(ctx, id, domain.CardPublished); err != nil {
					return err
				}
			}
			continue
		}
		if i < len(pool) {
			continue
		}
		err = repo.PutPoolEntry(ctx, poolDate, int16(i+1), id, 1)
		if err != nil && err != store.ErrDuplicatePoolSeq {
			return err
		}
	}
	if curatorOwned {
		return nil
	}
	if _, err = repo.PublishPool(ctx, poolDate); err != nil {
		return err
	}
	updated, err := repo.DailyPool(ctx, poolDate)
	if err != nil {
		return err
	}
	if len(updated) != len(stories) {
		return fmt.Errorf("预置池应有 %d 张，实际 %d 张", len(stories), len(updated))
	}
	for i, entry := range updated {
		card, err := repo.GetCardByID(ctx, entry.CardID)
		if err != nil {
			return err
		}
		if entry.Seq != int16(i+1) || card.CardNo != stories[i].CardNo {
			return fmt.Errorf("预置池在位置 %d 存在其他编排", i+1)
		}
	}
	return nil
}

func backfillEnglish(ctx context.Context, repo store.Seeder, id int64, english *domain.EditorialTranslation) error {
	if english == nil {
		return fmt.Errorf("预置卡 %d 缺少英文正文", id)
	}
	blocks, err := repo.CardBlocks(ctx, id)
	if err != nil {
		return err
	}
	const translationSeq int16 = 90
	for _, block := range blocks {
		if block.Type == "editorial_en" {
			return nil
		}
		if block.Seq == translationSeq {
			return fmt.Errorf("卡片 %d 的英文正文位置已被占用", id)
		}
	}
	raw, err := json.Marshal(english)
	if err != nil {
		return err
	}
	_, err = repo.SeedBlock(id, translationSeq, "editorial_en", "", string(raw))
	return err
}

func insertStory(repo store.Seeder, spec storySpec) (int64, error) {
	id, err := repo.SeedCard(store.SeedCard{CardNo: spec.CardNo, Status: domain.CardApproved,
		Grade: spec.Grade, Title: spec.Title, Summary: spec.Summary, Discipline: spec.Category,
		ReadingMinutes: 2, Verifier: "内容稿整理", SourceCount: int16(len(spec.Sources))})
	if err != nil {
		return 0, err
	}
	if err := writeStory(context.Background(), repo, id, spec); err != nil {
		return 0, err
	}
	return id, nil
}

// 只补写缺失的区块和来源，保留运营修改过的同一预置卡内容。
func writeStory(ctx context.Context, repo store.Seeder, id int64, spec storySpec) error {
	blocks, err := repo.CardBlocks(ctx, id)
	if err != nil {
		return err
	}
	sources, err := repo.CardSources(ctx, id)
	if err != nil {
		return err
	}
	if len(blocks) == 0 {
		if err := repo.SetCardMeta(spec.CardNo, "看山知识小刊", "据所列来源整理；插画为机制演绎，具体适用边界见正文。"); err != nil {
			return err
		}
	}
	blocksBySeq := make(map[int16]domain.Block, len(blocks))
	for _, block := range blocks {
		blocksBySeq[block.Seq] = block
	}
	sourcesBySeq := make(map[int16]bool, len(sources))
	for _, source := range sources {
		sourcesBySeq[source.Seq] = true
	}
	seq := int16(0)
	add := func(typ string, payload any) error {
		seq++
		if _, exists := blocksBySeq[seq]; exists {
			return nil
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		_, err = repo.SeedBlock(id, seq, typ, "", string(raw))
		return err
	}
	if err := add("editorial", spec.Editorial); err != nil {
		return err
	}
	keys := []string{"low", "optimal", "high"}
	options := make([]map[string]string, 0, 3)
	for i, label := range spec.Options {
		options = append(options, map[string]string{"key": keys[i], "label": label})
	}
	// 新版内容稿带有独立的猜题问句；早期内容稿没有，回落到标题。
	pollQuestion := spec.Question
	if pollQuestion == "" {
		pollQuestion = spec.Title
	}
	if err := add("inline_poll", map[string]any{"eyebrow": "阅读前，先猜一次", "question": pollQuestion,
		"options": options, "correctKey": keys[spec.Answer], "resultTitle": "沿着故事找答案", "resultBody": spec.Summary}); err != nil {
		return err
	}
	for _, stage := range spec.Stages {
		if err := add("illustration", map[string]string{"title": stage.Title, "text": stage.Text, "src": stage.Image, "alt": stage.Alt}); err != nil {
			return err
		}
	}
	if err := add("conclusion", map[string]string{"text": spec.Summary}); err != nil {
		return err
	}
	if spec.Reflection.Question != "" {
		if len(spec.Reflection.Options) != 3 || spec.Reflection.Answer < 0 || spec.Reflection.Answer > 2 {
			return fmt.Errorf("延伸题格式不正确: %d", spec.CardNo)
		}
		choices := make([]map[string]string, 0, 3)
		for i, label := range spec.Reflection.Options {
			choices = append(choices, map[string]string{"key": keys[i], "label": label})
		}
		if err := add("inline_poll", map[string]any{"position": "end", "eyebrow": "再想一步，把发现用起来", "question": spec.Reflection.Question, "options": choices, "correctKey": keys[spec.Reflection.Answer], "resultBody": spec.Reflection.Explanation}); err != nil {
			return err
		}
	}
	for i, src := range spec.Sources {
		sourceSeq := int16(i + 1)
		if sourcesBySeq[sourceSeq] {
			continue
		}
		if err := repo.SeedSource(id, sourceSeq, src.Citation, src.URL, false); err != nil {
			return err
		}
	}
	return nil
}
