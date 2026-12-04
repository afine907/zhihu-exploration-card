import { AnimatePresence, motion } from 'motion/react'
import { useLocation, useOutlet } from 'react-router-dom'
import { pageVariants } from '../lib/motion'

/**
 * 壳布局内的页面过渡：底栏/侧栏保持不动，只让内容区做 180ms 的淡入上移。
 *
 * 为什么不用 <Routes> 重新挂载：AppShell 必须是持久布局（否则切 tab 时导航也会闪），
 * 所以路由改为嵌套结构，这里用 Outlet 的 pathname 作为 key 驱动 AnimatePresence。
 * initial={false} 保证首屏不播放动画，避免与视觉比对/首屏 CLS 冲突。
 */
export function AnimatedOutlet() {
  const location = useLocation()
  const outlet = useOutlet()

  return (
    <AnimatePresence mode="wait" initial={false}>
      <motion.div
        key={location.pathname}
        variants={pageVariants}
        initial="initial"
        animate="enter"
        exit="exit"
        className="min-h-full"
      >
        {outlet}
      </motion.div>
    </AnimatePresence>
  )
}
