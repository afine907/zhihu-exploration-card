import { useEffect, useRef } from 'react'
import type { ReactNode } from 'react'
import { motion } from 'motion/react'
import type { Location } from 'react-router-dom'
import { Route, Routes } from 'react-router-dom'
import { useReducedMotion } from '../features/today/useReducedMotion'

/** 点击卡片时记录的视口矩形（DOMRect 不便放进 history state，转成普通对象）。 */
export interface OriginRect {
  x: number
  y: number
  width: number
  height: number
}

interface Props {
  location: Location
  /** 懒加载的正文路由元素，由 App 注入，避免阅读页代码进入今日页首包。 */
  page: ReactNode
}

/**
 * 阅读页 Overlay：阅读态不再整页替换今日页，而是从卡片位置展开一张全屏纸面，
 * 底下的今日页保持挂载（已抽卡组、滚动位置都不丢），关闭时再收回。
 *
 * 使用 location.state.background 的模态路由模式：深链 /today/reading/:cardNo
 * 没有 background 时，App 会以 /today 作为底图，这里仍负责渲染正文路由。
 *
 * 过渡只做 opacity + translateY（180–220ms）：整屏 scale 需要持续重绘整个纸面，
 * 低端机上和长文滚动叠加容易掉帧；圆角交给内层静态纸面，动画期间不再变化。
 */
export function ReadingOverlay({ location, page }: Props) {
  const root = useRef<HTMLDivElement>(null)
  const reduced = useReducedMotion()
  const focusRaf = useRef(0)

  // 打开时把焦点移进 Overlay；挂起的 rAF 在卸载时取消，避免关闭后抢回焦点。
  useEffect(() => {
    focusRaf.current = requestAnimationFrame(() => root.current?.focus())
    return () => cancelAnimationFrame(focusRaf.current)
  }, [])

  // Overlay 自己滚动，锁住背后页面的 body 滚动
  useEffect(() => {
    window.dispatchEvent(new Event('exploration:reading-open'))
    const previousFocus = document.activeElement as HTMLElement | null
    const previous = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      document.body.style.overflow = previous
      window.dispatchEvent(new Event('exploration:reading-close'))
      // 关闭后把焦点还给触发元素（此时它仍在文档里）
      previousFocus?.focus()
    }
  }, [])

  return (
    <motion.div
      ref={root}
      tabIndex={-1}
      onKeyDown={(event) => {
        if (event.key === 'Escape') root.current?.querySelector<HTMLButtonElement>('[data-reading-close]')?.click()
        if (event.key !== 'Tab' || !root.current) return
        const elements = Array.from(root.current.querySelectorAll<HTMLElement>('button:not(:disabled), a[href], [tabindex="0"]'))
          .filter((element) => element.getClientRects().length > 0)
        const first = elements[0], last = elements[elements.length - 1]
        if (event.shiftKey && (document.activeElement === first || document.activeElement === root.current)) { event.preventDefault(); last?.focus() }
        else if (!event.shiftKey && (document.activeElement === last || document.activeElement === root.current)) { event.preventDefault(); first?.focus() }
      }}
      data-testid="reading-overlay"
      role="dialog"
      aria-modal="true"
      aria-label="卡片正文"
      className="fixed inset-0 z-40 overflow-y-auto overscroll-contain"
      initial={reduced ? { opacity: 0 } : { opacity: 0, y: 24 }}
      animate={{ opacity: 1, y: 0 }}
      exit={reduced ? { opacity: 0 } : { opacity: 0, y: 16 }}
      transition={reduced ? { duration: 0.12 } : { duration: 0.2, ease: [0.22, 1, 0.36, 1] }}
    >
      {/* 静态纸面：圆角固定在这里，动画不再对整屏 borderRadius 做插值。
          overflow: clip 只裁剪圆角，不会像 hidden 那样制造新的滚动容器，工具栏 sticky 不受影响。 */}
      <div
        className="min-h-full bg-surface"
        style={{ borderRadius: '24px 24px 0 0', overflow: 'clip' }}
      >
        <Routes location={location}>
          <Route path="/today/reading/:cardNo" element={page} />
          <Route path="/cards/:cardNo" element={page} />
        </Routes>
      </div>
    </motion.div>
  )
}
