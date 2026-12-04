import type { ReactNode } from 'react'
import type { DrawnCard } from '../api/types'
import { GradeBadge } from './GradeBadge'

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
  onOpen?: () => void
  className?: string
}

/** 卡面：纸质微颗粒 + 内高光 + 柔和环境投影 */
export function CardFace({ card, onOpen, className = '' }: FaceProps) {
  const interactive = Boolean(onOpen)
  return (
    <article
      data-testid="card-face"
      role={interactive ? 'button' : undefined}
      tabIndex={interactive ? 0 : undefined}
      onClick={onOpen}
      onKeyDown={(e) => {
        if (!onOpen) return
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault()
          onOpen()
        }
      }}
      className={[
        'poker-card-paper card-face relative flex flex-col justify-between',
        'rounded-lg border border-outline p-space-24',
        interactive
          ? 'cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zhihu-blue focus-visible:ring-offset-2'
          : '',
        className,
      ].join(' ')}
      aria-label={interactive ? `${card.cardNoLabel} ${card.title}，展开阅读` : undefined}
    >
      <div className="flex items-center justify-between gap-space-8">
        <span className="font-caption text-caption tabular-nums text-on-surface-variant">
          {card.cardNoLabel}
        </span>
        <GradeBadge grade={card.grade} />
      </div>

      <div className="my-space-12">
        <p className="mb-space-8 font-caption text-caption text-primary-text">
          {card.discipline}
          {card.subTopic ? ` · ${card.subTopic}` : ''}
        </p>
        <h2 className="text-balance font-headline text-title-sm text-on-surface">{card.title}</h2>
      </div>

      <div className="flex items-center justify-between border-t border-outline pt-space-12">
        <span className="font-caption text-caption tabular-nums text-on-surface-variant">
          {card.verifiedAt}
        </span>
        <span className="font-caption text-caption text-primary-text">轻触展开阅读 →</span>
      </div>
    </article>
  )
}

/** 卡背：知乎蓝细点阵，绝不泄露真实卡号（技术方案 3.3.1 规则 1） */
export function CardBack({
  cardNoLabel,
  brandMark,
  onDraw,
  className = '',
}: {
  cardNoLabel: string
  /** 卡背右上角品牌字，交互稿为 "ZHIHU" */
  brandMark: string
  /** 点击卡背抽卡（交互稿卡背本身可点） */
  onDraw?: () => void
  className?: string
}) {
  return (
    <div
      data-testid="card-back"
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
      aria-label={onDraw ? '翻开今日探索卡' : undefined}
      className={[
        'poker-card-back card-face card-face-back absolute inset-0',
        'flex flex-col items-center justify-between rounded-lg border border-outline p-space-24',
        onDraw
          ? 'cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zhihu-blue'
          : '',
        className,
      ].join(' ')}
    >
      {/* 顶部信息行：左期号、右蓝色品牌字（交互稿 today_draw_mobile 卡背结构） */}
      <div className="flex w-full items-center justify-between">
        <span className="font-caption text-caption tabular-nums text-on-surface-variant">
          {cardNoLabel}
        </span>
        <span className="font-caption text-caption text-primary-text">{brandMark}</span>
      </div>

      {/* 中部内嵌面板 152×204：描边圆形「知」徽章 + 标签 */}
      <div className="flex h-[204px] w-[152px] flex-col items-center justify-center gap-space-12 rounded-md border border-outline bg-surface">
        <div className="flex h-[44px] w-[44px] items-center justify-center rounded-full border border-zhihu-blue font-headline text-headline-md text-primary-text">
          知
        </div>
        <span className="font-caption text-caption text-on-surface-variant">探索卡 · 今日牌堆</span>
      </div>

      {/* 底部提示：钉在卡面底部 */}
      <span className="font-caption text-caption text-on-surface-variant">
        轻触或点击下方按钮翻开
      </span>
    </div>
  )
}

/** 牌堆装饰层：rotate(-6deg)/rotate(5deg)，取自交互稿 */
export function CardStackLayers({ count }: { count: number }) {
  if (count <= 1) return null
  return (
    <>
      <div
        aria-hidden="true"
        className="stack-layer poker-card-back h-[352px] w-[244px]"
        style={{ transform: 'translate(-8px, 6px) rotate(-3deg)' }}
      />
      {count > 2 && (
        <div
          aria-hidden="true"
          className="stack-layer poker-card-back h-[352px] w-[244px]"
          style={{ transform: 'translate(6px, 4px) rotate(2.5deg)' }}
        />
      )}
    </>
  )
}

/** 3D 翻转容器：perspective 由 .card-scene 提供，preserve-3d 由 .card-3d 提供 */
export function Card3DScene({
  flipping,
  showBack,
  children,
  className = '',
}: {
  flipping: boolean
  /** true = 当前应展示卡背（未抽卡）。父层需带 is-flipped，否则背面朝外被 backface 隐藏 */
  showBack: boolean
  children: ReactNode
  className?: string
}) {
  // 交互稿的状态机：未抽卡时容器带 is-flipped（rotateY(180deg)），
  // 使 .card-face-back 转正面向用户；抽卡时 is-drawing 动画把它转回 0deg 露出正面。
  // 漏掉 is-flipped 会导致卡背 DOM 存在但被 backface-visibility 隐藏 —— 表现为空白卡面。
  const stateClass = flipping ? 'is-drawing' : showBack ? 'is-flipped' : ''
  return (
    <div className={`card-scene relative flex items-center justify-center ${className}`}>
      <div className={`card-3d relative h-full w-full ${stateClass}`}>{children}</div>
    </div>
  )
}
