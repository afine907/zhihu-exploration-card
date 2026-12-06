package curator

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// toGenCard 把 Agent 的语义输出翻译成可入库的卡片：
// 引用由证据回填，block 由服务端生成，模型不触碰渲染契约。
func toGenCard(d *cardDraft, evidence map[int64]store.Evidence, runID int64, verifiedAt time.Time) store.GenCard {
	blocks := make([]store.Block, 0, 4+len(d.Conclusions))
	seq := int16(1)
	add := func(typ, grade string, payload any) {
		raw, _ := json.Marshal(payload)
		blocks = append(blocks, store.Block{Seq: seq, Type: typ, Grade: grade, Payload: raw})
		seq++
	}
	add("lead", "", map[string]string{"text": d.Lead})
	add("mechanism_card", "", map[string]string{"title": d.Mechanism.Title, "body": d.Mechanism.Body})
	for _, c := range d.Conclusions {
		add("conclusion", c.Grade, map[string]string{"text": c.Text})
	}
	keys := []string{"low", "optimal", "high"}
	options := make([]map[string]string, 0, 3)
	for i, label := range d.Poll.Options {
		key := keys[0]
		if i < len(keys) {
			key = keys[i]
		}
		options = append(options, map[string]string{"key": key, "label": strings.TrimSpace(label)})
	}
	correct := "low"
	if d.Poll.CorrectIndex >= 0 && d.Poll.CorrectIndex < len(keys) {
		correct = keys[d.Poll.CorrectIndex]
	}
	add("inline_poll", "", map[string]any{
		"eyebrow":    "阅读前，先猜一次",
		"question":   strings.TrimSpace(d.Poll.Question),
		"options":    options,
		"correctKey": correct,
		"resultBody": strings.TrimSpace(d.Poll.ResultBody),
	})

	sources := make([]store.Source, 0, len(d.SourceIDs))
	for i, id := range d.SourceIDs {
		ev, ok := evidence[id]
		if !ok {
			continue
		}
		citation := strings.TrimSpace(ev.Title)
		if ev.Author != "" {
			if citation != "" {
				citation += " — "
			}
			citation += ev.Author
		}
		if citation == "" {
			citation = ev.URL
		}
		sources = append(sources, store.Source{Seq: int16(i + 1), Citation: citation, URL: ev.URL})
	}

	urls := make([]string, 0, len(sources))
	for _, s := range sources {
		urls = append(urls, s.URL)
	}
	return store.GenCard{
		Status:         domain.CardApproved,
		Grade:          domain.Grade(d.Grade),
		Discipline:     strings.TrimSpace(d.Discipline),
		SubTopic:       strings.TrimSpace(d.SubTopic),
		Title:          strings.TrimSpace(d.Title),
		Summary:        strings.TrimSpace(d.Summary),
		Lead:           strings.TrimSpace(d.Lead),
		ReadingMinutes: int16(d.ReadingMinutes),
		Verifier:       "卡思",
		VerifiedAt:     verifiedAt,
		Rationale:      strings.TrimSpace(d.GradeRationale),
		SourceCount:    int16(len(sources)),
		Origin:         "agent",
		RunID:          runID,
		ContentHash:    contentHash(d.Title, urls),
		Blocks:         blocks,
		Sources:        sources,
		EvidenceIDs:    d.SourceIDs,
	}
}

// resolveSourceURLs 允许 agent 用 sourceUrls 写卡：入库前按 URL 精确匹配证据 id。
// 这样 drafts.json 不需要提前知道数据库 id。
func resolveSourceURLs(d *cardDraft, ev []store.Evidence) {
	if len(d.SourceIDs) > 0 || len(d.SourceURLs) == 0 {
		return
	}
	byURL := make(map[string]int64, len(ev))
	for _, e := range ev {
		byURL[strings.TrimSpace(e.URL)] = e.ID
	}
	seen := map[int64]bool{}
	for _, u := range d.SourceURLs {
		if id, ok := byURL[strings.TrimSpace(u)]; ok && !seen[id] {
			seen[id] = true
			d.SourceIDs = append(d.SourceIDs, id)
		}
	}
}

// sourceURLs 返回 draft 引用的 URL，用于去重与 hash。
func sourceURLs(ids []int64, evidence map[int64]store.Evidence) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if ev, ok := evidence[id]; ok {
			out = append(out, ev.URL)
		}
	}
	return out
}
