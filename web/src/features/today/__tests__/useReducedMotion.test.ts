import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { renderHook, act } from '@testing-library/react'
import { useReducedMotion } from '../useReducedMotion'

/**
 * reduced-motion 双来源（技术方案 2.6.3）。
 * 交互稿缺陷：web 版缺 @media (prefers-reduced-motion)，仅靠 JS 类。
 * 规则：系统偏好 OR 应用内开关，任一开启即降级。
 */

function mockMatchMedia(matches: boolean) {
  const listeners: Array<() => void> = []
  const mql = {
    matches,
    media: '(prefers-reduced-motion: reduce)',
    addEventListener: (_: string, cb: () => void) => listeners.push(cb),
    removeEventListener: () => {},
    addListener: (cb: () => void) => listeners.push(cb),
    removeListener: () => {},
    dispatchEvent: () => false,
    onchange: null,
  }
  vi.stubGlobal('matchMedia', vi.fn().mockReturnValue(mql))
  return { mql, fire: () => listeners.forEach((f) => f()) }
}

const STORAGE_KEY = 'ec.prefs.v1'

beforeEach(() => {
  localStorage.clear()
})
afterEach(() => {
  vi.unstubAllGlobals()
})

describe('useReducedMotion', () => {
  it('系统未开启且应用开关关闭 → false', () => {
    mockMatchMedia(false)
    const { result } = renderHook(() => useReducedMotion())
    expect(result.current.reduced).toBe(false)
  })

  it('系统开启 → true', () => {
    mockMatchMedia(true)
    const { result } = renderHook(() => useReducedMotion())
    expect(result.current.reduced).toBe(true)
  })

  it('系统未开启但应用内开关打开 → true（或逻辑）', () => {
    mockMatchMedia(false)
    const { result } = renderHook(() => useReducedMotion())
    act(() => result.current.setManual(true))
    expect(result.current.reduced).toBe(true)
  })

  it('应用内开关持久化到 localStorage', () => {
    mockMatchMedia(false)
    const { result } = renderHook(() => useReducedMotion())
    act(() => result.current.setManual(true))
    const raw = localStorage.getItem(STORAGE_KEY)
    expect(raw).toBeTruthy()
    expect(JSON.parse(raw!).reducedMotion).toBe(true)
  })

  it('从 localStorage 恢复开关状态', () => {
    mockMatchMedia(false)
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ reducedMotion: true }))
    const { result } = renderHook(() => useReducedMotion())
    expect(result.current.manual).toBe(true)
    expect(result.current.reduced).toBe(true)
  })

  it('系统设置在运行时变化会同步（不只看初始值）', () => {
    const { fire } = mockMatchMedia(false)
    const { result } = renderHook(() => useReducedMotion())
    expect(result.current.reduced).toBe(false)

    // 模拟用户在系统设置里开启「减弱动态」
    const mm = window.matchMedia as unknown as { mockReturnValue: (v: unknown) => void }
    mm.mockReturnValue({
      matches: true,
      media: '(prefers-reduced-motion: reduce)',
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false,
      onchange: null,
    })
    act(() => fire())
    expect(result.current.reduced).toBe(true)
  })
})
