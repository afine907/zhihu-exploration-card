import { useEffect, useState } from 'react'

/**
 * 系统级「减弱动态」偏好。
 *
 * 产品要求动效不可由应用内调整，因此这里只读操作系统设置，不再写入 localStorage。
 * 抽卡等待、阅读页 Overlay 等 JS 侧时序据此退化；视觉层由 MotionConfig
 * `reducedMotion="user"` 与 styles.css 的媒体查询共同兜底。
 */

const QUERY = '(prefers-reduced-motion: reduce)'

function systemPrefersReduced(): boolean {
  if (typeof window === 'undefined' || !window.matchMedia) return false
  return window.matchMedia(QUERY).matches
}

function subscribeSystem(cb: () => void): () => void {
  if (typeof window === 'undefined' || !window.matchMedia) return () => {}
  const mql = window.matchMedia(QUERY)
  if (mql.addEventListener) {
    mql.addEventListener('change', cb)
    return () => mql.removeEventListener('change', cb)
  }
  // Safari < 14
  mql.addListener?.(cb)
  return () => mql.removeListener?.(cb)
}

export function useReducedMotion(): boolean {
  const [reduced, setReduced] = useState<boolean>(systemPrefersReduced)

  useEffect(() => {
    return subscribeSystem(() => setReduced(systemPrefersReduced()))
  }, [])

  return reduced
}
