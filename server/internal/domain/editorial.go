package domain

import "encoding/json"

// Editorial 只在用户已获准读取的卡片上返回，不向未抽卡的今日池泄露元数据。
type Editorial struct {
	Hook       string                `json:"hook,omitempty"`
	ShortTitle string                `json:"shortTitle"`
	Eyebrow    string                `json:"eyebrow"`
	Cover      string                `json:"cover"`
	CoverAlt   string                `json:"coverAlt"`
	Issue      string                `json:"issue"`
	ImageNote  string                `json:"imageNote"`
	English    *EditorialTranslation `json:"english,omitempty"`
}

type EditorialTranslation struct {
	Title      string            `json:"title"`
	ShortTitle string            `json:"shortTitle"`
	Hook       string            `json:"hook"`
	Summary    string            `json:"summary"`
	Stages     []TranslatedStage `json:"stages"`
}

type TranslatedStage struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

func EditorialFrom(blocks []Block) *Editorial {
	return editorialFrom(blocks, false)
}

func EditorialWithTranslation(blocks []Block) *Editorial {
	return editorialFrom(blocks, true)
}

func editorialFrom(blocks []Block, includeTranslation bool) *Editorial {
	var editorial *Editorial
	var english *EditorialTranslation
	for _, b := range blocks {
		switch b.Type {
		case "editorial":
			if editorial != nil {
				continue
			}
			var e Editorial
			// v2 文字版卡片没有封面，但仍有短标题/钩子，需要下发 editorial。
			if json.Unmarshal(b.Payload, &e) == nil && (e.Cover != "" || e.ShortTitle != "" || e.Hook != "") {
				editorial = &e
			}
		case "editorial_en":
			if !includeTranslation {
				continue
			}
			var translation EditorialTranslation
			if json.Unmarshal(b.Payload, &translation) == nil && translation.ShortTitle != "" {
				english = &translation
			}
		}
	}
	if editorial != nil && english != nil {
		editorial.English = english
	}
	return editorial
}
