import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { api, ApiError } from '../api/client'
import type { TodayView } from '../api/types'
import { DrawnCardsStrip } from '../components/DrawnCardsStrip'
import { Card3DScene, CardBack, CardFace, CardStackLayers } from '../components/ExplorationCard'
import { GradeLegend } from '../components/GradeLegend'
import { useDrawRitual } from '../features/today/useDrawRitual'
import { useReducedMotion } from '../features/today/useReducedMotion'

/** 业务日期 YYYY-MM-DD → 稿内展示格式 2026.12.04（设计系统 tabular-nums + 点分隔） */
function formatBizDate(iso: string): string {
  return iso.split('-').join('.')
}

/**
 * 今日页（交互稿 today_draw_mobile_375_812 / today_draw_web_1440_1024）。
 *
 * 布局：<1024px 单列移动版；≥1024px 双列（卡台 + 仪式说明/分级图例），
 * 与 Web 稿 grid-cols-[380px_1fr] 对应，绝不是拉伸的移动版。
 */

function Skeleton() {
  return (
    <div className="mx-auto flex w-full max-w-[375px] flex-col items-center px-space-24 py-space-32">
      <div className="h-6 w-28 animate-pulse rounded-md bg-outline" />
      <div className="mt-space-12 h-4 w-40 animate-pulse rounded-md bg-outline" />
      {/* 锁定卡台尺寸，CLS=0 */}
      <div className="mt-space-32 h-[330px] w-[240px] animate-pulse rounded-lg bg-outline" />
      <div className="mt-space-32 h-12 w-full animate-pulse rounded-md bg-outline" />
    </div>
  )
}

export function TodayPage() {
  const [today, setToday] = useState<TodayView | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const motion = useReducedMotion()
  const navigate = useNavigate()

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      setToday(await api.today())
    } catch (e) {
      setError(e instanceof ApiError ? e.message : '今日卡组暂时取不到')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => { void load() }, [load])

  // 应用内开关挂到根节点，供 .reduced-motion 级联
  useEffect(() => {
    document.documentElement.classList.toggle('reduced-motion', motion.manual)
  }, [motion.manual])

  if (loading) return <Skeleton />

  if (error || !today) {
    return (
      <div className="mx-auto flex min-h-screen w-full max-w-[375px] flex-col items-center justify-center gap-space-16 px-space-24 text-center">
        <p className="font-body text-body-md text-on-surface">{error ?? '今日卡组暂时取不到'}</p>
        <button type="button" onClick={() => void load()}
          className="min-h-[44px] rounded-md bg-zhihu-blue px-space-24 font-label text-label-md text-on-primary transition-colors duration-state-change hover:bg-primary">
          重试
        </button>
      </div>
    )
  }

  return (
    <TodayContent
      today={today}
      setToday={setToday}
      reduced={motion.reduced}
      manual={motion.manual}
      setManual={motion.setManual}
      onExpand={(no) => navigate(`/today/reading/${no}`)}
      reload={load}
    />
  )
}

interface ContentProps {
  today: TodayView
  setToday: (v: TodayView) => void
  reduced: boolean
  manual: boolean
  setManual: (v: boolean) => void
  onExpand: (cardNo: number) => void
  reload: () => Promise<void>
}

