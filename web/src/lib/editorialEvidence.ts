import type { Grade } from '../api/types'

export interface EditorialEvidenceNote {
  kind: 'speculative' | 'legend'
  chapter: number
  detail: string
}

// 对应内容稿 NO.101–115。只标当前正文或图解中实际出现的内容。
const notes: Partial<Record<string, EditorialEvidenceNote>> = {
  '03': { kind: 'speculative', chapter: 3, detail: '耐受实验有物种和条件限制。「杀不死」是从这些结果作出的过度推断。' },
  '06': { kind: 'speculative', chapter: 3, detail: '彩绘残迹和颜料检测能确认秦俑曾有彩绘，单尊陶俑原有的完整配色仍有待确定。' },
  '09': { kind: 'speculative', chapter: 3, detail: '残留颜料能支持部分颜色。缺少残迹的位置，其配色属于研究性复原。' },
  '10': { kind: 'speculative', chapter: 3, detail: '浅色石灰岩外包层有实物和考古资料支持。塔尖如何装饰仍有不确定性。' },
  '12': { kind: 'legend', chapter: 3, detail: '本文对照旧纪录片传播的「旅鼠集体自杀」版本。' },
  '13': { kind: 'legend', chapter: 1, detail: '本文对照「人类只开发了 10% 的大脑」这一流传版本。' },
  '14': { kind: 'legend', chapter: 2, detail: '本文对照「金鱼记忆只有七秒」这一流传版本。' },
  '15': { kind: 'legend', chapter: 1, detail: '本文对照课本式的「舌尖甜、两侧酸、舌根苦」版本。' },
  '18': { kind: 'speculative', chapter: 3, detail: '不同温度、速度、材料与接触面积会改变各机制的相对贡献。' },
  '21': { kind: 'speculative', chapter: 3, detail: '驿传制度有史料依据。程限、里制和实际速度须按朝代与路线核对。' },
  '22': { kind: 'speculative', chapter: 3, detail: '法律与市场记录可说明历史背景。点牛肉的文学表达仍有不同解释。' },
  '29': { kind: 'speculative', chapter: 3, detail: '不同情境都可能出现呼噜。其安抚机制与因果关系仍待研究。' },
}

function isIllustratedEvidenceIssue(issue: string | undefined): issue is string {
  return issue !== undefined && /^(0[1-9]|1[0-5])$/.test(issue)
}

export function getEditorialEvidenceNote(issue: string | undefined) {
  return issue ? notes[issue] : undefined
}

// 旧库的插画卡没有逐卡分级。按刊号补齐与种子内容一致的封面分级。
const coverGrades: Partial<Record<string, Grade>> = {
  '01': 'consensus',
  '09': 'speculative',
  '10': 'speculative',
  '11': 'consensus',
  '12': 'legend',
  '13': 'consensus',
  '15': 'consensus',
}

export function getEditorialCoverGrade(issue: string | undefined, fallback: Grade): Grade {
  return isIllustratedEvidenceIssue(issue) ? coverGrades[issue] ?? 'verified' : fallback
}
