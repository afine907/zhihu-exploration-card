import { useCallback, useEffect, useRef, useState, type MouseEvent as ReactMouseEvent, type PointerEvent as ReactPointerEvent } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { AnimatePresence, motion } from 'motion/react'
import { api, ApiError } from '../api/client'
import type { DrawnCard, TodayView } from '../api/types'
import { DrawFx, type DrawFxStage, type FxAnchor } from '../components/DrawFx'
import { Card3DScene, CardBack, CardFace, CardStackLayers } from '../components/ExplorationCard'
import { HoloOverlay } from '../components/HoloOverlay'
import { IdleFeed } from '../components/IdleFeed'
import { LoginGateDialog } from '../components/LoginGateDialog'
import { prepareStardustSprites, StardustCelebration } from '../components/StardustCelebration'
import { Skeleton } from '../components/Skeleton'
import { useI18n } from '../lib/i18n'
import { useDrawRitual } from '../features/today/useDrawRitual'
import { useReducedMotion } from '../features/today/useReducedMotion'
import { DRAW_ANIMATION_MS } from '../lib/motion'
import { illustrationPath } from '../lib/editorial'
import { loadDrawCover } from '../lib/drawCover'
import { prepareReading, startReading } from '../lib/readingPreparation'
import { zhihuLogin } from '../lib/auth'

/** 游客额度用完的标记：关掉一次引导窗后本会话不再打扰（按业务日区分，跨天重新引导）。 */
const LOGIN_GATE_KEY = 'ec.login-gate-dismissed'

function gateDismissKey(bizDate: string): string {
  return `${LOGIN_GATE_KEY}:${bizDate}`
}

function readGateDismissed(bizDate: string): boolean {
  try {
    return sessionStorage.getItem(gateDismissKey(bizDate)) === '1'
  } catch {
    return false
  }
}

function markGateDismissed(bizDate: string) {
  try {
    sessionStorage.setItem(gateDismissKey(bizDate), '1')
  } catch {
    /* 隐私模式禁用 sessionStorage：退化为每次开窗，功能不受影响 */
  }
}

/**
 * 游客免费额度是否已用完。guestDrawLimit 为 0 表示不是游客，天然不会进引导分支。
 * 判定同时看服务端的 reason 与本地 drawnCount：前者权威，后者兜住本地计数滞后
 * （例如另一个标签页已经把 3 张抽满，本页还停在 2 张）。
 * availableCount 为 0 表示池子抽空了，这时登录也没用，不弹窗。
 */
function needsLoginGate(view: TodayView): boolean {
  const limit = view.guestDrawLimit ?? 0
  if (limit <= 0 || (view.availableCount ?? 0) <= 0) return false
  return view.reason === 'login_required' || view.drawnCount >= limit
}

/** DOMRect → 可放进 history state 的普通对象 */
function toOrigin(rect?: DOMRect) {
  if (!rect) return undefined
  return { x: rect.x, y: rect.y, width: rect.width, height: rect.height }
}

function focusedCard(view: TodayView) {
  return view.justDrawn
    ? view.drawnCards.find(card => card.cardNo === view.justDrawn?.cardNo)
    : view.drawnCards[view.drawnCards.length - 1]
}

type PreparedArtwork = { cardNo: number; image: HTMLImageElement | null }

async function prepareArtwork(card: DrawnCard | undefined): Promise<PreparedArtwork | undefined> {
  const path = illustrationPath(card?.editorial?.cover)
  if (!card || !path) return undefined
  return { cardNo: card.cardNo, image: await loadDrawCover(path) }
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
  const [restoredArtwork, setRestoredArtwork] = useState<PreparedArtwork>()
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const reduced = useReducedMotion()
  const navigate = useNavigate()
  const location = useLocation()

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const view = await api.today()
      setRestoredArtwork(await prepareArtwork(focusedCard(view)))
      setToday(view)
    } catch (e) {
      setError(e instanceof ApiError ? e.message : '今日卡组暂时取不到')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => { void load() }, [load])

  const onExpand = useCallback((card: DrawnCard, origin?: DOMRect) => {
    const readKey = startReading(card.cardNo)
    navigate(`/today/reading/${card.cardNo}`, {
      state: { background: location, origin: toOrigin(origin), card, readKey },
    })
  }, [navigate, location])

  if (loading) return <Skeleton withCardArt />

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
      restoredArtwork={restoredArtwork}
      reduced={reduced}
      onExpand={onExpand}
      reload={load}
    />
  )
}

interface ContentProps {
  today: TodayView
  restoredArtwork?: PreparedArtwork
  reduced: boolean
  onExpand: (card: DrawnCard, origin?: DOMRect) => void
  reload: () => Promise<void>
}

