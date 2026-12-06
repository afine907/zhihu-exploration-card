import { useCallback, useEffect, useRef, useState, type MouseEvent as ReactMouseEvent, type PointerEvent as ReactPointerEvent } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { AnimatePresence, motion } from 'motion/react'
import { api, ApiError } from '../api/client'
import type { DrawnCard, TodayView } from '../api/types'
import { DrawFx, type DrawFxStage, type FxAnchor } from '../components/DrawFx'
import { Card3DScene, CardBack, CardFace, CardStackLayers } from '../components/ExplorationCard'
import { HoloOverlay } from '../components/HoloOverlay'
import { IdleFeed } from '../components/IdleFeed'
import { prepareStardustSprites, StardustCelebration } from '../components/StardustCelebration'
import { Skeleton } from '../components/Skeleton'
import { useI18n } from '../lib/i18n'
import { useDrawRitual } from '../features/today/useDrawRitual'
import { useReducedMotion } from '../features/today/useReducedMotion'
import { DRAW_ANIMATION_MS } from '../lib/motion'
import { coverSrcSet, illustrationPath } from '../lib/editorial'
import { CARD_FACE_COVER_SIZES } from '../lib/cover'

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

  const onExpand = useCallback((cardNo: number, origin?: DOMRect, deckDropping = false) => {
    navigate(`/today/reading/${cardNo}`, {
      state: { background: location, origin: toOrigin(origin), deckDropping },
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
      reduced={reduced}
      onExpand={onExpand}
      reload={load}
    />
  )
}

interface ContentProps {
  today: TodayView
  reduced: boolean
  onExpand: (cardNo: number, origin?: DOMRect, deckDropping?: boolean) => void
  reload: () => Promise<void>
}

async function drawWithCover(idemKey: string, reduced: boolean) {
  const result = await api.draw(idemKey)
  const cover = illustrationPath(result.drawnCards.find(card => card.cardNo === result.justDrawn?.cardNo)?.editorial?.cover)
  if (cover && !reduced) {
    const image = new Image()
    image.sizes = CARD_FACE_COVER_SIZES
    image.srcset = coverSrcSet(cover) ?? ''
    image.src = cover
    // 给封面一点解码时间；慢网或图片失败时仍可翻开并阅读文字。
    let timer: ReturnType<typeof setTimeout> | undefined
    const deadline = new Promise<void>(resolve => { timer = setTimeout(resolve, 180) })
    try {
      await Promise.race([image.decode(), deadline])
    } catch {
      // 原图仍由卡面正常加载。
    } finally {
      clearTimeout(timer)
    }
  }
  return result
}

function TodayContent({ today, reduced, onExpand, reload }: ContentProps) {
  const { t, locale } = useI18n()
  const draw = useCallback(({ idemKey }: { idemKey: string }) => drawWithCover(idemKey, reduced), [reduced])
  const reducedRef = useCallback(() => reduced, [reduced])

  const finishFlip = useRef<() => void>()
  const waitForFlipEnd = useCallback(() => new Promise<void>((resolve) => {
    const complete = () => {
      clearTimeout(fallback)
      finishFlip.current = undefined
      resolve()
    }
    // 冷启动时 CSS 可能比这段 JS 晚一帧以上启动，正常以 animationend 为准。
    const fallback = setTimeout(complete, DRAW_ANIMATION_MS + 300)
    finishFlip.current = complete
  }), [])
  const ritual = useDrawRitual({ today, draw, reduced: reducedRef, waitForFlipEnd })
  const ritualRef = useRef(ritual)
  ritualRef.current = ritual

  const { phase } = ritual
  const view = ritual.today
  const focused = view.justDrawn
    ? view.drawnCards.find((c) => c.cardNo === view.justDrawn!.cardNo)
    : view.drawnCards[view.drawnCards.length - 1]
  const focusedCardNo = focused?.cardNo

  const [fxStage, setFxStage] = useState<DrawFxStage>('idle')
  const [burst, setBurst] = useState(0)
  const [anchor, setAnchor] = useState<FxAnchor | null>(null)
  const cardRef = useRef<HTMLDivElement>(null)
  const [celebrating, setCelebrating] = useState(false)
  /** 翻面整段结束（780ms）后才点亮全息层：此时卡容器已切回 2D，混合模式才安全 */
  const [holoCardNo, setHoloCardNo] = useState<number>()
  const holoOn = focusedCardNo != null && holoCardNo === focusedCardNo
  const revealHolo = useCallback(() => {
    setHoloCardNo(focusedCardNo)
    finishFlip.current?.()
  }, [focusedCardNo])
  const revealFace = useCallback(() => {
    setFxStage('impact')
    setCelebrating(true)
  }, [])
  const finishCelebration = useCallback(() => setCelebrating(false), [])
  const previousCard = useRef<DrawnCard>()
  const drawing = useRef(false)
  const deckKey = `exploration.opened-deck.${today.bizDate}`
  const [deckStage, setDeckStage] = useState<'parked' | 'dropping' | 'gone'>(() => {
    try {
      const opened = sessionStorage.getItem(deckKey)
      if (today.drawnCards.some((card) => `${card.cardNo}:${card.drawnAt}` === opened)) return 'gone'
    } catch { /* 存储不可用时仍可在本次页面会话中收起牌堆。 */ }
    return 'parked'
  })
  useEffect(() => {
    if (deckStage !== 'dropping') return
    const timer = setTimeout(() => setDeckStage('gone'), 500)
    return () => clearTimeout(timer)
  }, [deckStage])

  function openReading(card: DrawnCard, origin?: DOMRect) {
    const dropDeck = deckStage === 'parked' && !reduced
    if (deckStage === 'parked') {
      setDeckStage(dropDeck ? 'dropping' : 'gone')
      try { sessionStorage.setItem(deckKey, `${card.cardNo}:${card.drawnAt}`) } catch { /* 阅读入口照常打开。 */ }
    }
    onExpand(card.cardNo, origin, dropDeck)
  }
  useEffect(() => { if (reduced || phase === 'error') { setCelebrating(false); setHoloCardNo(undefined) } }, [reduced, phase])

  const captureAnchor = useCallback(() => {
    const el = cardRef.current
    if (!el) return
    const r = el.getBoundingClientRect()
    setAnchor((previous) => (
      previous?.x === r.x && previous.y === r.y && previous.w === r.width && previous.h === r.height
        ? previous : { x: r.x, y: r.y, w: r.width, h: r.height }
    ))
  }, [])

  // ---------- 指针/手指跟随：只写 CSS 变量与 class，一次 React 重渲染都不触发 ----------
  const tiltRaf = useRef(0)
  const tiltRect = useRef<DOMRect | null>(null)
  const tiltNext = useRef({ tx: 0, ty: 0, px: 50, py: 50 })
  // 「灯光」只在卡片被拖动时点亮：最后一次移动 0.46s 后自动熄灭
  const lastMoveAt = useRef(0)
  const litFrame = useRef(0)
  const pressAt = useRef<{ x: number; y: number } | null>(null)
  const draggedFar = useRef(false)

  const paintTilt = useCallback(() => {
    tiltRaf.current = 0
    const el = cardRef.current
    if (!el) return
    const { tx, ty, px, py } = tiltNext.current
    el.style.setProperty('--tx', tx.toFixed(3))
    el.style.setProperty('--ty', ty.toFixed(3))
    el.style.setProperty('--px', px.toFixed(2))
    el.style.setProperty('--py', py.toFixed(2))
  }, [])

  // 和 CSS 的 520ms 熄灭过渡配合：停手后逐帧检查，够静了就摘掉 is-lit
  const fadeLight = useCallback(function loop() {
    litFrame.current = 0
    const el = cardRef.current
    if (!el) return
    if (performance.now() - lastMoveAt.current < 460) {
      litFrame.current = requestAnimationFrame(loop)
      return
    }
    el.classList.remove('is-lit')
  }, [])

  const markLit = useCallback(() => {
    lastMoveAt.current = performance.now()
    const el = cardRef.current
    if (!el) return
    el.classList.add('is-lit')
    if (!litFrame.current) litFrame.current = requestAnimationFrame(fadeLight)
  }, [fadeLight])

  const onCardPointerMove = useCallback((event: ReactPointerEvent<HTMLDivElement>) => {
    if (reduced) return
    const el = cardRef.current
    if (!el) return
    if (pressAt.current) {
      const dx = event.clientX - pressAt.current.x
      const dy = event.clientY - pressAt.current.y
      if (dx * dx + dy * dy > 196) draggedFar.current = true
    }
    const rect = (tiltRect.current ??= el.getBoundingClientRect())
    const nx = (event.clientX - rect.left) / rect.width
    const ny = (event.clientY - rect.top) / rect.height
    const clamp = (v: number) => Math.max(-1, Math.min(1, v))
    tiltNext.current = { tx: clamp(nx * 2 - 1), ty: clamp(ny * 2 - 1), px: nx * 100, py: ny * 100 }
    if (!tiltRaf.current) tiltRaf.current = requestAnimationFrame(paintTilt)
    markLit()
  }, [markLit, paintTilt, reduced])

  const onCardPointerDown = useCallback((event: ReactPointerEvent<HTMLDivElement>) => {
    pressAt.current = { x: event.clientX, y: event.clientY }
    draggedFar.current = false
    if (event.pointerType === 'mouse' || reduced) return
    // 触屏没有 hover：按下就先给一次灯，之后的方向靠 pointermove
    tiltRect.current = cardRef.current?.getBoundingClientRect() ?? null
    markLit()
  }, [markLit, reduced])

  const onCardPointerLeave = useCallback(() => {
    pressAt.current = null
    tiltNext.current = { tx: 0, ty: 0, px: 50, py: 50 }
    if (!tiltRaf.current) tiltRaf.current = requestAnimationFrame(paintTilt)
  }, [paintTilt])

  // 拖动超过 14px 就不当成「轻触展开阅读」，避免看灯光时误进阅读页
  const onCardClickCapture = useCallback((event: ReactMouseEvent<HTMLDivElement>) => {
    if (!draggedFar.current) return
    draggedFar.current = false
    pressAt.current = null
    event.preventDefault()
    event.stopPropagation()
  }, [])

  useEffect(() => {
    const forgetRect = () => { tiltRect.current = null }
    window.addEventListener('resize', forgetRect)
    return () => {
      window.removeEventListener('resize', forgetRect)
      cancelAnimationFrame(tiltRaf.current)
      cancelAnimationFrame(litFrame.current)
    }
  }, [])

  useEffect(() => {
    if (reduced) return
    const frame = requestAnimationFrame(() => {
      prepareStardustSprites()
      captureAnchor()
    })
    return () => cancelAnimationFrame(frame)
  }, [reduced, captureAnchor])

  const flipping = phase === 'flipping'
  const revealing = flipping && !reduced && focused != null && focused.cardNo !== previousCard.current?.cardNo
  const outgoingCard = revealing ? previousCard.current : undefined

  const handleDraw = useCallback((retry = false) => {
    // 从 ref 读最新状态机，避免把整个 ritual 对象放进依赖导致回调每次重渲染都重建
    const current = ritualRef.current
    if (drawing.current || !current.canDraw) return
    drawing.current = true
    previousCard.current = focused
    setCelebrating(false)
    setFxStage('idle')
    setBurst((count) => count + 1)
    if (!reduced) captureAnchor()
    return (retry ? current.retry() : current.onDraw()).finally(() => { drawing.current = false })
  }, [captureAnchor, focused, reduced])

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
  const limit = view.dailyLimit ?? 10
  const finishedDaily = view.drawnCount >= limit || view.reason === 'daily_limit'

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
              onPointerMove={onCardPointerMove}
              onPointerDown={onCardPointerDown}
              onPointerUp={onCardPointerLeave}
              onPointerCancel={onCardPointerLeave}
              onPointerLeave={onCardPointerLeave}
              onClickCapture={onCardClickCapture}
              className="today-card-box relative flex aspect-[16/23] w-auto shrink-0 items-center justify-center lg:aspect-auto lg:h-[588px] lg:max-h-none lg:w-[420px]"
            >
              {deckStage !== 'gone' && (!exhausted || focused) && (
                <>
                  <CardStackLayers count={3} dropping={deckStage === 'dropping'} />
                  {!reduced && <div className={focused || flipping ? 'idle-feed-resting' : undefined}><IdleFeed /></div>}
                </>
              )}

              <div className="relative z-10 h-full w-full">
                <div className="card-tilt h-full w-full">
                  <Card3DScene
                    flipping={revealing}
                    revealed={holoOn}
                    showBack={!focused}
                    onFaceReveal={revealFace}
                    onFlipEnd={revealHolo}
                    className="h-full w-full"
                  >
                    {focused ? (
                        <CardFace
                          key={focused.cardNo}
                          card={focused}
                          reveal={!revealing || fxStage === 'impact'}
                          onOpen={flipping ? undefined : (origin) => openReading(focused, origin)}
                          className={`h-full w-full editorial-face-glass${celebrating && !reduced ? ' is-stardust-reveal' : ''}`}
                          extra={holoOn && !reduced ? <HoloOverlay /> : null}
                        />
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
                    {revealing && <CardBack cardNoLabel={view.cardBack.cardNoLabel} brandMark="ZHIHU" spinCover />}
                  </Card3DScene>
                  {outgoingCard && (
                    <div className="card-repeat-outgoing" aria-hidden="true" ref={(element) => { if (element) element.inert = true }}>
                      <CardFace card={outgoingCard} decorative className="h-full w-full editorial-face-glass" />
                    </div>
                  )}
                </div>
              </div>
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
                {t(finishedDaily ? '今日已抽满 10 张，明天再来吧～' : '预设卡片已探索完啦')}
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
              <span>{t('每日最多 {limit} 张 · 已抽 {drawn}/{limit}', {limit, drawn:view.drawnCount})}</span><span>{t(finishedDaily ? '明日 00:00 恢复抽卡额度' : exhausted ? '先到我的轨迹，回看已有的发现' : '点击阅读后自动保存到我的轨迹')}</span>
            </p>
          </div>
        </div>

        <div aria-hidden="true" className="h-6 shrink-0 lg:hidden" />
      </div>

      {/* 冲击层：fixed 定位，不参与布局，因此不影响「手机端一屏」的高度约束 */}
      <DrawFx stage={revealing ? fxStage : 'idle'} burstId={burst} anchor={anchor} reduced={reduced} ribbons />
      {!reduced && anchor && (
        <StardustCelebration anchor={anchor} active={celebrating} onComplete={finishCelebration} />
      )}
    </div>
  )
}
