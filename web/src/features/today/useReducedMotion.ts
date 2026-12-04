import { useCallback, useEffect, useState } from 'react'

/**
 * 减弱动态效果：系统 prefers-reduced-motion 与应用内开关的**或**逻辑（技术方案 2.6.3）。
 *
 * 交互稿缺陷：5 个动效文件均无 @media (prefers-reduced-motion)，仅靠 JS 类名切换；
 * 规格文档却明确要求两者都支持。这里以系统监听为准实时同步。
 */

const STORAGE_KEY = 'ec.prefs.v1'
const QUERY = '(prefers-reduced-motion: reduce)'

interface Prefs {
  reducedMotion?: boolean
  fontScale?: number
}

function readPrefs(): Prefs {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    return raw ? (JSON.parse(raw) as Prefs) : {}
  } catch {
    return {}
  }
}

function writePrefs(patch: Prefs) {
  try {
    const next = { ...readPrefs(), ...patch }
    localStorage.setItem(STORAGE_KEY, JSON.stringify(next))
  } catch {
    // 隐私模式下 localStorage 不可写，忽略即可（不影响本次会话）
  }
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

function systemPrefersReduced(): boolean {
  if (typeof window === 'undefined' || !window.matchMedia) return false
  return window.matchMedia(QUERY).matches
}

export interface ReducedMotionState {
  reduced: boolean
  system: boolean
  manual: boolean
  setManual: (v: boolean) => void
}

export function useReducedMotion(): ReducedMotionState {
  const [system, setSystem] = useState<boolean>(systemPrefersReduced)
  const [manual, setManualState] = useState<boolean>(() => readPrefs().reducedMotion === true)

  useEffect(() => {
    return subscribeSystem(() => setSystem(systemPrefersReduced()))
  }, [])

  const setManual = useCallback((v: boolean) => {
    setManualState(v)
    writePrefs({ reducedMotion: v })
  }, [])

  return { reduced: system || manual, system, manual, setManual }
}
