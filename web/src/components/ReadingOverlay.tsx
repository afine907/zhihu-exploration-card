import { useEffect, useRef } from 'react'
import { LayoutGroup, motion } from 'motion/react'
import { SideRail, BottomTabBar } from './PrimaryNav'
import type { ReactNode } from 'react'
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
      className="reading-dialog fixed inset-0 z-40 bg-white"
      initial={{ opacity: 0 }} animate={{ opacity: 1, transition: { duration: .12, delay: location.state?.deckDropping && !reduced ? .08 : 0 } }} exit={{ opacity: 0 }} transition={{ duration: .12 }}
    >
      <LayoutGroup id="reader-nav"><div className="reading-side-nav"><SideRail reading /></div><motion.div data-reading-scroll className="reading-scroll"
        initial={reduced ? { opacity: 0 } : { opacity: 0, y: 20 }}
        animate={{ opacity: 1, y: 0 }}
        transition={reduced ? { duration: .12 } : { duration: .2, ease: [0.22, 1, 0.36, 1] }}><Routes location={location}>
        <Route path="/today/reading/:cardNo" element={page} />
        <Route path="/cards/:cardNo" element={page} />
      </Routes></motion.div><BottomTabBar reading /></LayoutGroup>
    </motion.div>
  )
}
