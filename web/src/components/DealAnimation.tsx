import { forwardRef, useEffect, useRef } from 'react'
import { createPortal } from 'react-dom'
import type { DrawnCard } from '../api/types'
import { CardFace } from './ExplorationCard'

type Bounds = { x: number; y: number; width: number; height: number }
export type DealSpec = { id: number; oldCard?: DrawnCard; from: Bounds; destination: Bounds; machine: Bounds; duration: number }

/** 装饰性的纸牌发射器；按钮仍是独立的原生按钮。 */
export const DealerMachine = forwardRef<HTMLDivElement, { active: boolean }>(function DealerMachine({ active }, ref) {
  return <div ref={ref} className={`dealer-machine ${active ? 'is-dealing' : ''}`} aria-hidden="true" data-testid="dealer-machine">
    <div className="dealer-machine-shell"><span className="dealer-light" /><span className="dealer-slot" /><span className="dealer-light" /></div>
    <span className="dealer-machine-foot" />
  </div>
})

/** 卡背竖直发射、平稳落到原卡台。只操作视觉副本，不创建抽卡/阅读记录。 */
export function DealAnimation({ deal, onComplete }: { deal: DealSpec; onComplete: () => void }) {
  const incoming = useRef<HTMLDivElement>(null)
  const outgoing = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!incoming.current?.animate) { onComplete(); return }
    const { destination: to, machine, duration, from } = deal
    const centerX = to.x + to.width / 2, centerY = to.y + to.height / 2
    const machineX = machine.x + machine.width / 2, machineY = machine.y + machine.height / 2
    const startY = machineY - centerY
    const topY = Math.max(38, to.y * .28) + to.height * .11 - centerY
    const swing = Math.min(52, to.width * .14)
    const transform = (x: number, y: number, scale: number, angle: number) => `translate(${x}px,${y}px) scale(${scale}) rotate(${angle}deg)`
    const animation = incoming.current.animate([
      { transform: transform(0, startY, .15, 0), opacity: 0, offset: 0 },
      { transform: transform(0, startY - 18, .2, 0), opacity: 1, offset: .1 },
      { transform: transform(0, topY, .24, 0), opacity: 1, offset: .30, easing: 'cubic-bezier(.2,.7,.3,1)' },
      { transform: transform(0, topY * .78, .42, 0), opacity: 1, offset: .50 },
      { transform: transform(0, topY * .36, .73, 0), opacity: 1, offset: .75, easing: 'ease-out' },
      { transform: transform(0, 0, 1, 0), opacity: 1, offset: 1 },
    ], { duration, fill: 'forwards', easing: 'cubic-bezier(.22,.62,.38,1)' })
    const old = outgoing.current?.animate([
      { transform: 'translate(0,0) scale(1) rotate(0deg)', opacity: 1, offset: 0 },
      { transform: transform(swing, 12, .88, 8), opacity: .9, offset: .28 },
      { transform: transform(machineX - from.x - from.width / 2, machineY - from.y - from.height / 2, .16, -5), opacity: 0, offset: 1 },
    ], { duration: 340, fill: 'forwards', easing: 'ease-in' })
    let done = false
    const finish = () => { if (!done) { done = true; onComplete() } }
    animation.onfinish = finish
    const timer = setTimeout(finish, duration + 100)
    window.addEventListener('resize', finish, { once: true })
    window.addEventListener('exploration:reading-open', finish, { once: true })
    return () => { clearTimeout(timer); animation.cancel(); old?.cancel(); window.removeEventListener('resize', finish); window.removeEventListener('exploration:reading-open', finish) }
  }, [deal, onComplete])
  return createPortal(<div aria-hidden="true" className="deal-animation" ref={(el) => el?.setAttribute('inert', '')}>
    {deal.oldCard && <div ref={outgoing} data-testid="return-to-deck" className="deal-floating-card" style={{ left: deal.from.x, top: deal.from.y, width: deal.from.width, height: deal.from.height }}><CardFace card={deal.oldCard} decorative className="h-full w-full" /></div>}
    <div ref={incoming} data-testid="dealing-card" className="deal-floating-card deal-incoming" style={{ left: deal.destination.x, top: deal.destination.y, width: deal.destination.width, height: deal.destination.height }}><img src="/illustrations/card-back.webp" alt="" /></div>
  </div>, document.body)
}