function TodayContent({ today, setToday, reduced, manual, setManual, onExpand, reload }: ContentProps) {
  const ritual = useDrawRitual({
    today,
    draw: ({ idemKey }) => api.draw(idemKey),
    reduced: () => reduced,
  })

  useEffect(() => { setToday(ritual.today) }, [ritual.today, setToday])

  const { phase } = ritual
  const view = ritual.today
  const focused = view.justDrawn
    ? view.drawnCards.find((c) => c.cardNo === view.justDrawn!.cardNo)
    : view.drawnCards[view.drawnCards.length - 1]

  if (view.drawState === 'not_ready') {
    return (
      <div className="mx-auto flex min-h-screen w-full max-w-[375px] flex-col items-center justify-center gap-space-12 px-space-24 text-center">
        <h1 className="font-headline text-headline-md text-on-surface">今日卡组正在编排中</h1>
        <p className="font-body text-body-sm text-on-surface-variant">
          下次更新 {new Date(view.nextReadyAt ?? view.nextResetAt).toLocaleString('zh-CN')}
        </p>
        <button type="button" onClick={() => void reload()}
          className="mt-space-8 min-h-[44px] rounded-md border border-outline px-space-24 font-label text-label-md text-primary-text">
          重新检查
        </button>
      </div>
    )
  }

  const exhausted = phase === 'exhausted' || view.remaining <= 0

  return (
    <div className="mx-auto flex w-full max-w-[375px] flex-col px-space-24 pb-space-24 pt-space-24 lg:max-w-[1040px] lg:px-space-32">
      <div className="flex flex-col lg:grid lg:grid-cols-[380px_1fr] lg:gap-space-32">
        {/* ---------- 左：卡台 ---------- */}
        <div className="flex flex-col">
          {/* 头部：左对齐标题 + 右侧控件（交互稿 today_draw_mobile header 结构） */}
          <header className="flex items-start justify-between gap-space-12">
            <div>
              <h1 className="font-headline text-title-sm text-on-surface">今日探索卡</h1>
              <p className="mt-space-4 font-caption text-caption tabular-nums text-on-surface-variant">
                {formatBizDate(view.bizDate)} · 每日卡组
              </p>
            </div>

            <div className="flex shrink-0 flex-col items-end gap-space-8">
              <button
                type="button"
                onClick={() => setManual(!manual)}
                aria-pressed={manual}
                className={[
                  'inline-flex min-h-[32px] items-center rounded-md border px-space-8',
                  'font-caption text-caption transition-colors duration-state-change',
                  manual
                    ? 'border-zhihu-blue bg-zhihu-blue-tint text-primary-text'
                    : 'border-outline bg-surface-card text-on-surface-variant hover:border-outline-strong',
                ].join(' ')}
              >
                {manual ? '已减弱动态' : '减弱动态'}
              </button>

              {/* 跳过动画：稿内常驻可见；reduced-motion 下无动画可跳，不渲染 */}
              {!reduced && view.remaining > 0 && (
                <button
                  type="button"
                  onClick={ritual.requestSkip}
                  className="inline-flex min-h-[44px] items-center px-space-4 font-caption text-caption text-primary-text underline underline-offset-2"
                >
                  跳过动画 / Skip
                </button>
              )}
            </div>
          </header>

          {/* 三态指示（交互稿关键帧 chip 行） */}
          <ul
            aria-label="抽卡状态"
            className="mt-space-16 flex items-center justify-center gap-space-8 lg:justify-start"
          >
            {([
              ['牌堆待抽', view.drawnCount === 0 && phase !== 'flipping'],
              ['翻转中态', phase === 'flipping'],
              ['今日落定', view.drawnCount > 0 && phase !== 'flipping'],
            ] as [string, boolean][]).map(([label, active]) => (
              <li key={label}>
                <span
                  aria-current={active ? 'true' : undefined}
                  className={[
                    'inline-flex min-h-[48px] items-center rounded-md border px-space-12 py-space-4',
                    'font-caption text-caption transition-colors duration-state-change',
                    active
                      ? 'border-zhihu-blue bg-zhihu-blue-tint text-primary-text'
                      : 'border-outline bg-surface-card text-on-surface-variant',
                  ].join(' ')}
                >
                  {label}
                </span>
              </li>
            ))}
          </ul>

          <div className="mt-[78px] flex flex-col items-center">
            <div className="relative flex h-[368px] w-[276px] items-center justify-center lg:h-[476px] lg:w-[360px]">
              {!exhausted && !focused && <CardStackLayers count={view.remaining} />}

              <Card3DScene
                flipping={phase === 'flipping'}
                showBack={!focused}
                className="z-10 h-[368px] w-[256px] lg:h-[476px] lg:w-[340px]"
              >
                {focused ? (
                  <CardFace card={focused} onOpen={() => onExpand(focused.cardNo)} className="h-full w-full" />
                ) : (
                  <>
                    {/* 未抽卡：正面占位（不可见，由 backface 控制），背面展示牌堆 */}
                    <div className="poker-card-paper card-face h-full w-full rounded-lg border border-outline" />
                    <CardBack
                      cardNoLabel={view.cardBack.cardNoLabel}
                      brandMark="ZHIHU"
                      onDraw={ritual.canDraw ? () => void ritual.onDraw() : undefined}
                    />
                  </>
                )}
              </Card3DScene>
            </div>

          </div>

          {/* ---------- 卡组条（移动端）---------- */}
          {/* 必须紧贴卡台下方：原先放在页面末尾时 top=792 越过 812 视口线，
       用户抽完卡看不到刚抽到的卡组，也点不进阅读页（BUG-8）。
       桌面端由右侧 aside 渲染同一组件，此处 lg:hidden 互斥。 */}
   <div className={`lg:hidden ${view.drawnCards.length > 0 ? 'mt-space-16' : 'hidden'}`}>
     <DrawnCardsStrip cards={view.drawnCards} onPick={onExpand} activeCardNo={focused?.cardNo} />
          </div>

          {/* ---------- CTA ---------- */}
   <div className={`flex flex-col gap-space-8 lg:mt-[78px] ${
            view.drawnCards.length > 0 ? 'mt-space-24' : 'mt-[78px]'
          }`}>
            {phase === 'error' ? (
              <button type="button" onClick={() => void ritual.retry()}
                className="mx-auto min-h-[48px] w-full max-w-[325px] rounded-md bg-zhihu-blue px-space-24 font-label text-label-md text-on-primary transition-colors duration-state-change hover:bg-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zhihu-blue focus-visible:ring-offset-2">
                重试抽卡
              </button>
            ) : exhausted ? (
              <button type="button" disabled aria-disabled="true"
                className="mx-auto min-h-[48px] w-full max-w-[325px] cursor-not-allowed rounded-md border border-outline bg-surface px-space-24 font-label text-label-md text-grade-legend">
                今日 {view.poolSize}/{view.poolSize} 已抽完
              </button>
            ) : (
              <button type="button" onClick={() => void ritual.onDraw()} disabled={!ritual.canDraw}
                aria-busy={phase === 'flipping'}
                className="mx-auto min-h-[48px] w-full max-w-[325px] rounded-md bg-zhihu-blue px-space-24 font-label text-label-md text-on-primary transition-colors duration-state-change hover:bg-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zhihu-blue focus-visible:ring-offset-2 disabled:opacity-60">
                {view.drawnCount === 0 ? "抽今日卡 / Draw today's card" : `再抽一张（剩 ${view.remaining}）`}
              </button>
            )}
            <p className="text-center font-caption text-caption text-on-surface-variant">
              {exhausted
                ? `今日卡组已抽完 · ${new Date(view.nextResetAt).toLocaleString('zh-CN')} 更新`
                : `每日 ${view.poolSize} 张 · 已抽 ${view.drawnCount}/${view.poolSize}，抽完明日更新`}
            </p>
          </div>
        </div>

        {/* ---------- 右：卡组条 + 仪式说明 + 分级图例（Web 专属列） ---------- */}
        <aside className="mt-space-24 flex flex-col gap-space-24 lg:mt-0">
   <div className="hidden lg:block">
     <DrawnCardsStrip cards={view.drawnCards} onPick={onExpand} activeCardNo={focused?.cardNo} />
   </div>

          <section className="hidden rounded-xl border border-outline bg-surface-card p-space-24 lg:block">
            <h2 className="font-headline text-title-sm text-on-surface">今日仪式</h2>
            <p className="mt-space-8 font-body text-body-sm text-on-surface-variant">
              每天一组经过事实核查的知识卡片，抽完即止，不设无限信息流。
            </p>
            <p className="mt-space-12 font-caption text-caption text-on-surface-variant">
              卡片按六级可信度标注，颜色与图形同时表意。
            </p>
          </section>

          <div className="hidden lg:block">
            <GradeLegend />
          </div>
        </aside>
      </div>
    </div>
  )
}
