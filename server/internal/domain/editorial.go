package domain

import "encoding/json"

// Editorial 只在用户已获准读取的卡片上返回，不向未抽卡的今日池泄露元数据。
type Editorial struct {
	Hook       string `json:"hook,omitempty"`
	ShortTitle string `json:"shortTitle"`
	Eyebrow    string `json:"eyebrow"`
	Cover      string `json:"cover"`
	CoverAlt   string `json:"coverAlt"`
	Issue      string `json:"issue"`
	ImageNote  string `json:"imageNote"`
}

func EditorialFrom(blocks []Block) *Editorial {
	for _, b := range blocks {
		if b.Type == "editorial" {
			var e Editorial
			if json.Unmarshal(b.Payload, &e) == nil && e.Cover != "" {
				return &e
			}
		}
	}
	return nil
}
