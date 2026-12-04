import type { Grade } from '../api/types'

/**
 * 六级认知分级徽章。
 *
 * 设计系统硬约束：icon + 文本 + 色三件套，颜色绝不单独表意。
 * icon 形状固定（灰度截图下仍可区分）：
 *   实证/共识 = 实心方，争议 = 空心方（1.75 描边），推测 = 虚线方，
 *   传说 = 波浪，虚构 = 斜条。
 * 分级色只允许出现在徽章内部，不得用作页面主题或卡片底色。
 */

interface Props {
  grade: Grade
  size?: 'sm' | 'md'
}

/** 分级 → Tailwind 文字色类（令牌来自 tailwind.config 的 grade-* ） */
const GRADE_TEXT: Record<Grade, string> = {
  verified: 'text-grade-verified',
  consensus: 'text-grade-consensus',
  contested: 'text-grade-contested',
  speculative: 'text-grade-speculative',
  legend: 'text-grade-legend',
  fiction: 'text-grade-fiction',
}

const GRADE_LABEL: Record<Grade, string> = {
  verified: '实证',
  consensus: '共识',
  contested: '争议',
  speculative: '推测',
  legend: '传说',
  fiction: '虚构',
}

function GradeIcon({ grade }: { grade: Grade }) {
  const cls = `${GRADE_TEXT[grade]} shrink-0`
  switch (grade) {
    case 'verified':
    case 'consensus':
      return (
        <svg className={cls} width="10" height="10" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <rect x="1.5" y="1.5" width="9" height="9" rx="1.5" fill="currentColor" />
        </svg>
      )
    case 'contested':
      return (
        <svg className={cls} width="10" height="10" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <rect x="1.75" y="1.75" width="8.5" height="8.5" rx="1.5" stroke="currentColor" strokeWidth="1.75" />
        </svg>
      )
    case 'speculative':
      return (
        <svg className={cls} width="10" height="10" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <rect
            x="1.75" y="1.75" width="8.5" height="8.5" rx="1.5"
            stroke="currentColor" strokeWidth="1.5" strokeDasharray="2 1.6"
          />
        </svg>
      )
    case 'legend':
      return (
        <svg className={cls} width="10" height="10" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <path d="M1 7c1.6-3 3.4-3 5 0s3.4 3 5 0" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
        </svg>
      )
    case 'fiction':
      return (
        <svg className={cls} width="10" height="10" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <rect x="1.75" y="1.75" width="8.5" height="8.5" rx="1.5" stroke="currentColor" strokeWidth="1.4" />
          <path d="M2.5 9.5 9.5 2.5" stroke="currentColor" strokeWidth="1.4" />
        </svg>
      )
  }
}

export function GradeBadge({ grade, size = 'sm' }: Props) {
  const pad = size === 'sm' ? 'px-space-8 py-space-4' : 'px-space-12 py-space-8'
  return (
    <span
      data-grade={grade}
      className={`inline-flex items-center gap-space-4 rounded-md border border-outline bg-surface font-caption text-caption ${pad}`}
    >
      <GradeIcon grade={grade} />
      <span className="text-on-surface">{GRADE_LABEL[grade]}</span>
    </span>
  )
}
