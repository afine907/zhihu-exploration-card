package curator

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// 证据文件与草稿文件的格式，供「当前会话当模型」的离线生产通道使用：
//
//	curator collect -out evidence.json          # 真实采集，导出证据
//	（由 agent 阅读 evidence.json，写出 drafts.json）
//	curator run -evidence evidence.json -drafts drafts.json
//
// 这条通道不依赖外部 LLM，同时保留同一套 QC、入库、编排与发布逻辑。

type evidenceDoc struct {
	BizDate string             `json:"bizDate"`
	Topics  []evidenceTopicDoc `json:"topics"`
}

type evidenceTopicDoc struct {
	Query    string            `json:"query"`
	Evidence []evidenceItemDoc `json:"evidence"`
}

type evidenceItemDoc struct {
	Provider    string `json:"provider"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	ContentText string `json:"contentText"`
}

// WriteEvidence 把采集结果导出为可读 JSON，供 agent 写作时引用。
func WriteEvidence(path, bizDate string, topics []topic) error {
	doc := evidenceDoc{BizDate: bizDate, Topics: make([]evidenceTopicDoc, 0, len(topics))}
	for _, t := range topics {
		et := evidenceTopicDoc{Query: t.Query, Evidence: make([]evidenceItemDoc, 0, len(t.Evidence))}
		for _, e := range t.Evidence {
			et.Evidence = append(et.Evidence, evidenceItemDoc{
				Provider: e.Provider, URL: e.URL, Title: e.Title,
				Author: e.Author, ContentText: e.ContentText,
			})
		}
		doc.Topics = append(doc.Topics, et)
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

// LoadEvidence 读取 collect 导出的证据文件，重建 topic（id 由入库后回填）。
func LoadEvidence(path string) ([]topic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc evidenceDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse evidence: %w", err)
	}
	topics := make([]topic, 0, len(doc.Topics))
	for _, t := range doc.Topics {
		tp := topic{Query: strings.TrimSpace(t.Query)}
		for _, e := range t.Evidence {
			tp.Evidence = append(tp.Evidence, store.Evidence{
				Provider:    e.Provider,
				Query:       tp.Query,
				URL:         strings.TrimSpace(e.URL),
				Title:       strings.TrimSpace(e.Title),
				Author:      strings.TrimSpace(e.Author),
				ContentText: strings.TrimSpace(e.ContentText),
				ContentHash: urlHash(e.URL),
			})
		}
		if len(tp.Evidence) >= 2 {
			topics = append(topics, tp)
		}
	}
	return topics, nil
}

type draftsDoc struct {
	Cards []draftItem `json:"cards"`
}

type draftItem struct {
	Topic string `json:"topic"`
	cardDraft
}

// LoadDraftGenerator 把 agent 写好的 drafts.json 包装成 Generator。
func LoadDraftGenerator(path string) (Generator, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc draftsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse drafts: %w", err)
	}
	if len(doc.Cards) == 0 {
		return nil, fmt.Errorf("drafts 为空：%s", path)
	}
	byTopic := make(map[string]cardDraft, len(doc.Cards))
	for _, c := range doc.Cards {
		byTopic[strings.TrimSpace(c.Topic)] = c.cardDraft
	}
	return &fileGenerator{byTopic: byTopic}, nil
}

type fileGenerator struct {
	byTopic map[string]cardDraft
}

func (g *fileGenerator) Generate(ctx context.Context, req GenerateRequest) (cardDraft, error) {
	if d, ok := g.byTopic[strings.TrimSpace(req.Topic)]; ok {
		return d, nil
	}
	return cardDraft{}, fmt.Errorf("drafts 缺少议题 %q", req.Topic)
}
