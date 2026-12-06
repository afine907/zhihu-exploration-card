import { motion } from 'motion/react'
import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import type { DrawnCard } from '../api/types'
import { GradeBadge } from './GradeBadge'
import { coverSrcSet, illustrationPath } from '../lib/editorial'
import { CARD_FACE_COVER_SIZES } from '../lib/cover'
import { useI18n } from '../lib/i18n'
import { useReducedMotion } from '../features/today/useReducedMotion'

// 原图里故事主体所在的纵向区间。卡片变窄时优先保留这个取景范围。
const coverFrames: Record<string, readonly [top: number, bottom: number, matte: string]> = {
  '01': [29, 75, '#192c3a'],
  '02': [50, 76, '#c1cedd'],
  '03': [43, 79, '#656342'],
  '04': [4, 70, '#7d7161'],
  '05': [32, 91, '#827463'],
  '06': [0, 100, '#8d7462'],
  '07': [5, 89, '#554d47'],
  '08': [8, 89, '#505440'],
  '09': [2, 97, '#b0a0a0'],
  '10': [7, 86, '#a97660'],
  '11': [17, 82, '#50301f'],
  '12': [18, 75, '#747065'],
  '13': [29, 68, '#3d3652'],
  '14': [9, 64, '#436c62'],
  '15': [22, 100, '#c6b792'],
}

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
  /** 科技玻璃卡框（描边光弧 + 网格 + 光扫）；关闭后回到纯纸质卡面 */
  glass?: boolean
  /** 是否已揭晓：true 时三段文字错峰浮起并触发一次光扫 */
  reveal?: boolean
}

