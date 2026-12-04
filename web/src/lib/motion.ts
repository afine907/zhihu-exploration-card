import type { Transition, Variants } from 'motion/react'

/**
 * 全站统一的动效语言：短、克制、有物理感。
 *
 * - 页面切换 180ms / 8px 位移，避免「瞬间换屏」的僵硬感；
 * - 阅读页 Overlay 用 spring 从卡片位置展开，关闭时快速收回；
 * - 系统开启「减弱动态」时由 MotionConfig 自动只保留透明度过渡。
 */

export const EASE_OUT_EXPO = [0.22, 1, 0.36, 1] as const

export const pageTransition: Transition = {
  duration: 0.18,
  ease: EASE_OUT_EXPO,
}

export const pageVariants: Variants = {
  initial: { opacity: 0, y: 8 },
  enter: { opacity: 1, y: 0, transition: pageTransition },
  exit: { opacity: 0, y: -6, transition: { duration: 0.12, ease: 'easeIn' } },
}

export const fadeUp: Variants = {
  hidden: { opacity: 0, y: 12 },
  show: (i: number = 0) => ({
    opacity: 1,
    y: 0,
    transition: { duration: 0.28, delay: Math.min(i, 8) * 0.04, ease: EASE_OUT_EXPO },
  }),
}

export const staggerContainer: Variants = {
  hidden: {},
  show: { transition: { staggerChildren: 0.05, delayChildren: 0.05 } },
}

/**
 * 抽卡演出时间轴（毫秒，从「点击抽卡」那一刻计 0）。
 *
 * 常规一次 1.6s，三段式：
 *   0 → 240   蓄力：暗角压暗、卡框描边升温、卡台上浮、牌堆散开
 *   240 → 890 翻面：650ms 的 3D 翻转（CSS 负责，见 .card-3d.is-drawing）
 *   890       冲击：全屏闪白 + 卡体抖动 + 冲击波圆环 + 粒子爆开
 *   890 → 1600 落定：卡面文字分层入场、描边回落到常态、暗角散去
 *
 * 连抽（距上一张落定 4s 内）压到 1s：跳过蓄力，直接翻面，冲击落在 650ms。
 * 这是产品口径的「自动分级」，不是用户可调开关。
 */
export const DRAW_TIMELINE = {
  normal: { charge: 240, impact: 890, total: 1600 },
  fast: { charge: 0, impact: 650, total: 1000 },
} as const

/** 连抽判定窗口：上一张落定后多快再抽算「连抽」 */
export const DRAW_FAST_WINDOW_MS = 4000
