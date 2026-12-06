package curator

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"unicode"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

var gradeRank = map[string]int{
	string(domain.GradeFiction):     0,
	string(domain.GradeLegend):      1,
	string(domain.GradeSpeculative): 2,
	string(domain.GradeContested):   3,
	string(domain.GradeConsensus):   4,
	string(domain.GradeVerified):    5,
}

var absoluteWords = []string{"一定", "必然", "绝对", "完全", "所有", "全部", "永远"}

var boundaryWords = []string{"并非", "但", "仍", "边界", "不确定", "取决于", "至少", "可能"}

// validateDraft 执行确定性规则，并就地修正可修正项（分级上限）。
// v2（三幕）与 v1（词条式）按草稿形态分支；返回非空 issues 即不通过。
func validateDraft(d *cardDraft, evidence map[int64]store.Evidence) []string {
	var issues []string
	trim := func(s *string) { *s = strings.TrimSpace(*s) }
	trim(&d.Title)
	trim(&d.ShortTitle)
	trim(&d.Summary)
	trim(&d.Discipline)
	trim(&d.SubTopic)
	trim(&d.GradeRationale)
	trim(&d.Eyebrow)
	trim(&d.Issue)
	trim(&d.Hook)
	trim(&d.Takeaway)
	trim(&d.ImageNote)

	if n := runeLen(d.Title); n < 6 || n > 40 {
		issues = append(issues, fmt.Sprintf("title 长度 %d 不在 6–40", n))
	}
	if n := runeLen(d.Summary); n < 10 || n > 160 {
		issues = append(issues, fmt.Sprintf("summary 长度 %d 不在 10–160", n))
	}
	if d.Discipline == "" || d.SubTopic == "" {
		issues = append(issues, "discipline/subTopic 为空")
	}
	if runeLen(d.GradeRationale) < 20 {
		issues = append(issues, "gradeRationale 少于 20 字")
	}

	grade := strings.TrimSpace(d.Grade)
	if _, ok := gradeRank[grade]; !ok {
		issues = append(issues, "grade 非法："+grade)
	}

	// 引用：只允许本次 run 的证据，2–4 条。
	if len(d.SourceIDs) < 2 || len(d.SourceIDs) > 4 {
		issues = append(issues, "sourceIds 数量不在 2–4")
	}
	seenID := map[int64]bool{}
	nonZhihu := 0
	external := 0
	for _, id := range d.SourceIDs {
		if seenID[id] {
			issues = append(issues, "sourceIds 重复")
			continue
		}
		seenID[id] = true
		ev, ok := evidence[id]
		if !ok {
			issues = append(issues, fmt.Sprintf("sourceId %d 不在本 run 证据中", id))
			continue
		}
		u, err := url.Parse(ev.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			issues = append(issues, fmt.Sprintf("sourceId %d URL 非法", id))
			continue
		}
		if isZhihuHost(u.Hostname()) {
			continue
		}
		nonZhihu++
		if ev.Provider == "global" {
			external++
		}
	}

	isV2 := len(d.Stages) > 0
	if isV2 {
		issues = append(issues, validateV2(d, nonZhihu, external)...)
	} else {
		issues = append(issues, validateV1(d)...)
	}

	// 无外部来源时，分级最高只能到 consensus。
	if nonZhihu == 0 && gradeRank[grade] > gradeRank[string(domain.GradeConsensus)] {
		d.Grade = string(domain.GradeConsensus)
	}
	// verified 需要至少一个外部来源；否则降级为 consensus。
	if d.Grade == string(domain.GradeVerified) && nonZhihu == 0 {
		d.Grade = string(domain.GradeConsensus)
	}

	for _, text := range textFields(d) {
		if badText(text) {
			issues = append(issues, "正文包含 HTML 或控制字符")
			break
		}
	}
	return issues
}

