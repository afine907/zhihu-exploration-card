package curator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	"github.com/afine907/zhihu-exploration-card/server/internal/zhihucli"
)

// fixtureSource 生成确定性的假知乎数据，供 -fixture 模式验证全链路。
type fixtureSource struct {
	// seed 让不同目标日生成不同的 URL，避免 fixture 重跑被 content_hash 去重。
	seed string
}

func (f fixtureSource) Hot(ctx context.Context, limit int) ([]zhihucli.Item, error) {
	items := make([]zhihucli.Item, 0, limit)
	for i := 0; i < limit; i++ {
		q := fallbackQueries[i%len(fallbackQueries)]
		if i >= len(fallbackQueries) {
			q = fmt.Sprintf("%s（第 %d 题）", q, i/len(fallbackQueries)+1)
		}
		items = append(items, zhihucli.Item{Title: q})
	}
	return items, nil
}

func (f fixtureSource) SearchZhihu(ctx context.Context, query string, count int) ([]zhihucli.Item, error) {
	h := shortHash(query)
	items := []zhihucli.Item{
		{
			Title:       clip(query, 30) + "：一个高赞回答",
			URL:         "https://www.zhihu.com/question/" + h + "/answer/1?d=" + f.seed,
			Author:      "答主甲",
			ContentText: "这份回答讨论机制、可重复的实验结果，以及结论成立的条件和边界。",
		},
		{
			Title:       clip(query, 30) + "：专栏整理",
			URL:         "https://zhuanlan.zhihu.com/p/" + h + "?d=" + f.seed,
			Author:      "专栏作者乙",
			ContentText: "第二份社区来源，补充了反例、样本限制与不同解释。",
		},
	}
	if count < len(items) {
		items = items[:count]
	}
	return items, nil
}

func (f fixtureSource) SearchGlobal(ctx context.Context, query string, count int) ([]zhihucli.Item, error) {
	return []zhihucli.Item{{
		Title:       "External literature on " + clip(query, 20),
		URL:         "https://example.org/paper/" + shortHash(query) + "?d=" + f.seed,
		Author:      "Researcher",
		ContentText: "An external abstract used by fixture mode to satisfy source diversity.",
	}}, nil
}

func (f fixtureSource) QuestionAnswers(ctx context.Context, questionURL string, limit int) ([]zhihucli.Item, error) {
	return []zhihucli.Item{{
		Title:       "回答摘要",
		URL:         questionURL + "/answer/fixture",
		Author:      "答主丙",
		ContentText: "补充一份回答摘要，用于 fixture 验证问答检索路径。",
	}}, nil
}

func (fixtureSource) Quota(ctx context.Context) ([]zhihucli.Quota, error) {
	return []zhihucli.Quota{{APIID: "zhihu_search", Remaining: 1000}}, nil
}

// fixtureGenerator 返回结构合法的固定卡片，字段随议题变化。
type fixtureGenerator struct{}

func (fixtureGenerator) Generate(ctx context.Context, req GenerateRequest) (cardDraft, error) {
	if len(req.Evidence) < 2 {
		return cardDraft{}, fmt.Errorf("fixture: need 2 evidence, got %d", len(req.Evidence))
	}
	title := clip(req.Topic, 38)
	if runeLen(title) < 6 {
		title = title + "：一个待解释的现象"
	}
	issue := req.Issue
	if issue == "" {
		issue = "2026.12.09"
	}
	var d cardDraft
	d.Title = title
	d.ShortTitle = "先把问题\n放进场景"
	d.Eyebrow = "卡思知识小刊 · " + issue
	d.Issue = issue
	d.Hook = clip("同样一个现象，换一个条件就会得到不同的结果。先别急着记结论，把场景拆开看。", 58)
	d.Discipline = "认知科学"
	d.SubTopic = "机制与证据"
	d.Grade = "consensus"
	d.GradeRationale = "多份社区来源方向一致，但缺少独立实验复核，因此标为共识而非实证。"
	d.Summary = clip("围绕「"+req.Topic+"」的多份讨论指向同一机制，但适用边界仍需谨慎。", 48)
	d.ReadingMinutes = 2
	d.Stages = []stageDraft{
		{Title: "先把问题放进场景", Text: "先把这个现象放回具体场景：同样的问题在不同条件下会得到不同结果，单看结论很容易忽略前提，也容易把偶然当成规律。"},
		{Title: "机制发生在哪一步", Text: "机制通常发生在两三个环节之间：输入条件改变，中间过程随之变化，最后才表现为我们看到的差异，而不是单一原因直接决定结果。"},
		{Title: "边界比结论更重要", Text: "但这套解释仍有边界：样本、测量方式与适用场景都会影响结论，换成另一个群体时结果可能不同，需要重新复核。"},
	}
	d.Takeaway = "真正值得记住的不是结论本身，而是它成立的条件。"
	d.PrePoll = reflectionDraft{
		Question:     title,
		Options:      []string{"更大样本的重复实验", "更多个人经验", "更长的论证"},
		CorrectIndex: 0,
		ResultBody:   "重复实验与可检验的机制，比更多的个人叙述更能推进结论。",
	}
	d.PostPoll = reflectionDraft{
		Question:     "换一个群体后，最该先检查什么？",
		Options:      []string{"结论是否仍然成立", "作者是否更有名", "文字是否更长"},
		CorrectIndex: 0,
		Explanation:  "适用边界变了，先复核结论是否仍然成立，再谈推广。",
	}
	d.ImageNote = "本文为文字版，无插图；机制为文字演绎，具体边界见正文。"
	d.SourceIDs = []int64{req.Evidence[0].ID, req.Evidence[1].ID}
	return d, nil
}

// fixtureTopics 为 dry-run 构造带 id 的证据，不依赖数据库。
func fixtureTopics(n int) ([]topic, error) {
	out := make([]topic, 0, n)
	for i := 0; i < n; i++ {
		q := fallbackQueries[i%len(fallbackQueries)]
		if i >= len(fallbackQueries) {
			q = fmt.Sprintf("%s（第 %d 题）", q, i/len(fallbackQueries)+1)
		}
		base := int64(i*10 + 1)
		ev := []store.Evidence{
			{ID: base, Title: q + "：回答", URL: "https://www.zhihu.com/question/" + shortHash(q) + "/answer/1", Author: "答主", ContentText: "回答摘要，讨论机制与证据。"},
			{ID: base + 1, Title: q + "：专栏", URL: "https://zhuanlan.zhihu.com/p/" + shortHash(q), Author: "作者", ContentText: "第二份社区来源。"},
			{ID: base + 2, Title: "External", URL: "https://example.org/paper/" + shortHash(q), Author: "R", ContentText: "外部来源摘要。"},
		}
		out = append(out, topic{Query: q, Evidence: ev})
	}
	return out, nil
}

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(s)))
	return hex.EncodeToString(sum[:6])
}
