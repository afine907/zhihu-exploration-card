import type { Grade } from '../api/types'
import { GradeBadge } from './GradeBadge'

/**
 * 六级可信度图例（交互稿 web_desktop_demo 右列专有，移动端不展示）。
 * 作用：让用户建立「图形 = 可信度」的认知，而不是依赖颜色记忆。
 */

const ITEMS: { grade: Grade; desc: string }[] = [
  { grade: 'verified', desc: '有可重复实验或实证支持' },
  { grade: 'consensus', desc: '学界主流共识' },
  { grade: 'contested', desc: '存在实质分歧' },
  { grade: 'speculative', desc: '合理推演，缺直接证据' },
  { grade: 'legend', desc: '历史记载或口述，难以证实' },
  { grade: 'fiction', desc: '明确的虚构作品设定' },
]

export function GradeLegend() {
  return (
    <section
      aria-label="认知分级图例"
      className="rounded-xl border border-outline bg-surface-card px-space-24 py-space-16"
    >
      <h2 className="font-headline text-title-sm text-on-surface">认知分级</h2>
      <ul className="mt-space-12 flex flex-col gap-space-12">
        {ITEMS.map((it) => (
          <li key={it.grade} className="flex items-start gap-space-8">
            <GradeBadge grade={it.grade} />
            <span className="pt-space-4 font-caption text-caption text-on-surface-variant">
              {it.desc}
            </span>
          </li>
        ))}
      </ul>
    </section>
  )
}
