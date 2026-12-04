import type { DrawnCard } from '../api/types'
import { GradeBadge } from './GradeBadge'

/**
 * 当日已抽卡组条（技术方案 2.2 / 2.6.6）。
 *
 * 交互稿没有这个形态（稿内今日页永远只有一张卡），是「不限次数抽卡」改动新增的组件。
 * 视觉语言完全复用卡片库条目：纸质白面 + 1px outline + lg 圆角，不另开一套。
 * 顺序严格按抽到的先后（drawnAt 升序），让「牌」有时间叙事。
 */

interface Props {
  cards: DrawnCard[]
  onPick: (cardNo: number) => void
  activeCardNo?: number
}

export function DrawnCardsStrip({ cards, onPick, activeCardNo }: Props) {
  if (cards.length === 0) return null

  return (
    <section aria-label="今日卡组" className="w-full">
      <div className="mb-space-8 flex items-center justify-between px-space-4">
        <h2 className="font-caption text-caption text-on-surface-variant">
          今日卡组 {cards.length} 张
        </h2>
        <span className="font-caption text-caption text-primary-text">点按继续阅读</span>
      </div>

      <ul className="flex snap-x gap-space-12 overflow-x-auto pb-space-8">
        {cards.map((c) => {
          const active = c.cardNo === activeCardNo
          return (
            <li key={c.cardNo} className="snap-start">
              <button
                type="button"
                onClick={() => onPick(c.cardNo)}
                aria-label={`${c.cardNoLabel} ${c.title}`}
                aria-current={active ? 'true' : undefined}
                className={[
                  'ec-strip-item poker-card-paper flex min-h-[44px] w-[132px] flex-col gap-space-4',
                  'rounded-lg border p-space-8 text-left',
                  'transition-colors duration-state-change ease-state-change',
                  'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zhihu-blue',
                  active ? 'border-zhihu-blue' : 'border-outline hover:border-outline-strong',
                ].join(' ')}
              >
                <div className="flex items-center justify-between">
                  <span className="font-caption text-caption tabular-nums text-on-surface-variant">
                    {c.cardNoLabel}
                  </span>
                  <GradeBadge grade={c.grade} />
                </div>

                <p className="line-clamp-2 font-body text-body-sm font-medium text-on-surface">
                  {c.title}
                </p>

                <div className="mt-auto flex items-center gap-space-8 font-caption text-caption text-on-surface-variant">
                  {c.completed && (
                    <span className="inline-flex items-center gap-space-4 text-grade-verified" aria-label="已读">
                      <svg width="10" height="10" viewBox="0 0 12 12" aria-hidden="true" fill="none"
                        stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
                        <path d="M2 6.5 4.8 9 10 3.5" />
                      </svg>
                      已读
                    </span>
                  )}
                  {c.isWithdrawn && <span className="text-grade-contested" aria-label="已下架">已下架</span>}
                  {!c.completed && !c.isWithdrawn && (
                    <span className="tabular-nums">{c.readingMinutes} 分钟</span>
                  )}
                </div>
              </button>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
