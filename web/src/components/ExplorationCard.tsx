import { motion } from 'motion/react'
import { flushSync } from 'react-dom'
import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import type { DrawnCard } from '../api/types'
import { GradeBadge } from './GradeBadge'
import { coverSrcSet, illustrationPath } from '../lib/editorial'
import { CARD_FACE_COVER_SIZES } from '../lib/cover'
import { getEditorialCoverGrade } from '../lib/editorialEvidence'
import { useI18n } from '../lib/i18n'
import { useReducedMotion } from '../features/today/useReducedMotion'

const DECK_ART = '/illustrations/card-back-640.webp'

/**
 * 探索卡卡面与卡背（设计系统 Elevation & Depth / Shapes）。
 *
 * 尺寸取自交互稿：
 *   mobile 卡台 240×330 容器，hero 卡 216×304；落定态 264×368
 *   web   卡台 340×476
 * 圆角 lg=16px（真实扑克牌比例），而非通用 SaaS 盒子。
 */

interface FaceProps {
  card: DrawnCard
  /** 飞向轨迹的视觉副本，不进入交互和测试用的主卡片选择器。 */
  decorative?: boolean
  /** 点击卡面进入阅读页；回传卡面矩形，供阅读页 Overlay 从卡片位置展开。 */
  onOpen?: (origin?: DOMRect) => void
  className?: string
  /** 是否已揭晓，用于启动展开阅读提示。 */
  reveal?: boolean
  /** 卡面之上的附加图层（抽卡页用来挂全息层，阅读/轨迹页不传）。 */
  extra?: ReactNode
  /** Undefined uses the normal responsive img; null selects the text-only face after a load failure. */
  preparedCover?: HTMLImageElement | null
}

function PreparedCover({ image, alt }: { image: HTMLImageElement; alt: string }) {
  const owner = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const host = owner.current
    if (!host) return
    image.alt = alt
    host.replaceChildren(image)
    return () => { if (image.parentNode === host) host.removeChild(image) }
  }, [image, alt])
  return <div ref={owner} className="editorial-face-image" />
}

