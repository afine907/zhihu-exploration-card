import { useCallback, useRef, useState } from 'react'
import { api, ApiError, newIdempotencyKey } from '../../api/client'
import type { TodayView } from '../../api/types'

/**
 * 抽卡状态机（技术方案 2.6.1 / 2.3）。
 *
 * 三条不可退让的规则：
 *  1. 每次**主动**抽卡生成新幂等键 —— 否则「再抽一张」被服务端回放成同一张。
 *  2. 失败后的**重试**复用同一幂等键 —— 否则一次点击可能扣掉两张卡（内容即资源）。
 *  3. 池空（40904）不是错误，进入 exhausted 让 UI 切形态，不弹错误提示。
 *
 * 动效不可由用户调整：演出时长由产品统一设定（见 lib/motion.ts），
 * 不提供跳过入口；仅系统级 prefers-reduced-motion 会跳过等待。
 */

export type DrawPhase = 'idle' | 'flipping' | 'settled' | 'exhausted' | 'error'

interface Options {
  today: TodayView
  draw: (args: { idemKey: string }) => Promise<TodayView>
  reduced: () => boolean
  animationMs?: number
}

export interface DrawRitual {
  phase: DrawPhase
  today: TodayView
  canDraw: boolean
  onDraw: () => Promise<void>
  retry: () => Promise<void>
}

/** 等待动画结束。 */
function waitAnimation(ms: number): Promise<void> {
  if (ms <= 0) return Promise.resolve()
  return new Promise((resolve) => {
    setTimeout(resolve, ms)
  })
}

export function useDrawRitual({ today: initial, draw, reduced, animationMs = 650 }: Options): DrawRitual {
  const [phase, setPhase] = useState<DrawPhase>(() =>
    initial.drawState === 'exhausted' ? 'exhausted' : 'idle',
  )
  const [today, setToday] = useState<TodayView>(initial)

  const phaseRef = useRef<DrawPhase>(phase)
  phaseRef.current = phase
  // 重试复用键：仅在「上一次尝试失败」时保留，成功或新点击时清空
  const pendingKeyRef = useRef<string | null>(null)

  const run = useCallback(
    async (idemKey: string) => {
      setPhase('flipping')

      try {
        const res = await draw({ idemKey })
        // 新卡就位后才开始计算演出时长，慢响应也能播完整的翻面。
        setToday(res)
        pendingKeyRef.current = null
        await waitAnimation(reduced() ? 0 : animationMs)
        setPhase(res.remaining > 0 ? 'settled' : 'exhausted')
      } catch (e) {
        const code = e instanceof ApiError ? e.code : (e as { code?: number })?.code
        // 40304 游客额度用完（与池空/每日上限同类）：不是错误，刷新服务端计数后交给
        // 今日页的登录引导形态接管，不弹错误提示。
        if (code === 40904 || code === 40905 || code === 40304) {
          // 另一标签页可能已经用完额度；同步服务端计数，不能只换一个禁用按钮。
          try { setToday(await api.today()) } catch {
            setToday((old) => ({
              ...old,
              remaining: 0,
              // 40304 说明服务端认为额度已用完，本地计数可能滞后：
              // 必须把 drawnCount 抬到额度上，否则「登录引导」判定不成立，会退化成「已抽完」。
              drawnCount:
                code === 40304 ? Math.max(old.drawnCount, old.guestDrawLimit ?? old.drawnCount) : old.drawnCount,
              reason: code === 40904 ? 'caught_up' : code === 40905 ? 'daily_limit' : 'login_required',
            }))
          }
          setPhase('exhausted')
          pendingKeyRef.current = null
          return
        }
        pendingKeyRef.current = idemKey // 保留键供重试复用
        setPhase('error')
      }
    },
    [draw, reduced, animationMs],
  )

  const onDraw = useCallback(async () => {
    if (phaseRef.current === 'flipping') return // 防连点
    if (today.remaining <= 0) {
      setPhase('exhausted')
      return
    }
    await run(newIdempotencyKey())
  }, [run, today.remaining])

  const retry = useCallback(async () => {
    if (phaseRef.current === 'flipping') return
    const key = pendingKeyRef.current ?? newIdempotencyKey()
    await run(key)
  }, [run])

  return {
    phase,
    today,
    canDraw: today.remaining > 0 && phase !== 'flipping' && phase !== 'exhausted',
    onDraw,
    retry,
  }
}