/** 卡面：科技玻璃卡框 + 纸质微颗粒 + 内高光 + 柔和环境投影 */
export function CardFace({ card, onOpen, className = '', reveal = true, decorative = false }: FaceProps) {
  const { t } = useI18n()
  const reduced = useReducedMotion()
  const [opening, setOpening] = useState(false)
  const indicator = useRef<SVGSVGElement>(null)
  const animateHint = Boolean(onOpen) && reveal && !opening && !reduced
  // 轻提示使用浏览器合成层循环，刷新、抽卡与关闭阅读后遵守同一生命周期。
  useEffect(() => {
    if (!animateHint || !indicator.current?.animate) return
    const animation = indicator.current.animate([
      { transform: 'translateY(-3px)', opacity: .45, offset: 0 },
      { transform: 'translateY(5px)', opacity: 1, offset: .68 },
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
  const cover = illustrationPath(card.editorial?.cover)
  const frame = coverFrames[card.editorial?.issue ?? '']
  const frameStyle = frame ? {
    '--cover-ratio': 94100 / (1672 * (frame[1] - frame[0])),
    '--cover-position': frame[1] - frame[0] === 100 ? '50%' : `${100 * frame[0] / (100 - frame[1] + frame[0])}%`,
    '--cover-matte': frame[2],
  } as CSSProperties : undefined
  return <article data-testid={decorative ? undefined : 'card-face'} className={`editorial-face card-face ${cover ? '' : 'editorial-face-plain'} ${className}`}>
    <div className="editorial-face-meta"><span>{card.cardNoLabel}</span><GradeBadge grade={card.grade} /></div>
    <button type="button" className="editorial-face-open" disabled={!onOpen} aria-label={`${card.cardNoLabel} ${card.title}，${t('轻触展开阅读')}`}
      onClick={(event) => { setOpening(true); onOpen?.(event.currentTarget.closest('article')?.getBoundingClientRect() ?? event.currentTarget.getBoundingClientRect()) }}>
      {cover && <div className="editorial-face-image" style={frameStyle}><img src={cover} srcSet={coverSrcSet(cover)} sizes={CARD_FACE_COVER_SIZES} decoding="async" alt={card.editorial?.coverAlt ?? ''} width="941" height="1672" /></div>}
      <div className="editorial-face-title"><p>{card.discipline}</p><h2>{card.title}</h2><span className="editorial-face-open-hint">
        <svg ref={indicator} data-expand-indicator viewBox="0 0 48 44" width="40" height="36" fill="currentColor" aria-hidden="true">
          <circle cx="24" cy="3.5" r="1.2" opacity=".25" /><circle cx="24" cy="11.5" r="1.8" opacity=".5" /><circle cx="24" cy="20.5" r="2.7" opacity=".85" />
          <path d="M5 26Q4 24.7 6.5 25.6L24 33.2 41.5 25.6Q44 24.7 43 26L25.8 39Q24 40.5 22.2 39Z" />
        </svg><span>{t('轻触展开阅读')}</span>
      </span></div>
    </button>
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
        src="/illustrations/card-back-640.webp"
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
export function CardStackLayers({ count, flipping = false }: { count: number; flipping?: boolean }) {
  if (count <= 1) return null
  return (
    <>
      <motion.div
        aria-hidden="true"
        initial={false}
        animate={{ opacity: flipping ? 0.55 : 1 }}
        exit={{ opacity: 0, transition: { duration: 0.2 } }}
        transition={{ type: 'spring', stiffness: 260, damping: 26 }}
        className={`stack-layer deck-layer-left poker-card-back absolute inset-0 m-auto h-[98%] w-[98%] ${flipping ? 'deck-is-fanning' : ''}`}
      />
      {count > 2 && (
        <motion.div
          aria-hidden="true"
          initial={false}
          animate={{ opacity: flipping ? 0.55 : 1 }}
          exit={{ opacity: 0, transition: { duration: 0.2 } }}
          transition={{ type: 'spring', stiffness: 260, damping: 26 }}
          className={`stack-layer deck-layer-right poker-card-back absolute inset-0 m-auto h-[98%] w-[98%] ${flipping ? 'deck-is-fanning' : ''}`}
        />
      )}
    </>
  )
}

/** 3D 翻转容器：perspective 由 .card-scene 提供，preserve-3d 由 .card-3d 提供 */
export function Card3DScene({
  flipping,
  showBack,
  onFaceReveal,
  children,
  className = '',
}: {
  flipping: boolean
  onFaceReveal?: () => void
  /** true = 当前应展示卡背（未抽卡）。父层需带 is-flipped，否则背面朝外被 backface 隐藏 */
  showBack: boolean
  children: ReactNode
  className?: string
}) {
  // 交互稿的状态机：未抽卡时容器带 is-flipped（rotateY(180deg)），
  // 使 .card-face-back 转正面向用户；抽卡时 is-drawing 动画把它转回 0deg 露出正面。
  // 漏掉 is-flipped 会导致卡背 DOM 存在但被 backface-visibility 隐藏 —— 表现为空白卡面。
  const stateClass = flipping ? 'is-drawing' : showBack ? 'is-flipped' : ''
  const pivot = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const element = pivot.current
    if (!flipping || !element || !onFaceReveal) return

    let frame = 0
    let announced = false
    const notify = () => {
      if (announced) return
      announced = true
      cancelAnimationFrame(frame)
      onFaceReveal()
    }
    const finish = (event: AnimationEvent) => {
      if (event.target === element && event.animationName === 'cardDrawFlip') notify()
    }
    const trackFace = () => {
      const spinCover = element.querySelector('.card-spin-cover')
      const transform = getComputedStyle(element).transform
      if ((!spinCover || getComputedStyle(spinCover).opacity === '0') &&
          transform !== 'none' && new DOMMatrixReadOnly(transform).m11 >= .95) {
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
  }, [flipping, onFaceReveal])
  return (
    <div className={`card-scene relative flex items-center justify-center ${className}`}>
      <div ref={pivot} className={`card-3d relative h-full w-full ${stateClass}`}>
        {children}
      </div>
    </div>
  )
}
