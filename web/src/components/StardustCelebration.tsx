import { useEffect, useRef } from 'react'
import { createPortal } from 'react-dom'
import type { FxAnchor } from './DrawFx'

const DUST = 48
const BURST_MS = 190

export function StardustCelebration({ anchor, onComplete }: { anchor: FxAnchor; onComplete: () => void }) {
  const layer = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!layer.current?.animate) {
      onComplete()
      return
    }

    const particles = Array.from(layer.current.querySelectorAll<HTMLElement>('.stardust-particle'))
    const glints: Animation[] = []
    const flights = particles.map((particle, index) => {
      const angle = index * 2.39996
      const spread = ((index * 39) % 89) / 88
      const acrossFace = index % 7 === 3 && index % 6 !== 0
      const side = Math.cos(angle) < 0 ? -1 : 1
      const radius = acrossFace ? .21 + spread * .22 : .51 + spread * .23
      const x = side * Math.min(anchor.w * radius, window.innerWidth * .46)
      const y = Math.sin(angle) * anchor.h * (.25 + spread * .25)
      const duration = 1450 + ((index * 127) % 1010)
      const delay = (index * 19) % 109
      const drop = Math.min(380, window.innerHeight * (.18 + ((index * 29) % 30) / 100))
      const drift = (index * 51) % 33 - 16
      const brightness = acrossFace ? .52 : 1
      const move = (dx: number, dy: number) => `translate3d(${dx}px, ${dy}px, 0)`
      const flight = particle.animate([
        { offset: 0, transform: move(x * .76, y * .54), opacity: 0, easing: 'cubic-bezier(.08,.76,.2,1)' },
        { offset: BURST_MS / duration, transform: move(x, y), opacity: brightness, easing: 'cubic-bezier(.42,.03,.63,.85)' },
        { offset: .59, transform: move(x + drift * .62, y + drop * .28), opacity: brightness * .92 },
        { offset: .85, transform: move(x + drift, y + drop * .75), opacity: brightness * .73 },
        { offset: 1, transform: move(x + drift * .74, y + drop), opacity: 0 },
      ], { duration, delay, fill: 'forwards' })

      const glint = particle.firstElementChild?.animate([
        { opacity: .4, transform: 'scale(.65)' },
        { opacity: 1, transform: 'scale(1.24)', offset: .42 },
        { opacity: .55, transform: 'scale(.8)' },
      ], { duration: 480 + (index * 73) % 410, delay: (index * 19) % 320, iterations: Infinity, easing: 'ease-in-out' })

      if (glint) glints.push(glint)
      return flight
    })
    void Promise.all(flights.map(flight => flight.finished)).then(onComplete, () => {})

    window.addEventListener('exploration:reading-open', onComplete, { once: true })
    return () => {
      for (const animation of [...flights, ...glints]) animation.cancel()
      window.removeEventListener('exploration:reading-open', onComplete)
    }
  }, [anchor, onComplete])

  const centre = { left: anchor.x + anchor.w / 2, top: anchor.y + anchor.h / 2 }
  return createPortal(
    <div className="stardust-celebration" ref={layer} data-testid="stardust-celebration" aria-hidden="true">
      <div className="stardust-aura" style={{ ...centre, width: anchor.w * 2.65, height: anchor.h * 1.6 }} />
      <div className="stardust-rays" style={{ ...centre, width: anchor.h * 2.1, height: anchor.h * 2.1 }} />
      <div className="stardust-rim" style={{ left: anchor.x, top: anchor.y, width: anchor.w, height: anchor.h }} />
      {Array.from({ length: DUST }, (_, index) => {
        const isStar = index % 6 === 0
        const size = isStar ? 4.5 + (index * 7) % 5 * .75 : 1 + (index * 3) % 8 * .24
        return <span key={index} className="stardust-particle" style={{ ...centre, width: size, height: size }}>
          <i className={isStar ? 'stardust-star' : 'stardust-speck'} data-ice={index % 3 === 0 || undefined} />
        </span>
      })}
    </div>,
    document.body,
  )
}
