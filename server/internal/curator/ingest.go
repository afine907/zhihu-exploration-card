package curator

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

var pollKeys = []string{"low", "optimal", "high"}

// toGenCard 把 Agent 的语义输出翻译成可入库的卡片：
// 引用由证据回填，block 由服务端生成，模型不触碰渲染契约。
func toGenCard(d *cardDraft, evidence map[int64]store.Evidence, runID int64, verifiedAt time.Time) store.GenCard {
	sources := buildSources(d.SourceIDs, evidence)
	urls := make([]string, 0, len(sources))
	for _, s := range sources {
		urls = append(urls, s.URL)
	}

	blocks := v1Blocks(d)
	lead := strings.TrimSpace(d.Lead)
	if len(d.Stages) == 3 {
		blocks = v2Blocks(d)
		lead = strings.TrimSpace(d.Hook)
	}

	return store.GenCard{
		Status:         domain.CardApproved,
		Grade:          domain.Grade(d.Grade),
		Discipline:     strings.TrimSpace(d.Discipline),
		SubTopic:       strings.TrimSpace(d.SubTopic),
		Title:          strings.TrimSpace(d.Title),
		Summary:        strings.TrimSpace(d.Summary),
		Lead:           lead,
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

func v1Blocks(d *cardDraft) []store.Block {
	b := blockBuilder{}
	b.add("lead", "", map[string]string{"text": d.Lead})
	b.add("mechanism_card", "", map[string]string{"title": d.Mechanism.Title, "body": d.Mechanism.Body})
	for _, c := range d.Conclusions {
		b.add("conclusion", c.Grade, map[string]string{"text": c.Text})
	}
	b.add("inline_poll", "", pollPayload(d.Poll.Question, d.Poll.Options, d.Poll.CorrectIndex, d.Poll.ResultBody))
	return b.blocks
}

func v2Blocks(d *cardDraft) []store.Block {
	b := blockBuilder{}
	b.add("editorial", "", domain.Editorial{
		Hook:       strings.TrimSpace(d.Hook),
		ShortTitle: strings.TrimSpace(d.ShortTitle),
		Eyebrow:    strings.TrimSpace(d.Eyebrow),
		Cover:      "",
		CoverAlt:   strings.TrimSpace(d.Title) + " · 文字版",
		Issue:      strings.TrimSpace(d.Issue),
		ImageNote:  strings.TrimSpace(d.ImageNote),
	})
	b.add("inline_poll", "", map[string]any{
		"eyebrow":    "阅读前，先猜一次",
		"question":   strings.TrimSpace(d.PrePoll.Question),
		"options":    pollOptions(d.PrePoll.Options),
		"correctKey": pollKey(d.PrePoll.CorrectIndex),
		"resultBody": strings.TrimSpace(d.PrePoll.ResultBody),
	})
	for _, stage := range d.Stages {
		b.add("story_stage", "", map[string]string{
			"title": strings.TrimSpace(stage.Title),
			"text":  strings.TrimSpace(stage.Text),
		})
	}
	b.add("conclusion", "", map[string]string{"text": strings.TrimSpace(d.Takeaway)})
	b.add("inline_poll", "", map[string]any{
		"position":   "end",
		"eyebrow":    "再想一步，把发现用起来",
		"question":   strings.TrimSpace(d.PostPoll.Question),
		"options":    pollOptions(d.PostPoll.Options),
		"correctKey": pollKey(d.PostPoll.CorrectIndex),
		"resultBody": strings.TrimSpace(d.PostPoll.Explanation),
	})
	return b.blocks
}

type blockBuilder struct {
	blocks []store.Block
	seq    int16
}

func (b *blockBuilder) add(typ, grade string, payload any) {
	b.seq++
	raw, _ := json.Marshal(payload)
	b.blocks = append(b.blocks, store.Block{Seq: b.seq, Type: typ, Grade: grade, Payload: raw})
}

func pollPayload(question string, options []string, correct int, result string) map[string]any {
	return map[string]any{
		"eyebrow":    "阅读前，先猜一次",
		"question":   strings.TrimSpace(question),
		"options":    pollOptions(options),
		"correctKey": pollKey(correct),
		"resultBody": strings.TrimSpace(result),
	}
}

func pollOptions(options []string) []map[string]string {
	out := make([]map[string]string, 0, len(options))
	for i, label := range options {
		key := pollKeys[0]
		if i < len(pollKeys) {
			key = pollKeys[i]
		}
		out = append(out, map[string]string{"key": key, "label": strings.TrimSpace(label)})
	}
	return out
}

func pollKey(correct int) string {
	if correct < 0 || correct >= len(pollKeys) {
		return pollKeys[0]
	}
	return pollKeys[correct]
}

func buildSources(ids []int64, evidence map[int64]store.Evidence) []store.Source {
	sources := make([]store.Source, 0, len(ids))
	for _, id := range ids {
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
		sources = append(sources, store.Source{Seq: int16(len(sources) + 1), Citation: citation, URL: ev.URL})
	}
	return sources
}

// resolveSourceURLs 允许 agent 用 sourceUrls 写卡：入库前按 URL 精确匹配证据 id。
// 这样 drafts.json 不需要提前知道数据库 id。
func resolveSourceURLs(d *cardDraft, ev []store.Evidence) {
	if len(d.SourceIDs) > 0 || len(d.SourceURLs) == 0 {
		return
	}
	byURL := make(map[string]int64, len(ev)*2)
	for _, e := range ev {
		byURL[strings.TrimSpace(e.URL)] = e.ID
		byURL[normalizeURL(e.URL)] = e.ID
	}
	seen := map[int64]bool{}
	for _, u := range d.SourceURLs {
		u = strings.TrimSpace(u)
		id, ok := byURL[u]
		if !ok {
			id, ok = byURL[normalizeURL(u)]
		}
		if ok && !seen[id] {
			seen[id] = true
			d.SourceIDs = append(d.SourceIDs, id)
		}
	}
}

// normalizeURL 忽略 query/hash 与末尾斜杠，兼容模型回填时丢掉 utm 参数的情况。
func normalizeURL(raw string) string {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), "&amp;", "&")
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	raw = strings.TrimRight(raw, "/")
	u, err := url.Parse(raw)
	if err != nil {
		return strings.ToLower(raw)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	return u.String()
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
