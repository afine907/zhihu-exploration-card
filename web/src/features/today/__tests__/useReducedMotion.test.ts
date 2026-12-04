import { describe, it, expect, afterEach, vi } from 'vitest'
import { renderHook, act } from '@testing-library/react'
import { useReducedMotion } from '../useReducedMotion'

/**
 * 动效不可由应用内调整，因此这里只验证系统偏好：
 * 初始值 + 运行时变化都生效，且不再写 localStorage。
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

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('useReducedMotion', () => {
  it('系统未开启 → false', () => {
    mockMatchMedia(false)
    const { result } = renderHook(() => useReducedMotion())
    expect(result.current).toBe(false)
  })

  it('系统开启 → true', () => {
    mockMatchMedia(true)
    const { result } = renderHook(() => useReducedMotion())
    expect(result.current).toBe(true)
  })

  it('不写入任何应用内偏好', () => {
    mockMatchMedia(false)
    const before = localStorage.length
    renderHook(() => useReducedMotion())
    expect(localStorage.length).toBe(before)
  })

  it('系统设置在运行时变化会同步', () => {
    const { fire } = mockMatchMedia(false)
    const { result } = renderHook(() => useReducedMotion())
    expect(result.current).toBe(false)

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
    expect(result.current).toBe(true)
  })
})
