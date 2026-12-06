// Package seed 装载演示内容：每日 20 张候选池 + 3 张历史卡。
// 内容取自 Google Stitch 交互稿的字面示例值，并补充到每日 20 张的产品要求。
package seed

import (
	"context"
	"errors"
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

// 今日池（20 张，seq 1..20）。NO.042 为交互稿主卡。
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
	// ---- NO.47–61：补齐到每日 20 张。覆盖六级可信度与更多学科。 ----
	{
		No: 47, Grade: domain.GradeVerified, Discipline: "医学", SubTopic: "消化系统",
		Title:   "胃溃疡真的是「压力大」造成的吗？",
		Summary: "幽门螺杆菌的发现改写了胃溃疡的病因叙事，抗菌治疗从此成为标准方案。",
		Minutes: 4, Rationale: "随机对照试验与人体自吞实验均可重复，结论稳定。",
		Lead:      "在 1980 年代之前，胃溃疡被普遍归因于压力与胃酸过多；一位澳大利亚医生把细菌吞进自己的胃里，推翻了这个解释。",
		Mechanism: [2]string{"核心机制：细菌定植与黏膜损伤", "幽门螺杆菌在胃黏膜定植并持续分解尿素中和胃酸，引发慢性炎症；黏膜屏障受损后，胃酸与胃蛋白酶进一步侵蚀组织。"},
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeVerified, "根除幽门螺杆菌可显著降低溃疡复发。"},
			{domain.GradeConsensus, "「压力导致溃疡」在多数病例中不成立。"},
		},
		Sources: []string{
			"Marshall, B. J. & Warren, J. R. (1984). Unidentified curved bacilli in the stomach of patients with gastritis and peptic ulceration. The Lancet, 323(8390), 1311–1315.",
			"NIH Consensus Development Panel (1994). Helicobacter pylori in peptic ulcer disease. JAMA, 272(1), 65–69.",
		},
	},
	{
		No: 48, Grade: domain.GradeConsensus, Discipline: "气候科学", SubTopic: "冰反照率",
		Title:   "北极海冰减少为什么会「自我加速」？",
		Summary: "白色冰面把阳光反射回太空，冰融化后露出的深色海水吸收更多热量，形成正反馈。",
		Minutes: 4, Rationale: "物理机制清晰，卫星观测与气候模型方向一致。",
		Lead: "海冰对气候的影响不只是「变冷」：它还是一面巨大的镜子。镜子变少，地球吸收的热量就会变多。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeVerified, "冰反照率反馈会放大高纬度地区的增温。"},
			{domain.GradeConsensus, "北极海冰面积在近数十年持续下降。"},
		},
		Sources: []string{
			"Curry, J. A., Schramm, J. L. & Ebert, E. E. (1995). Sea ice-albedo climate feedback mechanism. Journal of Climate, 8(2), 240–247.",
			"IPCC (2021). Climate Change 2021: The Physical Science Basis. Chapter 9, Ocean, Cryosphere and Sea Level Change.",
		},
	},
	{
		No: 49, Grade: domain.GradeContested, Discipline: "营养学", SubTopic: "膳食脂肪",
		Title:   "饱和脂肪与心血管疾病的关系被高估了吗？",
		Summary: "观察性研究与随机对照试验的结论并不完全一致，替代它的食物类型比「脂肪总量」更关键。",
		Minutes: 5, Rationale: "证据方向存在实质分歧，且受替代营养素影响，标为争议。",
		Lead: "「少吃饱和脂肪」几乎成了常识，但当研究者把饱和脂肪换成精制碳水时，心血管风险并没有按预期下降。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeConsensus, "用不饱和脂肪替代饱和脂肪通常有益。"},
			{domain.GradeContested, "单独限制饱和脂肪总量是否降低死亡率仍无定论。"},
		},
		Sources: []string{
			"Siri-Tarino, P. W. et al. (2010). Meta-analysis of prospective cohort studies evaluating the association of saturated fat with cardiovascular disease. American Journal of Clinical Nutrition, 91(3), 535–546.",
			"Mozaffarian, D., Micha, R. & Wallace, S. (2010). Effects on coronary heart disease of increasing polyunsaturated fat in place of saturated fat. PLoS Medicine, 7(3), e1000252.",
		},
	},
	{
		No: 50, Grade: domain.GradeSpeculative, Discipline: "人工智能", SubTopic: "世界模型",
		Title:   "大语言模型真的在内部构建「世界模型」吗？",
		Summary: "模型能完成空间与因果推理任务，但也可能只是学到了训练分布中的统计捷径。",
		Minutes: 5, Rationale: "存在行为证据，但缺少可解释的内部机制证据，标为推测。",
		Lead: "如果模型能从文字里学会「杯子掉到地上会碎」，它是在推理，还是在复述见过的句子？",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeSpeculative, "部分能力可能来自隐式的世界模型。"},
			{domain.GradeContested, "现有探测方法难以区分推理与模式匹配。"},
		},
		Sources: []string{
			"LeCun, Y. (2022). A Path Towards Autonomous Machine Intelligence. OpenReview.",
			"Bender, E. M. & Koller, A. (2020). Climbing towards NLU: On Meaning, Form, and Understanding in the Age of Data. ACL 2020.",
		},
	},
	{
		No: 51, Grade: domain.GradeLegend, Discipline: "历史", SubTopic: "古代战争",
		Title:   "特洛伊木马真的存在过吗？",
		Summary: "史诗与考古互相印证了特洛伊城的存在，但「木马」本身没有同期一手证据。",
		Minutes: 4, Rationale: "仅有后世文学与口述传统，缺少同期实物或文字证据，标为传说。",
		Lead: "考古学家在土耳其西部找到了多层叠压的特洛伊遗址，却始终没有找到那匹著名的木马。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeConsensus, "特洛伊遗址真实存在，且经历过多次毁灭。"},
			{domain.GradeLegend, "木马计的具体形态只存在于后世叙述中。"},
		},
		Sources: []string{
			"Wood, M. (1996). In Search of the Trojan War. University of California Press.",
			"Korfmann, M. (2004). Was there a Trojan War? Archaeology, 57(3), 36–41.",
		},
	},
	{
		No: 52, Grade: domain.GradeFiction, Discipline: "科幻研究", SubTopic: "设定考据",
		Title:   "《三体》的「黑暗森林法则」在博弈论上站得住吗？",
		Summary: "这是小说为宇宙文明设定的公理体系，不是对现实星际政治的预测。",
		Minutes: 4, Rationale: "明确虚构作品设定，仅讨论其内部逻辑自洽性。",
		Lead: "黑暗森林法则把宇宙设想成一座人人都必须沉默的森林，任何暴露坐标的文明都会被清除。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeFiction, "该法则是《三体》世界观的核心虚构设定。"},
		},
		Sources: []string{
			"刘慈欣 (2008). 《三体 II：黑暗森林》. 重庆出版社.",
		},
	},
	{
		No: 53, Grade: domain.GradeConsensus, Discipline: "经济学", SubTopic: "国际贸易",
		Title:   "「比较优势」为什么让双方都能获益？",
		Summary: "即使一方在所有产品上都更高效，按机会成本分工仍能扩大总产出。",
		Minutes: 3, Rationale: "经典贸易理论，在标准假设下结论一致。",
		Lead: "比较优势常被误读成「谁更擅长谁生产」，它真正比较的是：为了多生产一件东西，你必须放弃多少别的产出。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeConsensus, "按机会成本分工可以提高总产出。"},
			{domain.GradeContested, "现实中分配效应与调整成本会改变谁受益。"},
		},
		Sources: []string{
			"Ricardo, D. (1817). On the Principles of Political Economy and Taxation. John Murray.",
			"Krugman, P., Obstfeld, M. & Melitz, M. (2018). International Economics: Theory and Policy. Pearson.",
		},
	},
	{
		No: 54, Grade: domain.GradeVerified, Discipline: "材料科学", SubTopic: "二维材料",
		Title:   "石墨烯为什么被称为「最强材料」？",
		Summary: "单原子层的碳晶格同时具备极高的强度、导电性与导热性，但宏观应用仍受制于制备成本。",
		Minutes: 4, Rationale: "力学与电学性质有大量独立实验重复验证。",
		Lead: "把石墨一层层剥到只剩一个原子厚，得到的就是石墨烯：它既是最薄的已知材料，也是强度最高的材料之一。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeVerified, "单层石墨烯的杨氏模量与断裂强度远超钢材。"},
			{domain.GradeConsensus, "高质量大面积制备仍是产业化瓶颈。"},
		},
		Sources: []string{
			"Novoselov, K. S. et al. (2004). Electric field effect in atomically thin carbon films. Science, 306(5696), 666–669.",
			"Lee, C. et al. (2008). Measurement of the elastic properties and intrinsic strength of monolayer graphene. Science, 321(5887), 385–388.",
		},
	},
	{
		No: 55, Grade: domain.GradeContested, Discipline: "心理学", SubTopic: "教育干预",
		Title:   "「成长型思维」干预真的能提升成绩吗？",
		Summary: "小规模实验效果显著，大规模重复实验的效应量却明显缩小，且高度依赖实施环境。",
		Minutes: 5, Rationale: "重复实验结果不一致，效应量存在实质分歧，标为争议。",
		Lead: "「夸努力不夸聪明」曾是最流行的教育建议之一，但当研究者把实验规模放大后，效果变得没那么确定。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeVerified, "短时思维干预可以改变部分学生的信念。"},
			{domain.GradeContested, "对总体学业成绩的长期提升幅度仍不确定。"},
		},
		Sources: []string{
			"Sisk, V. F. et al. (2018). To what extent and under which circumstances are growth mind-sets important to academic achievement? Psychological Science, 29(4), 549–571.",
			"Yeager, D. S. et al. (2019). A national experiment reveals where a growth mindset improves achievement. Nature, 573, 364–369.",
		},
	},
	{
		No: 56, Grade: domain.GradeSpeculative, Discipline: "物理学", SubTopic: "量子引力",
		Title:   "量子引力理论为什么至今难以被检验？",
		Summary: "候选理论所需的特征能量远超现有对撞机，可观测信号多来自宇宙学边缘。",
		Minutes: 5, Rationale: "理论尚未统一，实验检验缺少直接证据，标为推测。",
		Lead: "把引力和量子力学放进同一个方程，是过去一个世纪最难的问题之一；更难的是，如何用实验判断哪个版本是对的。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeSpeculative, "原初引力波可能提供量子引力的早期宇宙证据。"},
			{domain.GradeContested, "圈量子引力与弦论都缺少决定性的实验判别。"},
		},
		Sources: []string{
			"Carlip, S. (2001). Quantum gravity: a progress report. Reports on Progress in Physics, 64(8), 885–942.",
			"Rovelli, C. (2004). Quantum Gravity. Cambridge University Press.",
		},
	},
	{
		No: 57, Grade: domain.GradeLegend, Discipline: "科学史", SubTopic: "发明传说",
		Title:   "特斯拉的「死光」到底是武器还是传说？",
		Summary: "相关手稿与专利描述模糊，后世实验从未复现出可用的定向能武器。",
		Minutes: 4, Rationale: "仅存传闻、报刊与零散手稿，缺少可复现证据，标为传说。",
		Lead: "特斯拉晚年多次向媒体提到一种能击落飞机的「死光」，但他从未公开完整原理，也没有留下可运行的样机。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeLegend, "「死光」没有可验证的原型或公开技术细节。"},
		},
		Sources: []string{
			"Seifer, M. J. (1996). Wizard: The Life and Times of Nikola Tesla. Citadel Press.",
			"Cheney, M. (1981). Tesla: Man Out of Time. Prentice Hall.",
		},
	},
	{
		No: 58, Grade: domain.GradeFiction, Discipline: "科幻研究", SubTopic: "影视设定",
		Title:   "《星际穿越》里的时间膨胀在物理上成立吗？",
		Summary: "强引力场附近时间变慢是广义相对论的结论，影片的夸张之处在于效应量级。",
		Minutes: 4, Rationale: "明确虚构作品设定，其中物理部分有真实理论依据。",
		Lead: "米勒星球上一小时等于地球七年，这个设定让很多观众第一次直观感受到「引力会拖慢时间」。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeFiction, "影片对时间膨胀的呈现经过艺术放大。"},
			{domain.GradeVerified, "强引力场中的时间膨胀已被实验与观测证实。"},
		},
		Sources: []string{
			"Thorne, K. S. (2014). The Science of Interstellar. W. W. Norton & Company.",
			"Nolan, C. (Director) (2014). Interstellar [Film]. Paramount Pictures.",
		},
	},
	{
		No: 59, Grade: domain.GradeConsensus, Discipline: "生物学", SubTopic: "细胞演化",
		Title:   "线粒体曾经是独立的细菌吗？",
		Summary: "内共生学说认为线粒体源自被宿主细胞吞噬的细菌，基因组与膜结构的证据高度一致。",
		Minutes: 4, Rationale: "分子系统学与细胞生物学证据方向一致，属主流共识。",
		Lead: "线粒体有自己的 DNA、双层膜和类似细菌的核糖体，这些特征共同指向一个结论：它曾经是自由生活的细菌。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeVerified, "线粒体基因组与 α-变形菌关系最近。"},
			{domain.GradeConsensus, "内共生是解释真核细胞起源的主流框架。"},
		},
		Sources: []string{
			"Margulis, L. (1970). Origin of Eukaryotic Cells. Yale University Press.",
			"Lane, N. (2015). The Vital Question: Energy, Evolution, and the Origins of Complex Life. W. W. Norton & Company.",
		},
	},
	{
		No: 60, Grade: domain.GradeVerified, Discipline: "公共卫生", SubTopic: "疫苗",
		Title:   "HPV 疫苗为什么能显著降低宫颈癌风险？",
		Summary: "疫苗阻断高危型人乳头瘤病毒感染，而持续感染正是宫颈癌的主要前因。",
		Minutes: 4, Rationale: "随机对照试验与长期队列研究结论一致。",
		Lead: "宫颈癌几乎是唯一一种可以靠疫苗大幅预防的癌症，前提是在感染高危型 HPV 之前完成接种。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeVerified, "接种 HPV 疫苗可显著降低高危型感染与癌前病变。"},
			{domain.GradeConsensus, "越早接种，保护效果越好。"},
		},
		Sources: []string{
			"Villa, L. L. et al. (2005). Prophylactic quadrivalent human papillomavirus vaccine in young women. The Lancet Oncology, 6(5), 271–278.",
			"WHO (2022). Cervical cancer elimination initiative: global strategy. World Health Organization.",
		},
	},
	{
		No: 61, Grade: domain.GradeContested, Discipline: "考古学", SubTopic: "古埃及",
		Title:   "吉萨金字塔是奴隶建造的吗？",
		Summary: "工人村落、面包房与医学遗骸等证据支持「有组织的工匠队伍」，但具体用工制度仍有争议。",
		Minutes: 5, Rationale: "主流证据指向雇佣/徭役工匠，但人口规模与组织方式仍有分歧。",
		Lead: "希罗多德笔下的金字塔由十万奴隶建成，而考古现场发现的工人营地与面包房，给出了另一种更日常的图景。",
		Conclusion: []struct {
			Grade domain.Grade
			Text  string
		}{
			{domain.GradeVerified, "金字塔附近存在成规模的工人聚落与供给体系。"},
			{domain.GradeContested, "工匠与强制劳役的具体比例仍无定论。"},
		},
		Sources: []string{
			"Lehner, M. (1997). The Complete Pyramids. Thames & Hudson.",
			"Tallet, P. (2017). Les papyrus de la mer Rouge I: Le journal de Merer. Institut français d'archéologie orientale.",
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

// publishedCardScanLimit 一次预取已发布卡的上限。演示内容总共几十张，
// 取一个足够大的值即可避免分页；真正超限时仍会退化为逐卡 GetCard，语义不变。
const publishedCardScanLimit = 1 << 16

// Load 写入演示数据。bizDate 为今日池所属业务日期。
//
// 逐卡幂等补齐，而不是「库里有卡就整体跳过」：这样已有部署从 5 张扩容到 20 张时，
// 重启即可补进新卡与新池条目，同时不会重复插入已存在的卡（card_no 唯一约束）。
//
// 性能：store.Repo 目前没有批量写/事务抽象，因此先做低风险的「批量预读」优化：
//   - 一次 PublishedCards 拿到已发布卡的 (card_no → id)，稳态重启不再逐卡 GetCard；
//   - 一次 DailyPool 拿到当天池，同一天重复启动不再逐卡 IsCardPooled。
//
// 跨天时当天池为空，仍会对每张卡做一次 IsCardPooled，以保持「同一张卡不能进第二天池」
// 的现有语义（唯一约束是最终兜底，不把唯一冲突静默吞掉）。
func Load(ctx context.Context, repo store.Seeder, bizDate string) error {
	published, err := repo.PublishedCards(ctx, nil, 0, publishedCardScanLimit)
	if err != nil {
		return fmt.Errorf("scan published cards: %w", err)
	}
	known := make(map[int32]int64, len(published))
	for _, c := range published {
		known[c.CardNo] = c.ID
	}
	pool, err := repo.DailyPool(ctx, bizDate)
	if err != nil {
		return fmt.Errorf("scan daily pool: %w", err)
	}
	pooledToday := make(map[int64]bool, len(pool))
	for _, entry := range pool {
		pooledToday[entry.CardID] = true
	}

	for i, spec := range todayPool {
		cardID, err := ensureCardCached(ctx, repo, spec, domain.CardApproved, known)
		if err != nil {
			return fmt.Errorf("seed card %d: %w", spec.No, err)
		}
		if pooledToday[cardID] {
			continue
		}
		pooled, err := repo.IsCardPooled(ctx, cardID)
		if err != nil {
			return fmt.Errorf("check pooled card %d: %w", spec.No, err)
		}
		if pooled {
			continue
		}
		if err := repo.PutPoolEntry(ctx, bizDate, int16(i+1), cardID, 1); err != nil {
			return fmt.Errorf("pool entry %d: %w", spec.No, err)
		}
	}
	// 日切发布：没有这一步池恒为空（BUG-1）
	if _, err := repo.PublishPool(ctx, bizDate); err != nil {
		return fmt.Errorf("publish pool: %w", err)
	}
	for _, spec := range historicalCards {
		if _, err := ensureCardCached(ctx, repo, spec, domain.CardPublished, known); err != nil {
			return fmt.Errorf("seed historical %d: %w", spec.No, err)
		}
	}
	return nil
}

// ensureCardCached 与 ensureCard 语义相同，但优先使用批量预取的 card_no → id。
// 预取只覆盖已发布卡；插到一半中断产生的 approved/scheduled 卡仍走 GetCard 兜底。
func ensureCardCached(ctx context.Context, repo store.Seeder, spec cardSpec, status domain.CardStatus, known map[int32]int64) (int64, error) {
	if id, ok := known[spec.No]; ok {
		return id, nil
	}
	card, err := repo.GetCard(ctx, spec.No)
	if err == nil {
		known[spec.No] = card.ID
		return card.ID, nil
	}
	if !errors.Is(err, domain.ErrCardNotFound) {
		return 0, err
	}
	id, err := insertCard(repo, spec, status)
	if err != nil {
		return 0, err
	}
	known[spec.No] = id
	return id, nil
}

// ensureCard 卡号不存在时插入完整卡片；已存在则直接复用，返回其 ID。
func ensureCard(ctx context.Context, repo store.Seeder, spec cardSpec, status domain.CardStatus) (int64, error) {
	card, err := repo.GetCard(ctx, spec.No)
	if err == nil {
		return card.ID, nil
	}
	if !errors.Is(err, domain.ErrCardNotFound) {
		return 0, err
	}
	return insertCard(repo, spec, status)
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
