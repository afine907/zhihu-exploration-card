import { useRef } from 'react'
import { motion } from 'motion/react'
import type { DrawnCard } from '../api/types'
import { GradeBadge } from './GradeBadge'

/**
 * 当日已抽卡组条（技术方案 2.2 / 2.6.6）。
 *
 * 交互稿没有这个形态（稿内今日页永远只有一张卡），是「不限次数抽卡」改动新增的组件。
 * 视觉语言完全复用卡片库条目：纸质白面 + 1px outline + lg 圆角，不另开一套。
 * 顺序严格按抽到的先后（drawnAt 升序），让「牌」有时间叙事。
 *
 * compact 是移动端一屏布局专用：标题单行、隐藏「点按继续阅读」，
 * 把卡组条高度压到 ~100px，避免抽第一张后页面重新出现滚动。
 */

interface Props {
  cards: DrawnCard[]
  /** 回传卡号与该条目的矩形，供阅读页 Overlay 从条目位置展开。 */
  onPick: (cardNo: number, origin?: DOMRect) => void
  activeCardNo?: number
  compact?: boolean
}

export function DrawnCardsStrip({ cards, onPick, activeCardNo, compact = false }: Props) {
  const listRef = useRef<HTMLUListElement>(null)

  function scrollStrip(dir: -1 | 1) {
    listRef.current?.scrollBy({ left: dir * 300, behavior: 'smooth' })
  }

  if (cards.length === 0) return null

  // 移动端一屏模式：不用 132px 的迷你卡（会吃掉 ~100px 高度），
  // 改成 44px 高的单行 chip，既保留可点性与卡号/标题，又把高度压到 ~80px。
  if (compact) {
    return (
      <section aria-label="今日卡组" className="w-full">
        <div className="mb-space-4 flex items-center px-space-4">
          <h2 className="font-caption text-caption text-on-surface-variant">
            今日卡组 {cards.length} 张
          </h2>
        </div>
        <ul className="flex snap-x gap-space-8 overflow-x-auto pb-space-4">
          {cards.map((c, i) => {
            const active = c.cardNo === activeCardNo
            return (
              <motion.li
                key={c.cardNo}
                className="snap-start"
                initial={{ opacity: 0, x: 14 }}
                animate={{ opacity: 1, x: 0 }}
                transition={{ duration: 0.22, delay: Math.min(i, 6) * 0.025, ease: [0.22, 1, 0.36, 1] }}
              >
                <button
                  type="button"
                  onClick={(e) => onPick(c.cardNo, e.currentTarget.getBoundingClientRect())}
                  aria-label={`${c.cardNoLabel} ${c.title}`}
                  aria-current={active ? 'true' : undefined}
                  className={[
                    'flex min-h-[44px] w-[210px] items-center gap-space-8 rounded-md border px-space-8',
                    'poker-card-paper text-left transition-colors duration-state-change',
                    active ? 'border-zhihu-blue' : 'border-outline',
                  ].join(' ')}
                >
                  <span className="shrink-0 font-caption text-caption tabular-nums text-on-surface-variant">
                    {c.cardNoLabel}
                  </span>
                  <span className="line-clamp-1 flex-1 font-body text-body-sm text-on-surface">
                    {c.title}
                  </span>
                  <GradeBadge grade={c.grade} />
                </button>
              </motion.li>
            )
          })}
        </ul>
      </section>
    )
  }

  return (
    <section aria-label="今日卡组" className="w-full">
      <div className="mb-space-8 flex items-center justify-between px-space-4">
        <h2 className="font-caption text-caption text-on-surface-variant">
          今日卡组 {cards.length} 张
        </h2>
        {cards.length > 4 && (
          <div className="flex items-center gap-space-4">
            <button
              type="button"
              aria-label="向前浏览卡组"
              onClick={() => scrollStrip(-1)}
              className="flex h-6 w-6 items-center justify-center rounded-md border border-outline bg-surface text-on-surface-variant transition-colors duration-state-change hover:border-zhihu-blue hover:text-zhihu-blue"
            >
              <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="M7.5 2.5 4 6l3.5 3.5" />
              </svg>
            </button>
            <button
              type="button"
              aria-label="向后浏览卡组"
              onClick={() => scrollStrip(1)}
              className="flex h-6 w-6 items-center justify-center rounded-md border border-outline bg-surface text-on-surface-variant transition-colors duration-state-change hover:border-zhihu-blue hover:text-zhihu-blue"
            >
              <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="M4.5 2.5 8 6l-3.5 3.5" />
              </svg>
            </button>
          </div>
        )}
      </div>

      <ul ref={listRef} className="flex snap-x gap-space-12 overflow-x-auto pb-space-8">
        {cards.map((c, i) => {
          const active = c.cardNo === activeCardNo
          return (
            <motion.li
              key={c.cardNo}
              className="snap-start"
              initial={{ opacity: 0, x: 18, scale: 0.96 }}
              animate={{ opacity: 1, x: 0, scale: 1 }}
              transition={{ duration: 0.24, delay: Math.min(i, 6) * 0.03, ease: [0.22, 1, 0.36, 1] }}
            >
              <button
                type="button"
                onClick={(e) => onPick(c.cardNo, e.currentTarget.getBoundingClientRect())}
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
            </motion.li>
          )
        })}
      </ul>
    </section>
  )
}