/** 整幅竖图铺在卡片正面，文字和操作悬浮在图上。 */
export function CardFace({ card, onOpen, className = '', reveal = true, decorative = false, extra, preparedCover }: FaceProps) {
  const { t } = useI18n()
  const reduced = useReducedMotion()
  const [opening, setOpening] = useState(false)
  const indicator = useRef<SVGSVGElement>(null)
  const arrowGlass = useId()
  const animateHint = Boolean(onOpen) && reveal && !opening && !reduced
  // 轻提示使用浏览器合成层循环，刷新、抽卡与关闭阅读后遵守同一生命周期。
  useEffect(() => {
    if (!animateHint || !indicator.current?.animate) return
    const animation = indicator.current.animate([
      { transform: 'translateY(-3px)', opacity: .36, offset: 0 },
      { transform: 'translateY(5px)', opacity: .8, offset: .68 },
      { transform: 'translateY(5px)', opacity: 0, offset: .88 },
      { transform: 'translateY(-3px)', opacity: 0, offset: 1 },
    ], { duration: 3050, iterations: Infinity, easing: 'ease-in-out' })
    return () => animation.cancel()
  }, [animateHint])
  useEffect(() => {
    const resume = () => setOpening(false)
    window.addEventListener('exploration:reading-close', resume)
    return () => window.removeEventListener('exploration:reading-close', resume)
  }, [])
  const cover = preparedCover === null ? undefined : illustrationPath(card.editorial?.cover)
  const textCover = !cover && Boolean(card.editorial)
  const faceClass = cover ? '' : textCover ? 'editorial-face-text' : 'editorial-face-deck-art'
  return <article
    data-testid={decorative ? undefined : 'card-face'}
    data-cover-issue={cover ? card.editorial?.issue : undefined}
    data-cover-kind={cover ? 'image' : textCover ? 'text' : 'deck'}
    className={`editorial-face card-face ${faceClass} ${className}`}
  >
    {preparedCover ? <PreparedCover image={preparedCover} alt={card.editorial?.coverAlt ?? ''} /> : !textCover && <div className="editorial-face-image">
      <img
        src={cover ?? DECK_ART}
        srcSet={coverSrcSet(cover)}
        sizes={cover ? CARD_FACE_COVER_SIZES : undefined}
        decoding="async"
        {...(!decorative ? { fetchpriority: 'high' } : {})}
        onLoad={(event) => { event.currentTarget.style.visibility = '' }}
        onError={(event) => { event.currentTarget.style.visibility = 'hidden' }}
        alt={cover ? card.editorial?.coverAlt ?? '' : ''}
        width={cover ? 941 : 1070}
        height={cover ? 1672 : 1470}
      />
    </div>}
    <div className="editorial-face-meta">
      <div className="editorial-face-byline">
        <span className="editorial-face-number">{card.cardNoLabel}</span><span className="editorial-face-discipline">{card.discipline}</span>
      </div>
      <GradeBadge grade={getEditorialCoverGrade(cover ? card.editorial?.issue : undefined, card.grade)} />
    </div>
    {textCover && <div className="editorial-face-text-cover">
      <p className="editorial-face-kicker">{card.editorial?.eyebrow ?? ''}</p>
      <h2>{card.editorial?.shortTitle ?? card.title}</h2>
      {card.editorial?.hook && <p className="editorial-face-hook">{card.editorial.hook}</p>}
      {preparedCover === null && <p className="editorial-face-hook">{t('封面暂不可用，可继续阅读')}</p>}
      {card.editorial?.issue && <span className="editorial-face-issue">NO. {card.editorial.issue}</span>}
    </div>}
    <button type="button" className="editorial-face-open" disabled={!onOpen} aria-label={`${card.cardNoLabel} ${card.title}，${t('轻触展开阅读')}`}
      onClick={(event) => { setOpening(true); onOpen?.(event.currentTarget.closest('article')?.getBoundingClientRect() ?? event.currentTarget.getBoundingClientRect()) }}>
      {!textCover && <div className="editorial-face-title"><h2>{card.title}</h2></div>}
      <span className="editorial-face-open-hint">
        <svg ref={indicator} data-expand-indicator viewBox="0 0 48 44" width="25" height="23" fill="currentColor" aria-hidden="true">
          <defs>
            <linearGradient id={arrowGlass} x1="0" x2="0" y1="0" y2="1">
              <stop offset="0" stopColor="#fff" stopOpacity=".97" />
              <stop offset="1" stopColor="#d8edf9" stopOpacity=".53" />
            </linearGradient>
          </defs>
          <circle cx="24" cy="3.5" r="1.2" opacity=".25" /><circle cx="24" cy="11.5" r="1.8" opacity=".5" /><circle cx="24" cy="20.5" r="2.7" opacity=".85" />
          <path d="M5 26Q4 24.7 6.5 25.6L24 33.2 41.5 25.6Q44 24.7 43 26L25.8 39Q24 40.5 22.2 39Z"
            fill={`url(#${arrowGlass})`} stroke="#fff" strokeOpacity=".6" strokeWidth=".65" strokeLinejoin="round" />
        </svg><span className="editorial-face-open-text">{t('轻触展开阅读')}</span>
      </span>
    </button>
    {extra}
  </article>
}

/** 卡背：知乎蓝细点阵，绝不泄露真实卡号（技术方案 3.3.1 规则 1） */
export function CardBack({
  cardNoLabel,
  brandMark,
  onDraw,
  className = '',
  spinCover = false,
}: {
  cardNoLabel: string
  /** 卡背右上角品牌字，交互稿为 "ZHIHU" */
  brandMark: string
  /** 点击卡背抽卡（交互稿卡背本身可点） */
  onDraw?: () => void
  className?: string
  spinCover?: boolean
}) {
  const { t } = useI18n()
  return (
    <div
      data-testid={spinCover ? undefined : 'card-back'}
      aria-hidden={spinCover || undefined}
      onClick={onDraw}
      onKeyDown={(e) => {
        if (!onDraw) return
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault()
          onDraw()
        }
      }}
      role={onDraw ? 'button' : undefined}
      tabIndex={onDraw ? 0 : undefined}
      aria-label={onDraw ? t('翻开今日探索卡') : undefined}
      className={[
        'poker-card-back card-face absolute inset-0',
        spinCover ? 'card-spin-cover' : 'card-face-back',
        'flex flex-col items-center justify-between rounded-lg border border-outline p-space-24',
        onDraw
          ? 'cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zhihu-blue'
          : '',
        className,
      ].join(' ')}
    >
      {/* 卡背用 640w 单档：显示宽度约 264 CSS px（DPR2 ≈ 528 设备像素），
          源图 96 KB 在今天页是 LCP 候选，换成 640w 后只有 13 KB。
          与 .poker-card-back 的 CSS 背景共用同一个 URL，只下载一次。 */}
      <img
        className="editorial-back-image"
        src={DECK_ART}
        alt=""
        width="1070"
        height="1470"
        decoding="async"
      />
      <div className="editorial-back-meta"><span>{cardNoLabel}</span><span>{brandMark}</span></div>
      <div className="editorial-back-hint"><span>{t('探索卡 · 今日牌堆')}</span><br /><span>{t('轻触或点击下方按钮翻开')}</span></div>
    </div>
  )
}