func validateV1(d *cardDraft) []string {
	var issues []string
	if n := runeLen(d.ShortTitle); n > 20 {
		issues = append(issues, fmt.Sprintf("shortTitle 长度 %d 超过 20", n))
	}
	if n := runeLen(d.Lead); n < 20 || n > 260 {
		issues = append(issues, fmt.Sprintf("lead 长度 %d 不在 20–260", n))
	}
	if d.ReadingMinutes < 2 || d.ReadingMinutes > 6 {
		issues = append(issues, "readingMinutes 不在 2–6")
	}
	if d.Mechanism.Title == "" || runeLen(d.Mechanism.Body) < 20 {
		issues = append(issues, "mechanism 不完整")
	}
	if len(d.Conclusions) < 2 || len(d.Conclusions) > 4 {
		issues = append(issues, "conclusions 数量不在 2–4")
	}
	grade := strings.TrimSpace(d.Grade)
	for i := range d.Conclusions {
		d.Conclusions[i].Grade = strings.TrimSpace(d.Conclusions[i].Grade)
		d.Conclusions[i].Text = strings.TrimSpace(d.Conclusions[i].Text)
		if _, ok := gradeRank[d.Conclusions[i].Grade]; !ok {
			issues = append(issues, fmt.Sprintf("conclusion[%d].grade 非法", i))
		}
		if runeLen(d.Conclusions[i].Text) < 6 {
			issues = append(issues, fmt.Sprintf("conclusion[%d] 过短", i))
		}
		if gradeRank[d.Conclusions[i].Grade] > gradeRank[grade] {
			issues = append(issues, fmt.Sprintf("卡片 grade=%s 低于 conclusion grade=%s", grade, d.Conclusions[i].Grade))
		}
	}
	issues = append(issues, validatePoll("poll", d.Poll.Question, d.Poll.Options, d.Poll.CorrectIndex, d.Poll.ResultBody)...)
	return issues
}

func validateV2(d *cardDraft, nonZhihu, external int) []string {
	var issues []string
	if lines := strings.Split(d.ShortTitle, "\n"); len(lines) > 2 {
		issues = append(issues, "shortTitle 最多两行")
	} else {
		for _, line := range lines {
			if n := runeLen(line); n < 4 || n > 12 {
				issues = append(issues, fmt.Sprintf("shortTitle 每行 4–12 字，实际 %d", n))
			}
		}
	}
	if n := runeLen(d.Hook); n < 20 || n > 60 {
		issues = append(issues, fmt.Sprintf("hook 长度 %d 不在 20–60", n))
	}
	if n := runeLen(d.Takeaway); n < 10 || n > 50 {
		issues = append(issues, fmt.Sprintf("takeaway 长度 %d 不在 10–50", n))
	}
	if d.Eyebrow == "" || d.Issue == "" {
		issues = append(issues, "eyebrow/issue 为空")
	}
	if d.ImageNote == "" {
		issues = append(issues, "imageNote 为空")
	}
	if d.ReadingMinutes < 2 || d.ReadingMinutes > 3 {
		issues = append(issues, "readingMinutes 不在 2–3")
	}
	if len(d.Stages) != 3 {
		issues = append(issues, "stages 必须恰好 3 段")
	} else {
		total := 0
		seenTitle := map[string]bool{}
		for i, st := range d.Stages {
			title := strings.TrimSpace(st.Title)
			text := strings.TrimSpace(st.Text)
			if n := runeLen(title); n < 4 || n > 16 {
				issues = append(issues, fmt.Sprintf("stage[%d] 标题长度 %d 不在 4–16", i, n))
			}
			if seenTitle[title] {
				issues = append(issues, "stage 标题重复")
			}
			seenTitle[title] = true
			if n := runeLen(text); n < 45 || n > 100 {
				issues = append(issues, fmt.Sprintf("stage[%d] 正文长度 %d 不在 45–100", i, n))
			}
			total += runeLen(text)
		}
		if total < 150 || total > 300 {
			issues = append(issues, fmt.Sprintf("stages 总长 %d 不在 150–300", total))
		}
		last := d.Stages[len(d.Stages)-1].Text
		if !containsAny(last, boundaryWords) {
			issues = append(issues, "第三幕缺少边界/不确定性表述")
		}
	}
	issues = append(issues, validatePoll("prePoll", d.PrePoll.Question, d.PrePoll.Options, d.PrePoll.CorrectIndex, d.PrePoll.ResultBody)...)
	issues = append(issues, validatePoll("postPoll", d.PostPoll.Question, d.PostPoll.Options, d.PostPoll.CorrectIndex, d.PostPoll.Explanation)...)
	if normText(d.PrePoll.Question) != normText(d.Title) {
		issues = append(issues, "prePoll.question 必须等于 title")
	}
	for _, text := range append([]string{d.Hook, d.Takeaway}, stageTexts(d.Stages)...) {
		if words := absoluteHits(text); len(words) > 0 {
			issues = append(issues, "出现绝对化表述："+strings.Join(words, "、"))
		}
	}
	return issues
}

