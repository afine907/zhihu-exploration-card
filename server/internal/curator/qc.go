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

// validateDraft 执行全部确定性规则，并就地修正可修正项（分级上限）。
// 返回的 issues 非空即视为不通过，调用方决定重试或丢弃。
func validateDraft(d *cardDraft, evidence map[int64]store.Evidence) []string {
	var issues []string
	trim := func(s *string) { *s = strings.TrimSpace(*s) }
	trim(&d.Title)
	trim(&d.ShortTitle)
	trim(&d.Summary)
	trim(&d.Lead)
	trim(&d.Discipline)
	trim(&d.SubTopic)
	trim(&d.GradeRationale)
	trim(&d.Mechanism.Title)
	trim(&d.Mechanism.Body)

	if n := runeLen(d.Title); n < 6 || n > 40 {
		issues = append(issues, fmt.Sprintf("title 长度 %d 不在 6–40", n))
	}
	if n := runeLen(d.ShortTitle); n > 20 {
		issues = append(issues, fmt.Sprintf("shortTitle 长度 %d 超过 20", n))
	}
	if n := runeLen(d.Summary); n < 10 || n > 160 {
		issues = append(issues, fmt.Sprintf("summary 长度 %d 不在 10–160", n))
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

	if len(d.Conclusions) < 2 || len(d.Conclusions) > 4 {
		issues = append(issues, "conclusions 数量不在 2–4")
	}
	for i := range d.Conclusions {
		d.Conclusions[i].Grade = strings.TrimSpace(d.Conclusions[i].Grade)
		d.Conclusions[i].Text = strings.TrimSpace(d.Conclusions[i].Text)
		if _, ok := gradeRank[d.Conclusions[i].Grade]; !ok {
			issues = append(issues, fmt.Sprintf("conclusion[%d].grade 非法", i))
		}
		if runeLen(d.Conclusions[i].Text) < 6 {
			issues = append(issues, fmt.Sprintf("conclusion[%d] 过短", i))
		}
	}

	if len(d.Poll.Options) != 3 {
		issues = append(issues, "poll 选项不是 3 个")
	} else {
		seen := map[string]bool{}
		for _, opt := range d.Poll.Options {
			opt = strings.TrimSpace(opt)
			if opt == "" || seen[opt] {
				issues = append(issues, "poll 选项为空或重复")
			}
			seen[opt] = true
		}
	}
	if d.Poll.CorrectIndex < 0 || d.Poll.CorrectIndex > 2 {
		issues = append(issues, "poll.correctIndex 越界")
	}
	if strings.TrimSpace(d.Poll.Question) == "" || strings.TrimSpace(d.Poll.ResultBody) == "" {
		issues = append(issues, "poll 题干或解释为空")
	}

	// 引用：只允许本次 run 的证据，2–4 条。
	if len(d.SourceIDs) < 2 || len(d.SourceIDs) > 4 {
		issues = append(issues, "sourceIds 数量不在 2–4")
	}
	seenID := map[int64]bool{}
	nonZhihu := false
	urls := make([]string, 0, len(d.SourceIDs))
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
		urls = append(urls, ev.URL)
		if !isZhihuHost(u.Hostname()) {
			nonZhihu = true
		}
	}

	// 没有非知乎来源时，分级最高只能到 consensus。
	if !nonZhihu && gradeRank[grade] > gradeRank[string(domain.GradeConsensus)] {
		d.Grade = string(domain.GradeConsensus)
		grade = d.Grade
	}
	// 卡片分级不能低于任一结论分级。
	for _, c := range d.Conclusions {
		if gradeRank[c.Grade] > gradeRank[grade] {
			issues = append(issues, fmt.Sprintf("卡片 grade=%s 低于 conclusion grade=%s", grade, c.Grade))
		}
	}

	for _, text := range append([]string{d.Title, d.Summary, d.Lead, d.Mechanism.Title, d.Mechanism.Body, d.Poll.Question, d.Poll.ResultBody},
		append(optionTexts(d.Poll.Options), conclusionTexts(d.Conclusions)...)...) {
		if badText(text) {
			issues = append(issues, "正文包含 HTML 或控制字符")
			break
		}
	}
	return issues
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

// contentHash 用于跨天去重：标题归一化 + 来源 URL 排序。
func contentHash(title string, sourceURLs []string) string {
	norm := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, title)
	sorted := append([]string(nil), sourceURLs...)
	sort.Strings(sorted)
	sum := sha256.Sum256([]byte(norm + "|" + strings.Join(sorted, "|")))
	return hex.EncodeToString(sum[:])
}
