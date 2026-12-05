import { useEffect, useRef } from 'react'
import { createPortal } from 'react-dom'
import type { DrawnCard } from '../api/types'
import { CardFace } from './ExplorationCard'

type Bounds = { x: number; y: number; width: number; height: number }
export interface CardFlightSpec {
  id: number
  card: DrawnCard
  from: Bounds
  to: Bounds
  duration: number
}

export function trajectoryTarget() {
  return Array.from(document.querySelectorAll<HTMLElement>('[data-trajectory-link]'))
    .find((element) => element.getBoundingClientRect().width > 0)
}

/** 已有卡片的视觉缩略图，不复制记录、不额外请求抽卡接口。 */
export function CardFlight({ flight, onComplete }: { flight: CardFlightSpec; onComplete: () => void }) {
  const frame = useRef<HTMLDivElement | null>(null)
  useEffect(() => {
    const element = frame.current
    if (!element?.animate) { onComplete(); return }
    const { from, to, duration } = flight
    const dx = to.x + to.width / 2 - from.x - from.width / 2
    const dy = to.y + to.height / 2 - from.y - from.height / 2
    const direction = dx < 0 ? -1 : 1
    const small = Math.min(26 / from.width, 32 / from.height)
    const animation = element.animate([
      { transform: 'translate(0,0) scale(1) rotate(0deg)', opacity: 1, offset: 0 },
      { transform: `translate(${direction * 18}px,-14px) scale(.32) rotate(${direction * 3}deg)`, opacity: 1, offset: .16 },
      { transform: `translate(${dx * .52 + direction * 24}px,${dy * .4 - 24}px) scale(.24) rotate(${direction * 7}deg)`, opacity: 1, offset: .58 },
      { transform: `translate(${dx}px,${dy}px) scale(${small}) rotate(0deg)`, opacity: .9, offset: .9 },
      { transform: `translate(${dx}px,${dy}px) scale(${small * .4}) rotate(0deg)`, opacity: 0, offset: 1 },
    ], { duration, easing: 'cubic-bezier(.25,.1,.25,1)', fill: 'forwards' })
    const landed: Animation[] = []
    let finished = false
    let animationFinished = false
    function finish() {
      if (finished) return
      finished = true
      onComplete()
    }
    function arrive() {
      if (finished) return
      animationFinished = true
      const target = trajectoryTarget()
      const icon = target?.querySelector('svg')
      if (target?.animate) {
        const base = getComputedStyle(target)
        const color = base.color, backgroundColor = base.backgroundColor
        landed.push(target.animate([
          { color, backgroundColor },
          { color: '#056de8', backgroundColor: '#d9e8fd', offset: .28 },
          { color, backgroundColor },
        ], { duration: 680, easing: 'ease-out' }))
      }
      if (icon?.animate) landed.push(icon.animate([
        { transform: 'scale(1)', opacity: 1 },
        { transform: 'scale(1.2)', opacity: 1 },
        { transform: 'scale(1)', opacity: 1 },
      ], { duration: 400, easing: 'ease-out' }))
      finish()
    }
    animation.onfinish = arrive
    const fallback = setTimeout(arrive, duration + 100)
    window.addEventListener('resize', finish, { once: true })
    window.addEventListener('exploration:reading-open', finish, { once: true })
    return () => {
      clearTimeout(fallback)
      animation.cancel()
      if (!animationFinished) landed.forEach((pulse) => pulse.cancel())
      window.removeEventListener('resize', finish)
      window.removeEventListener('exploration:reading-open', finish)
    }
  }, [flight, onComplete])
  return createPortal(<div ref={(node) => { frame.current = node; node?.setAttribute('inert', '') }} aria-hidden="true" data-testid="card-flight" data-card-no={flight.card.cardNo}
    className="trajectory-card-flight" style={{ left: flight.from.x, top: flight.from.y, width: flight.from.width, height: flight.from.height }}>
    <CardFace card={flight.card} decorative className="h-full w-full" />
  </div>, document.body)
}
