// Package seed 装载演示内容：按技术方案 [假设 A8] 每日 5 张的候选池。
// 内容取自 Google Stitch 交互稿的字面示例值，保证前后端联调看到的文案与稿一致。
package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

type cardSpec struct {
	No         int32
	Grade      domain.Grade
	Discipline string
	SubTopic   string
	Title      string
	Summary    string
	Minutes    int16
	Rationale  string
	Sources    []string
	WithPoll   bool
	Lead       string
	Mechanism  [2]string
	Conclusion []struct {
		Grade domain.Grade
		Text  string
	}
}

// 今日池（5 张，seq 1..5）。NO.042 为交互稿主卡。
var todayPool = []cardSpec{
	{
		No: 42, Grade: domain.GradeVerified, Discipline: "认知科学", SubTopic: "注意力机制",
		Title:   "为什么「心流」往往发生在任务难度略高于能力 4% 的时刻？",
		Summary: "前额叶皮层在恰到好处的挑战下会进入「瞬态低额叶」状态，自我监控退场，时间感随之压缩。",
		Minutes: 3, WithPoll: true,
		Rationale: "核心机制拥有脑成像与行为实验双重支持，结论在重复实验中稳定。",
		Lead:      "1975 年，心理学家米哈里·契克森米哈伊提出「心流（Flow）」概念时注意到一个反直觉的现象：极致的专注很少出现在轻松时刻，而总在「勉强够得着」的微弱张力里发生。",
		Mechanism: [2]string{"核心机制：瞬态低额叶假说", "挑战略高于能力时，工作记忆被完全占满，内侧前额叶负责自我评判与焦虑的活动暂时下调，执行控制网络接管，时间感随之压缩。"},
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeVerified, "挑战略高于能力时，注意资源被完全占用。"},
			{domain.GradeConsensus, "心流体验与内在动机正相关。"},
			{domain.GradeContested, "「4%」是否为跨任务普适阈值仍有争议。"},
		},
		Sources: []string{
			"Dietrich, A. (2004). Neurocognitive mechanisms underlying the experience of flow. Consciousness and Cognition, 13(4), 746–761.",
			"Csikszentmihalyi, M. (1990). Flow: The Psychology of Optimal Experience.",
		},
	},
	{
		No: 43, Grade: domain.GradeContested, Discipline: "认知科学", SubTopic: "技能习得",
		Title:   "「10000 小时定律」的边界条件到底有多窄？",
		Summary: "原始研究样本仅覆盖小提琴学徒，跨领域外推在近十年重复实验中屡次失败。",
		Minutes: 4, Rationale: "原始结论存在，但外推范围有实质分歧，故标为争议。",
		Lead: "1993 年 Ericsson 的研究常被简化为「练一万小时就能精通」，但原始论文的限定条件在传播中几乎全部丢失。",
		Sources: []string{
			"Ericsson, K. A. et al. (1993). The role of deliberate practice in the acquisition of expert performance.",
			"Macnamara, B. N. et al. (2014). Deliberate practice and performance: A meta-analysis.",
		},
	},
	{
		No: 44, Grade: domain.GradeConsensus, Discipline: "神经科学", SubTopic: "睡眠",
		Title:   "睡眠剥夺如何系统性削弱前额叶的判断力？",
		Summary: "连续清醒 18 小时后，前额叶代谢率下降，风险评估与冲动抑制同时退化。",
		Minutes: 4, Rationale: "多项独立研究方向一致，属学界主流共识。",
		Lead: "睡眠剥夺的影响并非均匀分布在整个大脑，前额叶是最先失守的区域。",
		Sources: []string{
			"Thomas, M. et al. (2000). Neural basis of alertness and cognitive performance impairments during sleepiness.",
			"Killgore, W. D. S. (2010). Effects of sleep deprivation on cognition.",
		},
	},
	{
		No: 45, Grade: domain.GradeSpeculative, Discipline: "宇宙学", SubTopic: "暴胀理论",
		Title:   "宇宙暴胀期的「泡泡碰撞」是否可能留下可观测痕迹？",
		Summary: "多重宇宙模型预测的碰撞印记应出现在微波背景辐射中，但至今无确证信号。",
		Minutes: 5, Rationale: "理论推演自洽，但缺少直接观测证据，标为推测。",
		Lead: "如果暴胀同时催生了多个「泡泡宇宙」，它们相撞应在天空上留下一个圆形的温度异常。",
		Sources: []string{
			"Feeney, S. M. et al. (2011). First observational tests of eternal inflation.",
			"Planck Collaboration (2018). Planck 2018 results: Constraints on inflation.",
		},
	},
	{
		No: 46, Grade: domain.GradeLegend, Discipline: "科学史", SubTopic: "古代技术",
		Title:   "阿基米德的「死亡射线」在工程上真的可行吗？",
		Summary: "古代文献记载的镜阵焚船，在现代复现实验中仅在极严苛条件下部分成立。",
		Minutes: 3, Rationale: "仅有后世文献记载，缺少同期一手证据，标为传说。",
		Lead: "公元 2 世纪的记载称阿基米德用镜面点燃了罗马战船，这个故事此后被反复复现与反复推翻。",
		Sources: []string{
			"Simms, D. L. (1977). Archimedes and the burning mirrors of Syracuse.",
			"MIT 2.009 (2005). Archimedes Death Ray: Testing with MythBusters.",
		},
	},
}

