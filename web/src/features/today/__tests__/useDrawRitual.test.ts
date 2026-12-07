import { describe, it, expect, vi, beforeEach } from 'vitest'
import { renderHook, act, waitFor } from '@testing-library/react'
import { useDrawRitual } from '../useDrawRitual'
import type { TodayView } from '../../../api/types'

/**
 * 抽卡状态机（技术方案 2.6.1）。
 * 关键不变量：
 *  1. 每次主动抽卡生成新幂等键（否则「再抽一张」会被回放成同一张）
 *  2. 同一次点击的重试复用同一幂等键（否则一次点击扣两张卡）
 *  3. 池空 → exhausted，不进入 error
 *  4. flipping 期间的重复点击被守卫拦下
 */

function makeToday(over: Partial<TodayView> = {}): TodayView {
  return {
    bizDate: '2026-12-04',
    drawState: 'fresh',
    poolSize: 5,
    drawnCount: 0,
    remaining: 5,
    drawnCards: [],
    justDrawn: null,
    cardBack: { cardNoLabel: 'NO. ???', brandMark: 'ZHIHU · EXPLORE' },
    nextResetAt: '2026-12-05T04:00:00+08:00',
    ...over,
  }
}

const reducedOff = () => false

beforeEach(() => {
  vi.restoreAllMocks()
})

