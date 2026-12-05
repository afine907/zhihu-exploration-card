import { useCallback, useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { AnimatePresence, motion } from 'motion/react'
import { api, ApiError } from '../api/client'
import type { TodayView } from '../api/types'
import { DrawFx, type DrawFxStage, type FxAnchor } from '../components/DrawFx'
import { Card3DScene, CardBack, CardFace, CardStackLayers } from '../components/ExplorationCard'
import { TrajectoryHint } from '../components/TrajectoryHint'
import { CardFlight, trajectoryTarget, type CardFlightSpec } from '../components/CardFlight'
import { useI18n } from '../lib/i18n'
import { useDrawRitual } from '../features/today/useDrawRitual'
import { useReducedMotion } from '../features/today/useReducedMotion'
import { DRAW_FAST_WINDOW_MS, DRAW_TIMELINE } from '../lib/motion'

/** DOMRect → 可放进 history state 的普通对象 */
function toOrigin(rect?: DOMRect) {
  if (!rect) return undefined
  return { x: rect.x, y: rect.y, width: rect.width, height: rect.height }
}

/**
 * 今日页（交互稿 today_draw_mobile_375_812 / today_draw_web_1440_1024）。
 *
 * 布局：<1024px 单列移动版；≥1024px 卡台居中，标题与账号控件同行。
 * 移动端以「一屏」为目标：根节点用 .today-viewport 锁成可视高度，
 * 卡台吃掉剩余空间并等比缩放，抽卡按钮始终贴在底栏之上。
 */

function Skeleton() {
  return (
    <div className="today-viewport mx-auto flex w-full max-w-[375px] flex-col items-center justify-center px-space-24 py-space-16">
      <div className="h-6 w-28 animate-pulse rounded-md bg-outline" />
      <div className="mt-space-12 h-4 w-40 animate-pulse rounded-md bg-outline" />
      {/* 锁定卡台尺寸，CLS=0 */}
      <div className="mt-space-32 h-[330px] w-[240px] max-h-[45vh] animate-pulse rounded-lg bg-outline" />
      <div className="mt-space-32 h-12 w-full max-w-[325px] animate-pulse rounded-md bg-outline" />
    </div>
  )
}

export function TodayPage() {
  const { t } = useI18n()
  const [today, setToday] = useState<TodayView | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const reduced = useReducedMotion()
  const navigate = useNavigate()
  const location = useLocation()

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

  const onExpand = useCallback((cardNo: number, origin?: DOMRect) => {
    navigate(`/today/reading/${cardNo}`, {
      state: { background: location, origin: toOrigin(origin) },
    })
  }, [navigate, location])

  if (loading) return <Skeleton />

  if (error || !today) {
    return (
      <div className="today-viewport mx-auto flex w-full max-w-[375px] flex-col items-center justify-center gap-space-16 px-space-24 text-center">
        <p className="font-body text-body-md text-on-surface">{t(error ?? '今日卡组暂时取不到')}</p>
        <button type="button" onClick={() => void load()}
          className="min-h-[44px] rounded-md bg-zhihu-blue px-space-24 font-label text-label-md text-on-primary transition-colors duration-state-change hover:bg-primary">
          {t('重试')}
        </button>
      </div>
    )
  }

  return (
    <TodayContent
      today={today}
      setToday={setToday}
      reduced={reduced}
      onExpand={onExpand}
      reload={load}
    />
  )
}

interface ContentProps {
  today: TodayView
  setToday: (v: TodayView) => void
  reduced: boolean
  onExpand: (cardNo: number, origin?: DOMRect) => void
  reload: () => Promise<void>
}

function TodayContent({ today, setToday, reduced, onExpand, reload }: ContentProps) {
  const { t, locale } = useI18n()
  /** 本次抽卡的演出档位在点击那一刻决定（4s 内再抽算连抽，时长压到 1s） */
  const drawModeRef = useRef<keyof typeof DRAW_TIMELINE>('normal')
  const lastSettleRef = useRef(0)

  const ritual = useDrawRitual({
    today,
    draw: ({ idemKey }) => api.draw(idemKey),
    reduced: () => reduced,
    animationMs: () => (reduced ? 0 : DRAW_TIMELINE[drawModeRef.current].total),
  })

  useEffect(() => { setToday(ritual.today) }, [ritual.today, setToday])

  const { phase } = ritual

  // ---------- 抽卡演出时间轴（暗角 → 翻面 → 冲击 → 落定）----------
  const [flip, setFlip] = useState(false)
  const [fxStage, setFxStage] = useState<DrawFxStage>('idle')
  const [burst, setBurst] = useState(0)
  const [anchor, setAnchor] = useState<FxAnchor | null>(null)
  const cardRef = useRef<HTMLDivElement>(null)
  const [flight, setFlight] = useState<CardFlightSpec | null>(null)
  const flightSeq = useRef(0)
  const drawing = useRef(false)
  const finishFlight = useCallback(() => setFlight(null), [])
  useEffect(() => { if (reduced || phase === 'error') setFlight(null) }, [reduced, phase])

  const captureAnchor = useCallback(() => {
    const el = cardRef.current
    if (!el) return
    const r = el.getBoundingClientRect()
    setAnchor({ x: r.x, y: r.y, w: r.width, h: r.height })
  }, [])

  useEffect(() => {
    if (phase !== 'flipping') {
      setFlip(false)
      setFxStage('idle')
      if (phase === 'settled' || phase === 'exhausted') lastSettleRef.current = Date.now()
      return
    }

    const tl = DRAW_TIMELINE[drawModeRef.current]
    setBurst((b) => b + 1)
    if (reduced) return // 减弱动态：不播任何演出，直接落定

    setFxStage(tl.charge > 0 ? 'charge' : 'impact')
    const timers: ReturnType<typeof setTimeout>[] = [
      setTimeout(() => setFlip(true), tl.charge),
      setTimeout(() => {
        captureAnchor()
        setFxStage('impact')
      }, tl.impact),
    ]
    return () => timers.forEach(clearTimeout)
  }, [phase, reduced, captureAnchor])

  const view = ritual.today
  const focused = view.justDrawn
    ? view.drawnCards.find((c) => c.cardNo === view.justDrawn!.cardNo)
    : view.drawnCards[view.drawnCards.length - 1]
  const handleDraw = useCallback((retry = false) => {
    if (drawing.current || !ritual.canDraw) return
    drawing.current = true
    drawModeRef.current = Date.now() - lastSettleRef.current < DRAW_FAST_WINDOW_MS ? 'fast' : 'normal'
    const from = cardRef.current?.querySelector('[data-testid="card-face"]')?.getBoundingClientRect()
    const target = trajectoryTarget()
    const to = (target?.querySelector('svg') ?? target)?.getBoundingClientRect()
    if (!reduced && focused && from?.width && to?.width) {
      setFlight({ id: ++flightSeq.current, card: focused, from, to, duration: drawModeRef.current === 'fast' ? 720 : 900 })
    }
    return (retry ? ritual.retry() : ritual.onDraw()).finally(() => { drawing.current = false })
  }, [focused, reduced, ritual])

  if (view.drawState === 'not_ready') {
    return (
      <div className="today-viewport mx-auto flex w-full max-w-[375px] flex-col items-center justify-center gap-space-12 px-space-24 text-center">
        <h1 className="today-editorial-title">{t('今日卡组正在编排中')}</h1>
        <p className="font-body text-body-sm text-on-surface-variant">
          {t('下次更新 {time}', { time: new Date(view.nextReadyAt ?? view.nextResetAt).toLocaleString(locale === 'zh' ? 'zh-CN' : 'en-US') })}
        </p>
        <button type="button" onClick={() => void reload()}
          className="mt-space-8 min-h-[44px] rounded-md border border-outline px-space-24 font-label text-label-md text-primary-text">
          {t('重新检查')}
        </button>
      </div>
    )
  }

  const exhausted = phase === 'exhausted' || view.remaining <= 0
  const flipping = phase === 'flipping'

  return (
    <div className="today-layout today-viewport mx-auto flex w-full max-w-[375px] flex-col px-space-24 pb-space-16 pt-space-16 lg:mx-auto lg:h-auto lg:max-w-[1040px] lg:px-space-32 lg:pb-0 lg:pt-[40px]">
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        {/* ---------- 卡台 ---------- */}
        <div className="flex min-h-0 flex-1 flex-col">
          {/* 标题。动效跟随系统设置，不提供应用内跳过入口。 */}
          <header className="shrink-0">
            <h1 className="today-editorial-title">{t('今日探索卡')}</h1>
          </header>

          <div className="today-card-stage relative flex min-h-[200px] flex-1 items-center justify-center py-space-8 lg:mx-auto lg:mt-[28px] lg:h-[588px] lg:w-[460px] lg:flex-none lg:py-0">
            <div
              ref={cardRef}
              className="relative flex aspect-[16/23] h-full max-h-[368px] w-auto max-w-full shrink-0 items-center justify-center lg:aspect-auto lg:h-[588px] lg:max-h-none lg:w-[420px]"
            >
              <AnimatePresence>
                {/* 牌堆一直留到揭晓瞬间：抽卡过程中卡背还要盖在新卡面上 */}
                {!exhausted && (!focused || flipping) && <CardStackLayers key={`stack-${view.remaining}`} count={view.remaining} flipping={flipping} />}
              </AnimatePresence>

              <motion.div
                className="relative z-10 h-full w-full"
                animate={
                  reduced
                    ? undefined
                    : flipping
                      ? { y: -8, scale: 1.02 }
                      : { y: 0, scale: 1 }
                }
                transition={{ type: 'spring', stiffness: 300, damping: 24 }}
              >
                {/* 冲击时的卡体抖动：独立一层，避免和上浮的 spring 互相覆盖 */}
                <motion.div
                  className="h-full w-full"
                  animate={
                    reduced || fxStage !== 'impact'
                      ? { x: 0, y: 0 }
                      : { x: [0, -4, 4, -3, 2, 0], y: [0, 3, -3, 2, -1, 0] }
                  }
                  transition={{ duration: 0.2, ease: 'easeOut' }}
                >
                  <Card3DScene
                    flipping={flip}
                    showBack={!focused || flipping}
                    className="h-full w-full"
                  >
                    {focused ? (
                      <motion.div
                        key={focused.cardNo}
                        className="h-full w-full"
                        initial={reduced ? { opacity: 0 } : { opacity: 0, y: 10, scale: 0.98 }}
                        animate={reduced ? { opacity: 1 } : { opacity: 1, y: 0, scale: 1 }}
                        transition={{ duration: 0.32, ease: [0.22, 1, 0.36, 1] }}
                      >
                        <CardFace
                          card={focused}
                          reveal={!flipping || fxStage === 'impact'}
                          onOpen={(origin) => {
                            if (origin) {
                              onExpand(focused.cardNo, origin)
                            } else {
                              onExpand(focused.cardNo)
                            }
                          }}
                          className="h-full w-full"
                        />
                      </motion.div>
                    ) : (
                      /* 未抽卡：正面占位（不可见，由 backface 控制），背面展示牌堆 */
                      <div className="poker-card-paper card-face h-full w-full rounded-lg border border-outline" />
                    )}

                    {/* 卡背在抽卡全程保留，翻面动画结束时才卸掉 —— 否则翻出来的是空白 */}
                    {(!focused || flipping) && (
                      <CardBack
                        cardNoLabel={view.cardBack.cardNoLabel}
                        brandMark="ZHIHU"
                        onDraw={ritual.canDraw ? () => void handleDraw() : undefined}
                      />
                    )}
                  </Card3DScene>
                </motion.div>
              </motion.div>
            </div>
          </div>

          {/* ---------- CTA ---------- */}
          <div className="today-draw-actions mt-space-8 flex shrink-0 flex-col gap-space-8 lg:mt-[28px]">
            {phase === 'error' ? (
              <motion.button
                type="button"
                onClick={() => void handleDraw(true)}
                whileTap={reduced ? undefined : { scale: 0.98 }}
                className="draw-glass-button mx-auto min-h-[52px] w-full max-w-[325px]">
                {t('重试抽卡')}
              </motion.button>
            ) : exhausted ? (
              <button type="button" disabled aria-disabled="true"
                className="mx-auto min-h-[48px] w-full max-w-[325px] cursor-not-allowed rounded-md border border-outline bg-surface px-space-24 font-label text-label-md text-grade-legend">
                {t('今日 {count}/{count} 已抽完', { count: view.poolSize })}
              </button>
            ) : (
              <motion.button
                type="button"
                onClick={() => void handleDraw()}
                disabled={!ritual.canDraw}
                aria-busy={flipping}
                whileTap={reduced || !ritual.canDraw ? undefined : { scale: 0.98 }}
                whileHover={reduced || !ritual.canDraw ? undefined : { y: -1 }}
                className="draw-glass-button mx-auto min-h-[52px] w-full max-w-[325px]">
                <AnimatePresence mode="wait" initial={false}>
                  <motion.span
                    key={view.drawnCount === 0 ? 'first' : `next-${view.drawnCount}`}
                    initial={reduced ? { opacity: 0 } : { opacity: 0, y: 4 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={reduced ? { opacity: 0 } : { opacity: 0, y: -4 }}
                    transition={{ duration: 0.16 }}
                    className="inline-block"
                  >
                    {view.drawnCount === 0 ? t('抽今日卡') : t('再抽一张（剩 {remaining}）', { remaining: view.remaining })}
                  </motion.span>
                </AnimatePresence>
              </motion.button>
            )}
            <p className="today-draw-note">
              {exhausted
                ? t('今日卡组已抽完 · {time} 更新', { time: new Date(view.nextResetAt).toLocaleString(locale === 'zh' ? 'zh-CN' : 'en-US') })
                : <><span>{t('每日 {pool} 张 · 已抽 {drawn}/{pool}', { pool: view.poolSize, drawn: view.drawnCount })}</span><span>{t('抽完明日 00:00 更新')}</span></>}
            </p>
          </div>
        </div>

        <div aria-hidden="true" className="h-6 shrink-0 lg:hidden" />
      </div>

      {/* 冲击层：fixed 定位，不参与布局，因此不影响「手机端一屏」的高度约束 */}
      <DrawFx stage={fxStage} burstId={burst} anchor={anchor} reduced={reduced} />
      {flight && !reduced && <CardFlight key={flight.id} flight={flight} onComplete={finishFlight} />}
      {view.justDrawn && (phase === 'settled' || phase === 'exhausted') && <TrajectoryHint key={view.justDrawn.cardNo} />}
    </div>
  )
}