function TodayContent({ today, restoredArtwork, reduced, onExpand, reload }: ContentProps) {
  const { t, locale } = useI18n()
  const [loadingCover, setLoadingCover] = useState(false)
  const [artwork, setArtwork] = useState<PreparedArtwork[]>(() => restoredArtwork ? [restoredArtwork] : [])
  const draw = useCallback(async ({ idemKey }: { idemKey: string }) => {
    const result = await api.draw(idemKey)
    const card = focusedCard(result)
    if (illustrationPath(card?.editorial?.cover)) setLoadingCover(true)
    try {
      const prepared = await prepareArtwork(card)
      // Keep the old node available until the ritual commits the new card.
      if (prepared) setArtwork(previous => [...previous.filter(item => item.cardNo !== prepared.cardNo).slice(-1), prepared])
    } finally {
      setLoadingCover(false)
    }
    return result
  }, [])
  const reducedRef = useCallback(() => reduced, [reduced])

  const ritual = useDrawRitual({ today, draw, reduced: reducedRef, animationMs: DRAW_ANIMATION_MS })
  const ritualRef = useRef(ritual)
  ritualRef.current = ritual

  const { phase } = ritual

  const [fxStage, setFxStage] = useState<DrawFxStage>('idle')
  const [burst, setBurst] = useState(0)
  const [anchor, setAnchor] = useState<FxAnchor | null>(null)
  const cardRef = useRef<HTMLDivElement>(null)
  const [celebrating, setCelebrating] = useState(false)
  /** 翻面整段结束（780ms）后才点亮全息层：此时卡容器已切回 2D，混合模式才安全 */
  const [holoOn, setHoloOn] = useState(false)
  const revealHolo = useCallback(() => setHoloOn(true), [])
  const revealFace = useCallback(() => {
    setFxStage('impact')
    setCelebrating(true)
  }, [])
  const finishCelebration = useCallback(() => setCelebrating(false), [])
  const previousCardNo = useRef<number>()
  const drawing = useRef(false)
  /** 游客第 4 次抽卡：先给登录引导，不直接消耗额度。 */
  const [gateOpen, setGateOpen] = useState(false)
  const [gateDismissed, setGateDismissed] = useState(() => readGateDismissed(today.bizDate))
  const dismissGate = useCallback(() => {
    setGateOpen(false)
    setGateDismissed(true)
    markGateDismissed(ritualRef.current.today.bizDate)
  }, [])
  useEffect(() => { if (reduced || phase === 'error') { setCelebrating(false); setHoloOn(false) } }, [reduced, phase])

  const captureAnchor = useCallback(() => {
    const el = cardRef.current
    if (!el) return
    const r = el.getBoundingClientRect()
    setAnchor({ x: r.x, y: r.y, w: r.width, h: r.height })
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
    const frame = requestAnimationFrame(prepareStardustSprites)
    return () => cancelAnimationFrame(frame)
  }, [reduced])

  const view = ritual.today
  // 业务日翻转（跨 00:00 后仍在同一标签页）时重新读取「是否已关过引导窗」，
  // 否则隔日的游客会被当成「已经拒绝过」，永远看不到登录引导。
  useEffect(() => {
    setGateDismissed(readGateDismissed(view.bizDate))
  }, [view.bizDate])
  const focused = focusedCard(view)
  const focusedCardNo = focused?.cardNo
  const preparedCover = artwork.find(item => item.cardNo === focusedCardNo)?.image
  const flipping = phase === 'flipping'
  const revealing = flipping && !reduced && preparedCover !== null && focusedCardNo != null && focusedCardNo !== previousCardNo.current
  useEffect(() => {
    if (focusedCardNo == null || (flipping && !revealing)) return
    prepareReading(focusedCardNo)
  }, [focusedCardNo, flipping, revealing])

  const handleDraw = useCallback((retry = false) => {
    // 从 ref 读最新状态机，避免把整个 ritual 对象放进依赖导致回调每次重渲染都重建
    const current = ritualRef.current
    if (drawing.current) return
    // 游客额度用完：先引导登录。这里必须排在 canDraw 之前——额度收敛后 remaining 已是 0。
    if (!retry && needsLoginGate(current.today)) {
      if (gateDismissed) zhihuLogin()
      else setGateOpen(true)
      return
    }
    if (!current.canDraw) return
    drawing.current = true
    previousCardNo.current = focusedCardNo
    setCelebrating(false)
    setHoloOn(false)
    setFxStage('idle')
    setBurst((count) => count + 1)
    if (!reduced) captureAnchor()
    return (retry ? current.retry() : current.onDraw()).finally(() => { drawing.current = false })
  }, [captureAnchor, focusedCardNo, gateDismissed, reduced])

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
  /** 游客额度用完：换成登录引导形态，而不是「已抽完」。 */
  const guestGate = needsLoginGate(view)
  /** 登录后还能抽几张：既受每日额度限制，也受池子剩余量限制。只在小字里出现，不放到按钮上。 */
  const leftAfterLogin = Math.max(0, Math.min(limit - view.drawnCount, view.availableCount ?? limit - view.drawnCount))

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
              <AnimatePresence>
                {/* 牌堆一直留到揭晓瞬间：抽卡过程中卡背还要盖在新卡面上 */}
                {((!exhausted && !focused) || revealing) && (
                  <CardStackLayers
                    key="stack"
                    count={view.remaining + (flipping ? 1 : 0)}
                    flipping={flipping && !reduced}
                    dropping={revealing && fxStage === 'impact'}
                  />
                )}
              </AnimatePresence>

              {/* 抽卡前：牌堆一张一张往外递，等待期也不冷场 */}
              {!focused && !flipping && !reduced && <IdleFeed />}

              <div className="relative z-10 h-full w-full">
                <div className="card-tilt h-full w-full">
                  <Card3DScene
                    flipping={revealing}
                    revealed={holoOn || Boolean(focused && !revealing)}
                    showBack={!focused}
                    onFaceReveal={revealFace}
                    onFlipEnd={revealHolo}
                    className="h-full w-full"
                  >
                    {focused ? (
                        <CardFace
                          key={focused.cardNo}
                          card={focused}
                          preparedCover={preparedCover}
                          reveal={!flipping || fxStage === 'impact'}
                          onOpen={flipping ? undefined : (origin) => onExpand(focused, origin)}
                          className={`h-full w-full editorial-face-glass${celebrating && !reduced ? ' is-stardust-reveal' : ''}`}
                          extra={holoOn && !reduced ? <HoloOverlay /> : null}
                        />
                    ) : (
                      /* 未抽卡：正面占位（不可见，由 backface 控制），背面展示牌堆 */
                      <div className="poker-card-paper card-face h-full w-full rounded-lg border border-outline" />
                    )}

                    {/* 卡背在抽卡全程保留，翻面动画结束时才卸掉 —— 否则翻出来的是空白 */}
                    {(!focused || revealing) && (
                      <CardBack
                        cardNoLabel={view.cardBack.cardNoLabel}
                        brandMark="ZHIHU"
                        onDraw={ritual.canDraw || guestGate ? () => void handleDraw() : undefined}
                      />
                    )}
                    {revealing && <CardBack cardNoLabel={view.cardBack.cardNoLabel} brandMark="ZHIHU" spinCover />}
                  </Card3DScene>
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
            ) : guestGate ? (
              <motion.button
                type="button"
                onClick={() => void handleDraw()}
                // 第 3 张翻面那 1s 里 drawnCount 已经是 3，但抽卡请求还没收尾：
                // 此时不设 disabled 会点出一个没反应的按钮。
                disabled={flipping}
                aria-busy={flipping}
                whileTap={reduced || flipping ? undefined : { scale: 0.98 }}
                whileHover={reduced || flipping ? undefined : { y: -1 }}
                className="draw-glass-button mx-auto min-h-[52px] w-full max-w-[325px]">
                {gateDismissed ? t('登录后继续抽') : t('再抽一张')}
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
                    {loadingCover ? t('正在加载封面…') : view.drawnCount === 0 ? t('抽今日卡') : t('再抽一张（剩 {remaining}）', { remaining: view.remaining })}
                  </motion.span>
                </AnimatePresence>
              </motion.button>
            )}
            <p className="today-draw-note">
              <span>{t('每日最多 {limit} 张 · 已抽 {drawn}/{limit}', {limit, drawn:view.drawnCount})}</span><span>{guestGate
                ? t('今天还剩 {left} 张 · 前 {drawn} 张已存进你的轨迹，登录后不会丢', { left: leftAfterLogin, drawn: view.drawnCount })
                : t(finishedDaily ? '明日 00:00 恢复抽卡额度' : exhausted ? '先到我的轨迹，回看已有的发现' : '点击阅读后自动保存到我的轨迹')}</span>
            </p>
          </div>
        </div>

        <div aria-hidden="true" className="h-6 shrink-0 lg:hidden" />
      </div>

      {/* 冲击层：fixed 定位，不参与布局，因此不影响「手机端一屏」的高度约束 */}
      <DrawFx stage={revealing ? fxStage : 'idle'} burstId={burst} anchor={anchor} reduced={reduced} ribbons />
      {celebrating && !reduced && anchor && <StardustCelebration key={burst} anchor={anchor} onComplete={finishCelebration} />}

      {/* 游客额度用完时的登录引导：可随手关掉，关掉后不再打扰 */}
      {gateOpen && (
        <LoginGateDialog
          freeCount={view.drawnCount}
          onClose={dismissGate}
          onLogin={() => zhihuLogin()}
        />
      )}
    </div>
  )
}