describe('useDrawRitual', () => {
  it('抽卡成功：动画与请求都结束后进入 settled，并记录 justDrawn', async () => {
    const res = makeToday({ drawState: 'partial', drawnCount: 1, remaining: 4 })
    const api = vi.fn().mockResolvedValue(res)
    const { result } = renderHook(() =>
      useDrawRitual({ today: makeToday(), draw: api, reduced: reducedOff, animationMs: 0 }),
    )

    await act(async () => {
      await result.current.onDraw()
    })

    expect(api).toHaveBeenCalledTimes(1)
    expect(result.current.phase).toBe('settled')
    expect(result.current.today.remaining).toBe(4)
  })

  it('每次主动抽卡必须使用不同幂等键', async () => {
    const api = vi.fn()
      .mockResolvedValueOnce(makeToday({ drawState: 'partial', drawnCount: 1, remaining: 4 }))
      .mockResolvedValueOnce(makeToday({ drawState: 'partial', drawnCount: 2, remaining: 3 }))
    const { result } = renderHook(() =>
      useDrawRitual({ today: makeToday(), draw: api, reduced: reducedOff, animationMs: 0 }),
    )

    await act(async () => { await result.current.onDraw() })
    await act(async () => { await result.current.onDraw() })

    const k1 = api.mock.calls[0][0].idemKey
    const k2 = api.mock.calls[1][0].idemKey
    expect(k1).toBeTruthy()
    expect(k2).toBeTruthy()
    expect(k1).not.toBe(k2)
  })

  it('失败后重试必须复用同一幂等键（避免一次点击扣两张卡）', async () => {
    const api = vi.fn()
      .mockRejectedValueOnce(new Error('network'))
      .mockResolvedValueOnce(makeToday({ drawState: 'partial', drawnCount: 1, remaining: 4 }))
    const { result } = renderHook(() =>
      useDrawRitual({ today: makeToday(), draw: api, reduced: reducedOff, animationMs: 0 }),
    )

    await act(async () => { await result.current.onDraw() })
    expect(result.current.phase).toBe('error')

    await act(async () => { await result.current.retry() })

    const k1 = api.mock.calls[0][0].idemKey
    const k2 = api.mock.calls[1][0].idemKey
    expect(k2).toBe(k1)
    expect(result.current.phase).toBe('settled')
  })

  it('池空错误（40904）进入 exhausted 而非 error', async () => {
    const api = vi.fn().mockRejectedValue({ code: 40904, message: 'pool exhausted' })
    const { result } = renderHook(() =>
      useDrawRitual({ today: makeToday({ remaining: 0 }), draw: api, reduced: reducedOff, animationMs: 0 }),
    )

    await act(async () => { await result.current.onDraw() })

    expect(result.current.phase).toBe('exhausted')
  })

  it('remaining=0 时不发请求', async () => {
    const api = vi.fn()
    const { result } = renderHook(() =>
      useDrawRitual({ today: makeToday({ remaining: 0 }), draw: api, reduced: reducedOff, animationMs: 0 }),
    )

    await act(async () => { await result.current.onDraw() })

    expect(api).not.toHaveBeenCalled()
    expect(result.current.phase).toBe('exhausted')
  })

  it('flipping 期间重复点击被守卫拦下，只发一次请求', async () => {
    let resolveDraw: (v: TodayView) => void = () => {}
    const api = vi.fn().mockImplementation(
      () => new Promise<TodayView>((r) => { resolveDraw = r }),
    )
    const { result } = renderHook(() =>
      useDrawRitual({ today: makeToday(), draw: api, reduced: reducedOff, animationMs: 0 }),
    )

    let p1: Promise<void>
    act(() => { p1 = result.current.onDraw() })
    act(() => { void result.current.onDraw() }) // 并发第二次点击

    expect(result.current.phase).toBe('flipping')
    expect(api).toHaveBeenCalledTimes(1)

    await act(async () => {
      resolveDraw(makeToday({ drawState: 'partial', drawnCount: 1, remaining: 4 }))
      await p1!
    })
    expect(result.current.phase).toBe('settled')
  })

  it('reduced-motion 下不等待动画，直接落定', async () => {
    const api = vi.fn().mockResolvedValue(makeToday({ drawState: 'partial', drawnCount: 1, remaining: 4 }))
    const { result } = renderHook(() =>
      useDrawRitual({ today: makeToday(), draw: api, reduced: () => true, animationMs: 650 }),
    )

    const started = Date.now()
    await act(async () => { await result.current.onDraw() })
    const elapsed = Date.now() - started

    expect(elapsed).toBeLessThan(300) // 未等待 650ms
    expect(result.current.phase).toBe('settled')
  })

  it('抽空后 phase 变为 exhausted', async () => {
    const api = vi.fn().mockResolvedValue(makeToday({ drawState: 'exhausted', drawnCount: 5, remaining: 0 }))
    const { result } = renderHook(() =>
      useDrawRitual({ today: makeToday({ remaining: 1, drawnCount: 4 }), draw: api, reduced: reducedOff, animationMs: 0 }),
    )

    await act(async () => { await result.current.onDraw() })

    expect(result.current.phase).toBe('exhausted')
    expect(result.current.canDraw).toBe(false)
  })

  /**
   * 演出回归：新卡必须在翻面动画结束前就挂载，否则「翻出来的是一张空占位卡」。
   * 因此接口一返回就更新 today，但相位要等演出时长走完才落定。
   */
  it('接口返回后立即更新 today，但演出未走完前仍是 flipping', async () => {
    vi.useFakeTimers()
    try {
      const api = vi.fn().mockResolvedValue(makeToday({ drawState: 'partial', drawnCount: 1, remaining: 4 }))
      const { result } = renderHook(() =>
        useDrawRitual({ today: makeToday(), draw: api, reduced: reducedOff, animationMs: 1600 }),
      )

      act(() => { void result.current.onDraw() })
      // 只让微任务跑完（接口 resolve），不推进定时器
      await act(async () => { await Promise.resolve() })

      expect(result.current.today.remaining).toBe(4) // 卡面已可挂载
      expect(result.current.phase).toBe('flipping') // 演出还没结束

      await act(async () => { vi.advanceTimersByTime(1600) })
      expect(result.current.phase).toBe('settled')
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('游客额度用完（40304）', () => {
  it('刷新快照失败时也要把本地视图抬到「需要登录」，不能退化成已抽完', async () => {
    const { api } = await import('../../../api/client')
    vi.spyOn(api, 'today').mockRejectedValue(new Error('offline'))
    const draw = vi.fn().mockRejectedValue({ code: 40304, message: 'guest draw limit' })

    const { result } = renderHook(() =>
      useDrawRitual({
        // 本地滞后：还是 2 张
        today: makeToday({ drawState: 'partial', drawnCount: 2, remaining: 1, availableCount: 18, guestDrawLimit: 3, dailyLimit: 10 }),
        draw,
        reduced: reducedOff,
        animationMs: 0,
      }),
    )

    await act(async () => { await result.current.onDraw() })

    expect(result.current.phase).toBe('exhausted')
    expect(result.current.today.reason).toBe('login_required')
    expect(result.current.today.remaining).toBe(0)
    // 关键：drawnCount 必须被抬到额度上，否则今日页的 login gate 判定不成立
    expect(result.current.today.drawnCount).toBe(3)
  })

  it('刷新成功时以服务端快照为准', async () => {
    const { api } = await import('../../../api/client')
    const fresh = makeToday({ drawState: 'exhausted', drawnCount: 3, remaining: 0, availableCount: 17, guestDrawLimit: 3, dailyLimit: 10, reason: 'login_required' })
    vi.spyOn(api, 'today').mockResolvedValue(fresh)
    const draw = vi.fn().mockRejectedValue({ code: 40304, message: 'guest draw limit' })

    const { result } = renderHook(() =>
      useDrawRitual({ today: makeToday({ drawnCount: 2, remaining: 1 }), draw, reduced: reducedOff, animationMs: 0 }),
    )

    await act(async () => { await result.current.onDraw() })

    expect(result.current.today).toEqual(fresh)
    expect(result.current.phase).toBe('exhausted')
  })
})
