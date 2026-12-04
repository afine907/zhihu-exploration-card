import { useCallback, useRef, useState } from 'react'
import { ApiError, newIdempotencyKey } from '../../api/client'
import type { TodayView } from '../../api/types'

/**
 * 抽卡状态机（技术方案 2.6.1 / 2.3）。
 *
 * 三条不可退让的规则：
 *  1. 每次**主动**抽卡生成新幂等键 —— 否则「再抽一张」被服务端回放成同一张。
 *  2. 失败后的**重试**复用同一幂等键 —— 否则一次点击可能扣掉两张卡（内容即资源）。
 *  3. 池空（40904）不是错误，进入 exhausted 让 UI 切形态，不弹错误提示。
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
  skipRequested: boolean
  requestSkip: () => void
  onDraw: () => Promise<void>
  retry: () => Promise<void>
}

/** 等待动画结束；支持中途被 requestSkip 打断。 */
function waitAnimation(ms: number, isSkipped: () => boolean): Promise<void> {
  if (ms <= 0) return Promise.resolve()
  return new Promise((resolve) => {
    const started = Date.now()
    const tick = () => {
      if (isSkipped() || Date.now() - started >= ms) {
        resolve()
        return
      }
      setTimeout(tick, 30)
    }
    tick()
  })
}

export function useDrawRitual({ today: initial, draw, reduced, animationMs = 650 }: Options): DrawRitual {
  const [phase, setPhase] = useState<DrawPhase>(() =>
    initial.drawState === 'exhausted' ? 'exhausted' : 'idle',
  )
  const [today, setToday] = useState<TodayView>(initial)
  const [skipRequested, setSkipRequested] = useState(false)

  const phaseRef = useRef<DrawPhase>(phase)
  phaseRef.current = phase
  const skipRef = useRef(false)
  // 重试复用键：仅在「上一次尝试失败」时保留，成功或新点击时清空
  const pendingKeyRef = useRef<string | null>(null)

  const requestSkip = useCallback(() => {
    skipRef.current = true
    setSkipRequested(true)
  }, [])

  const run = useCallback(
    async (idemKey: string) => {
      setPhase('flipping')
      skipRef.current = false
      setSkipRequested(false)

      const anim = reduced() ? Promise.resolve() : waitAnimation(animationMs, () => skipRef.current)
      try {
        const [res] = await Promise.all([draw({ idemKey }), anim])
        setToday(res)
        pendingKeyRef.current = null
        setPhase(res.remaining > 0 ? 'settled' : 'exhausted')
      } catch (e) {
        const code = e instanceof ApiError ? e.code : (e as { code?: number })?.code
        if (code === 40904) {
          // 池空：静默切形态，不当错误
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
    canDraw: today.remaining > 0 && phase !== 'flipping',
    skipRequested,
    requestSkip,
    onDraw,
    retry,
  }
}
