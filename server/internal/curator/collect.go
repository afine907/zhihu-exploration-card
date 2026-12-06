package curator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	"github.com/afine907/zhihu-exploration-card/server/internal/zhihucli"
)

var errNoQuota = errors.New("zhihu search quota exhausted")

var fallbackQueries = []string{
	"为什么睡眠不足会影响判断力？",
	"心流状态是怎么产生的？",
	"人类为什么会拖延？",
	"气候变化中的正反馈循环有哪些？",
	"语言的边界会限制思维吗？",
	"为什么专家也会犯错？",
	"记忆是可重建的吗？",
	"为什么有些科学结论后来被推翻？",
	"城市为什么会有热岛效应？",
	"概率直觉为什么常常出错？",
}

// gather 只采集、不写库：读取额度 → 热榜 → 每个议题检索。
// 供 run 的在线模式与 collect 导出模式共用。
func (r *Runner) gather(ctx context.Context) ([]topic, int, error) {
	zhihuLeft, globalLeft, questionLeft := -1, -1, -1
	if quota, err := r.Source.Quota(ctx); err == nil {
		for _, q := range quota {
			switch q.APIID {
			case "zhihu_search":
				zhihuLeft = int(q.Remaining)
			case "global_search":
				globalLeft = int(q.Remaining)
			case "question_discovery":
				questionLeft = int(q.Remaining)
			}
		}
	} else {
		r.logf("collect: quota probe failed, continue without budget: %v", err)
	}

	maxTopics := r.Cfg.Generate
	if zhihuLeft >= 0 && zhihuLeft < maxTopics {
		maxTopics = zhihuLeft
	}
	if maxTopics <= 0 {
		return nil, 0, errNoQuota
	}

	quotaCalls := 0
	queries := make([]string, 0, maxTopics)
	seen := map[string]bool{}
	if hot, err := r.Source.Hot(ctx, maxTopics*2); err != nil {
		r.logf("collect: hot failed, use fallback topics: %v", err)
	} else {
		quotaCalls++
		for _, it := range hot {
			q := strings.TrimSpace(it.Title)
			if q == "" || seen[q] {
				continue
			}
			seen[q] = true
			queries = append(queries, q)
			if len(queries) >= maxTopics {
				break
			}
		}
	}
	for _, q := range fallbackQueries {
		if len(queries) >= maxTopics {
			break
		}
		if !seen[q] {
			seen[q] = true
			queries = append(queries, q)
		}
	}

	var all []store.Evidence
	perTopic := make([][]store.Evidence, len(queries))
	now := r.now()
	for i, q := range queries {
		if zhihuLeft == 0 {
			break
		}
		items, err := r.Source.SearchZhihu(ctx, q, 10)
		quotaCalls++
		if zhihuLeft > 0 {
			zhihuLeft--
		}
		if err != nil {
			r.logf("collect: search zhihu %q failed: %v", q, err)
			continue
		}
		if questionLeft != 0 {
			if qurl := firstQuestionURL(items); qurl != "" {
				if answers, aerr := r.Source.QuestionAnswers(ctx, qurl, 5); aerr == nil {
					items = append(items, answers...)
					quotaCalls++
					if questionLeft > 0 {
						questionLeft--
					}
				} else {
					r.logf("collect: question answers %q failed: %v", qurl, aerr)
				}
			}
		}
		if r.Cfg.Global && globalLeft != 0 {
			if global, gerr := r.Source.SearchGlobal(ctx, q, 5); gerr == nil {
				items = append(items, global...)
				quotaCalls++
				if globalLeft > 0 {
					globalLeft--
				}
			} else {
				r.logf("collect: search global %q failed: %v", q, gerr)
			}
		}
		seenURL := map[string]bool{}
		for _, it := range items {
			if seenURL[it.URL] {
				continue
			}
			seenURL[it.URL] = true
			ev := store.Evidence{
				Provider:    "zhihu",
				Query:       q,
				URL:         it.URL,
				Title:       strings.TrimSpace(it.Title),
				Author:      strings.TrimSpace(it.Author),
				ContentText: strings.TrimSpace(it.ContentText),
				ContentHash: urlHash(it.URL),
				FetchedAt:   now,
			}
			perTopic[i] = append(perTopic[i], ev)
			all = append(all, ev)
		}
	}
	_ = all

	topics := make([]topic, 0, len(queries))
	for i, q := range queries {
		ev := perTopic[i]
		if len(ev) < 2 {
			continue
		}
		topics = append(topics, topic{Query: q, Evidence: ev})
	}
	return topics, quotaCalls, nil
}

// collect 在 gather 之后把证据落库，并把 id 回填到 topic.Evidence。
func (r *Runner) collect(ctx context.Context, runID int64) ([]topic, int, error) {
	topics, calls, err := r.gather(ctx)
	if err != nil {
		return nil, calls, err
	}
	if err := r.persistEvidence(ctx, runID, topics); err != nil {
		return nil, calls, err
	}
	return topics, calls, nil
}

// persistEvidence 写入证据表，并按 content_hash 把数据库 id 回填到 topics。
func (r *Runner) persistEvidence(ctx context.Context, runID int64, topics []topic) error {
	var all []store.Evidence
	for _, t := range topics {
		all = append(all, t.Evidence...)
	}
	ids, err := r.Store.InsertEvidence(ctx, runID, all)
	if err != nil {
		return err
	}
	unique := make([]string, 0, len(all))
	seen := map[string]bool{}
	for _, e := range all {
		if !seen[e.ContentHash] {
			seen[e.ContentHash] = true
			unique = append(unique, e.ContentHash)
		}
	}
	idByHash := map[string]int64{}
	for i, h := range unique {
		if i < len(ids) {
			idByHash[h] = ids[i]
		}
	}
	for ti := range topics {
		for ei := range topics[ti].Evidence {
			e := &topics[ti].Evidence[ei]
			if e.ContentHash == "" {
				e.ContentHash = urlHash(e.URL)
			}
			e.ID = idByHash[e.ContentHash]
		}
	}
	return nil
}

func firstQuestionURL(items []zhihucli.Item) string {
	for _, it := range items {
		i := strings.Index(it.URL, "/question/")
		if i < 0 {
			continue
		}
		rest := it.URL[i+len("/question/"):]
		id := rest
		if j := strings.IndexAny(rest, "/?#"); j >= 0 {
			id = rest[:j]
		}
		if id == "" {
			continue
		}
		base := it.URL[:i]
		if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
			base = "https://www.zhihu.com"
		}
		base = strings.TrimSuffix(base, "/")
		return base + "/question/" + id
	}
	return ""
}

func urlHash(u string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(u)))
	return hex.EncodeToString(sum[:])
}