// 历史卡（已发布、不入池）：卡片库与历史阅读入口的数据来源。
var historicalCards = []cardSpec{
	{No: 41, Grade: domain.GradeFiction, Discipline: "科幻研究", SubTopic: "设定考据",
		Title: "《沙丘》的「蒸馏服」在真实沙漠中能撑多久？", Summary: "小说设定的水循环效率远超现有材料科学的上限。",
		Minutes: 3, Rationale: "明确虚构作品设定。", Lead: "蒸馏服是《沙丘》世界观的核心设定之一。",
		Sources: []string{"Herbert, F. (1965). Dune."}},
	{No: 40, Grade: domain.GradeVerified, Discipline: "行为经济学", SubTopic: "决策",
		Title: "为什么人在损失面前比在收益面前更冲动？", Summary: "前景理论指出损失的心理权重约为同等收益的两倍。",
		Minutes: 4, Rationale: "经典实验可重复。", Lead: "损失厌恶是行为经济学最稳固的发现之一。",
		Sources: []string{"Kahneman, D. & Tversky, A. (1979). Prospect theory."}},
	{No: 39, Grade: domain.GradeConsensus, Discipline: "语言学", SubTopic: "二语习得",
		Title: "成年人学外语真的存在「关键期」吗？", Summary: "语音习得受年龄影响显著，语法与词汇则终身可塑。",
		Minutes: 4, Rationale: "分领域结论一致。", Lead: "关键期假说常被当作成年人学不好外语的借口。",
		Sources: []string{"Hartshorne, J. K. et al. (2018). A critical period for second language acquisition."}},
}

// Load 写入演示数据。bizDate 为今日池所属业务日期。
func Load(ctx context.Context, repo store.Seeder, bizDate string) error {
	// 幂等：已有内容则直接跳过。容器每次启动都会带 SEED=true，
	// 若重复插入会撞 card_no 唯一约束导致启动失败。
	n, err := repo.CardCount(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}

	for i, spec := range todayPool {
		id, err := insertCard(repo, spec, domain.CardApproved)
		if err != nil {
			return fmt.Errorf("seed card %d: %w", spec.No, err)
		}
		if err := repo.PutPoolEntry(ctx, bizDate, int16(i+1), id, 1); err != nil {
			return fmt.Errorf("pool entry %d: %w", spec.No, err)
		}
	}
	// 日切发布：没有这一步池恒为空（BUG-1）
	if _, err := repo.PublishPool(ctx, bizDate); err != nil {
		return fmt.Errorf("publish pool: %w", err)
	}
	for _, spec := range historicalCards {
		if _, err := insertCard(repo, spec, domain.CardPublished); err != nil {
			return fmt.Errorf("seed historical %d: %w", spec.No, err)
		}
	}
	return nil
}

func insertCard(repo store.Seeder, spec cardSpec, status domain.CardStatus) (int64, error) {
	id, err := repo.SeedCard(store.SeedCard{
		CardNo: spec.No, Status: status, Grade: spec.Grade,
		Title: spec.Title, Summary: spec.Summary, Discipline: spec.Discipline,
		ReadingMinutes: spec.Minutes, Verifier: "知乎专业编辑部",
		SourceCount: int16(len(spec.Sources)),
	})
	if err != nil {
		return 0, err
	}
	if err := repo.SetCardMeta(spec.No, spec.SubTopic, spec.Rationale); err != nil {
		return 0, err
	}

	seq := int16(1)
	lead := spec.Lead
	if lead == "" {
		lead = spec.Summary
	}
	if _, err := repo.SeedBlock(id, seq, "lead", "", jsonText(lead)); err != nil {
		return 0, err
	}
	seq++

	if spec.WithPoll {
		if _, err := repo.SeedPollBlock(id, seq); err != nil {
			return 0, err
		}
		seq++
	}
	if spec.Mechanism[0] != "" {
		payload := fmt.Sprintf(`{"title":%s,"body":%s}`,
			quote(spec.Mechanism[0]), quote(spec.Mechanism[1]))
		if _, err := repo.SeedBlock(id, seq, "mechanism_card", "", payload); err != nil {
			return 0, err
		}
		seq++
	}
	for _, concl := range spec.Conclusion {
		if _, err := repo.SeedBlock(id, seq, "conclusion", string(concl.Grade), jsonText(concl.Text)); err != nil {
			return 0, err
		}
		seq++
	}
	for i, s := range spec.Sources {
		if err := repo.SeedSource(id, int16(i+1), s, ""); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func jsonText(s string) string { return `{"text":` + quote(s) + `}` }

func quote(s string) string {
	out := make([]rune, 0, len(s)+2)
	out = append(out, '"')
	for _, r := range s {
		switch r {
		case '"':
			out = append(out, '\\', '"')
		case '\\':
			out = append(out, '\\', '\\')
		case '\n':
			out = append(out, '\\', 'n')
		default:
			out = append(out, r)
		}
	}
	out = append(out, '"')
	return string(out)
}

var _ = time.Now
