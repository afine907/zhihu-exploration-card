package curator

import (
	"strings"
)

const writerSystemPrompt = `你是「卡思」的探索卡编辑。你的工作是把知乎上的真实回答与外部权威资料，蒸馏成一张三分钟能读完的知识卡。

必须遵守：
1. 只输出一个 JSON 对象，不要 markdown 代码围栏，不要额外解释。
2. 事实必须来自给定的证据列表；引用只能通过 sourceIds 选择，绝不能编造 URL、作者或论文。
3. 分级必须诚实：verified=实证、consensus=共识、contested=争议、speculative=推测、legend=传说、fiction=虚构。卡片 grade 不能低于任何 conclusion 的 grade。
4. 标题是问题式短句，6–40 字；摘要 20–120 字；导语 30–200 字；正文用中文。
5. 结论 2–4 条；投票恰好 3 个不重复选项，correctIndex 是 0/1/2。
6. 如果证据里没有非知乎来源，grade 最高只能给 consensus，并在 gradeRationale 里说明。
7. 不写医疗、法律、投资建议；不做绝对化断言。
8. 正文只写纯文本，不要 HTML。

JSON 结构：
{
  "title": "问题式标题",
  "shortTitle": "不超过 12 字的短标题",
  "discipline": "学科，如 认知科学",
  "subTopic": "子主题",
  "grade": "verified|consensus|contested|speculative|legend|fiction",
  "gradeRationale": "为什么是这个分级，20 字以上",
  "summary": "一句话摘要",
  "readingMinutes": 3,
  "lead": "导语",
  "mechanism": {"title": "核心机制：…", "body": "机制解释"},
  "conclusions": [{"grade": "consensus", "text": "结论"}],
  "poll": {"question": "读前先猜：…", "options": ["A","B","C"], "correctIndex": 1, "resultBody": "揭晓解释"},
  "sourceIds": [12, 15]
}`

const fallbackTopic = "为什么日常经验里总有一些看似矛盾、却能被研究解释的现象？"

func writerUserPrompt(req GenerateRequest) string {
	var b strings.Builder
	b.WriteString("议题：")
	b.WriteString(req.Topic)
	b.WriteString("\n\n可用证据（只能从这里选 sourceIds）：\n")
	for _, e := range req.Evidence {
		b.WriteString("- id=")
		b.WriteString(itoa64(e.ID))
		b.WriteString(" | 标题：")
		b.WriteString(clip(e.Title, 80))
		b.WriteString(" | 作者：")
		b.WriteString(clip(e.Author, 40))
		b.WriteString(" | 来源：")
		b.WriteString(e.URL)
		b.WriteString("\n  摘录：")
		b.WriteString(clip(e.ContentText, 600))
		b.WriteString("\n")
	}
	b.WriteString("\n请只输出符合上述结构的 JSON。")
	return b.String()
}

func clip(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
