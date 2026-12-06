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

/** 卡面就位到恢复交互的时长。星尘独立淡出。 */
export const DRAW_ANIMATION_MS = 1000