/** 牌堆装饰层：背卡接近主卡尺寸，以响应式旋转和错位露出卡角。 */
export function CardStackLayers({ count, flipping = false, dropping = false }: { count: number; flipping?: boolean; dropping?: boolean }) {
  if (count <= 1) return null
  const stateClass = dropping ? 'deck-is-fanning deck-is-dropping' : flipping ? 'deck-is-fanning' : ''
  return (
    <>
      <motion.div
        aria-hidden="true"
        initial={false}
        animate={{ opacity: flipping ? 0.55 : 1 }}
        exit={{ opacity: 0, transition: { duration: 0.2 } }}
        transition={{ type: 'spring', stiffness: 260, damping: 26 }}
        className={`stack-layer deck-layer-left poker-card-back absolute inset-0 m-auto h-[98%] w-[98%] ${stateClass}`}
      />
      {count > 2 && (
        <motion.div
          aria-hidden="true"
          initial={false}
          animate={{ opacity: flipping ? 0.55 : 1 }}
          exit={{ opacity: 0, transition: { duration: 0.2 } }}
          transition={{ type: 'spring', stiffness: 260, damping: 26 }}
          className={`stack-layer deck-layer-right poker-card-back absolute inset-0 m-auto h-[98%] w-[98%] ${stateClass}`}
        />
      )}
    </>
  )
}

/** 3D 翻转容器：perspective 由 .card-scene 提供，preserve-3d 由 .card-3d 提供 */
export function Card3DScene({
  flipping,
  showBack,
  revealed = false,
  onFaceReveal,
  onFlipEnd,
  children,
  className = '',
}: {
  flipping: boolean
  onFaceReveal?: () => void
  /** 翻面动画整段结束（780ms）后回调：此时才允许切 2D、挂全息层 */
  onFlipEnd?: () => void
  /** 已揭晓且翻面结束：容器切回 2D，给全息层腾出混合模式的安全区 */
  revealed?: boolean
  /** true = 当前应展示卡背（未抽卡）。父层需带 is-flipped，否则背面朝外被 backface 隐藏 */
  showBack: boolean
  children: ReactNode
  className?: string
}) {
  // 交互稿的状态机：未抽卡时容器带 is-flipped（rotateY(180deg)），
  // 使 .card-face-back 转正面向用户；抽卡时 is-drawing 动画把它转回 0deg 露出正面。
  // 漏掉 is-flipped 会导致卡背 DOM 存在但被 backface-visibility 隐藏 —— 表现为空白卡面。
  // is-revealed 优先级最高：1440° ≡ 0°，去掉动画不会产生视觉跳变。
  const stateClass = revealed ? 'is-revealed' : flipping ? 'is-drawing' : showBack ? 'is-flipped' : ''
  const pivot = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const element = pivot.current
    if (!flipping || !element) return

    let frame = 0
    let announced = false
    const notify = () => {
      if (announced) return
      announced = true
      cancelAnimationFrame(frame)
      // 粒子和后牌在正面刚露出的这一帧提交。
      if (onFaceReveal) flushSync(onFaceReveal)
    }
    const finish = (event: AnimationEvent) => {
      if (event.target !== element || event.animationName !== 'cardDrawFlip') return
      notify()
      onFlipEnd?.()
    }
    const trackFace = () => {
      const spinCover = element.querySelector('.card-spin-cover')
      const transform = getComputedStyle(element).transform
      if ((!spinCover || getComputedStyle(spinCover).opacity === '0') &&
          transform !== 'none' && new DOMMatrixReadOnly(transform).m11 > 0) {
        notify()
      } else {
        frame = requestAnimationFrame(trackFace)
      }
    }
    element.addEventListener('animationend', finish)
    frame = requestAnimationFrame(trackFace)
    return () => {
      cancelAnimationFrame(frame)
      element.removeEventListener('animationend', finish)
    }
  }, [flipping, onFaceReveal, onFlipEnd])
  return (
    <div className={`card-scene relative flex items-center justify-center ${className}`}>
      <div ref={pivot} className={`card-3d relative h-full w-full ${stateClass}`}>
        {children}
      </div>
    </div>
  )
}