func validatePoll(name, question string, options []string, correct int, result string) []string {
	var issues []string
	if strings.TrimSpace(question) == "" {
		issues = append(issues, name+".question 为空")
	}
	if len(options) != 3 {
		issues = append(issues, name+" 选项不是 3 个")
	} else {
		seen := map[string]bool{}
		for _, opt := range options {
			opt = strings.TrimSpace(opt)
			if opt == "" || seen[opt] {
				issues = append(issues, name+" 选项为空或重复")
			}
			seen[opt] = true
		}
	}
	if correct < 0 || correct > 2 {
		issues = append(issues, name+".correctIndex 越界")
	}
	if strings.TrimSpace(result) == "" {
		issues = append(issues, name+" 缺少解释")
	}
	return issues
}

func textFields(d *cardDraft) []string {
	out := []string{d.Title, d.ShortTitle, d.Summary, d.Lead, d.Hook, d.Takeaway, d.Mechanism.Title, d.Mechanism.Body,
		d.Poll.Question, d.Poll.ResultBody, d.PrePoll.Question, d.PrePoll.ResultBody, d.PostPoll.Question, d.PostPoll.Explanation}
	out = append(out, optionTexts(d.Poll.Options)...)
	out = append(out, optionTexts(d.PrePoll.Options)...)
	out = append(out, optionTexts(d.PostPoll.Options)...)
	out = append(out, stageTexts(d.Stages)...)
	out = append(out, conclusionTexts(d.Conclusions)...)
	return out
}

func runeLen(s string) int { return len([]rune(strings.TrimSpace(s))) }

func isZhihuHost(host string) bool {
	host = strings.ToLower(host)
	return host == "zhihu.com" || strings.HasSuffix(host, ".zhihu.com")
}

func badText(s string) bool {
	low := strings.ToLower(s)
	if strings.Contains(low, "<script") || strings.Contains(low, "<iframe") || strings.Contains(low, "onerror=") {
		return true
	}
	for _, r := range s {
		if r < 0x20 && r != '\n' && r != '\t' {
			return true
		}
		if r == unicode.ReplacementChar {
			return true
		}
	}
	return false
}

func optionTexts(opts []string) []string {
	out := make([]string, 0, len(opts))
	for _, o := range opts {
		out = append(out, o)
	}
	return out
}

func conclusionTexts(cs []conclusionDraft) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Text)
	}
	return out
}

func stageTexts(stages []stageDraft) []string {
	out := make([]string, 0, len(stages))
	for _, s := range stages {
		out = append(out, s.Title, s.Text)
	}
	return out
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// absoluteHits 允许「并非一定」这类否定式，先去掉否定前缀再判断。
func absoluteHits(s string) []string {
	var hits []string
	for _, w := range absoluteWords {
		if strings.Contains(s, w) && !strings.Contains(s, "并非"+w) && !strings.Contains(s, "不"+w) {
			hits = append(hits, w)
		}
	}
	return hits
}

func normText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}

// contentHash 用于跨天去重：标题归一化 + 来源 URL 排序。
func contentHash(title string, sourceURLs []string) string {
	norm := normText(title)
	sorted := append([]string(nil), sourceURLs...)
	sort.Strings(sorted)
	sum := sha256.Sum256([]byte(norm + "|" + strings.Join(sorted, "|")))
	return hex.EncodeToString(sum[:])
}
