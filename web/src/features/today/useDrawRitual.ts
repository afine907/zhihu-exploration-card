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
 * 动效不可由用户调整：演出时长由产品统一设定（见 lib/motion.ts 的 DRAW_TIMELINE），
 * 不提供跳过入口；仅系统级 prefers-reduced-motion 会跳过等待。
 */

export type DrawPhase = 'idle' | 'flipping' | 'settled' | 'exhausted' | 'error'

interface Options {
  today: TodayView
  draw: (args: { idemKey: string }) => Promise<TodayView>
  reduced: () => boolean
  /** 演出总时长；传函数则在实际抽卡那一刻取值（连抽要自动压缩时长） */
  animationMs?: number | (() => number)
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

      // 计时从点击那一刻开始，不等接口；接口慢也不会把演出拉长到不可接受
      const ms = reduced() ? 0 : typeof animationMs === 'function' ? animationMs() : animationMs
      const anim = waitAnimation(ms)
      try {
        const res = await draw({ idemKey })
        // 立即挂载新卡：卡面必须在翻面动画结束前就位，否则「翻出来的是占位」。
        // 相位仍保持 flipping，等演出走完再落定。
        setToday(res)
        pendingKeyRef.current = null
        await anim
        setPhase(res.remaining > 0 ? 'settled' : 'exhausted')
      } catch (e) {
        const code = e instanceof ApiError ? e.code : (e as { code?: number })?.code
        if (code === 40904 || code === 40905) {
          // 另一标签页可能已经用完额度；同步服务端计数，不能只换一个禁用按钮。
          try { setToday(await api.today()) } catch {
            setToday((old) => ({ ...old, remaining: 0, reason: code === 40905 ? 'daily_limit' : 'caught_up' }))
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
