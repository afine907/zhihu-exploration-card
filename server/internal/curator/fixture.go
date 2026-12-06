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
	var d cardDraft
	d.Title = title
	d.ShortTitle = clip(req.Topic, 12)
	d.Discipline = "认知科学"
	d.SubTopic = "机制与证据"
	d.Grade = "consensus"
	d.GradeRationale = "多份社区来源方向一致，但缺少独立实验复核，因此标为共识而非实证。"
	d.Summary = clip("围绕「"+req.Topic+"」的多份回答指向同一机制，但适用边界仍需谨慎。", 100)
	d.ReadingMinutes = 3
	d.Lead = clip("这个问题在知乎上被反复讨论，但多数回答停在结论，没有解释机制。本文把几份高赞回答里的证据拆开来看。", 120)
	d.Mechanism.Title = "核心机制：证据如何支持结论"
	d.Mechanism.Body = "回答中的实验与观察来自不同场景，方向一致但样本有限；把机制拆成可检验的步骤后，结论的适用范围就清楚了。"
	d.Conclusions = []conclusionDraft{
		{Grade: "consensus", Text: "多份独立来源指向同一机制。"},
		{Grade: "contested", Text: "机制在不同场景下的强度仍有分歧。"},
	}
	d.Poll.Question = "读前先猜：这类结论最需要补充什么证据？"
	d.Poll.Options = []string{"更大样本的重复实验", "更多个人经验", "更长的论证"}
	d.Poll.CorrectIndex = 0
	d.Poll.ResultBody = "重复实验与可检验的机制，比更多的个人叙述更能推进结论。"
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
