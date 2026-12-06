import { useEffect, useRef } from 'react'
import { createPortal } from 'react-dom'

const COLOURS = ['#438ee2', '#80addf', '#d0ac60', '#e7c882']
const PIECE_COUNT = 28
const PIECE_SIZES = [5, 7, 10, 13, 16]
const FALL_TIMES = [970, 1170, 1390, 1600, 1810]
const BURST_TIME = 150

/** 纸片在翻面时迅速散开，随后保持轻微转动，缓慢落下。 */
export function RibbonCelebration({ onComplete }: { onComplete: () => void }) {
  const root = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const layer = root.current
    if (!layer?.animate) {
      onComplete()
      return
    }
    const { clientWidth: width, clientHeight: height } = layer
    const pieces = Array.from(layer.querySelectorAll<HTMLElement>('.celebration-ribbon'))
    const animations = pieces.map((piece, index) => {
      const sizeIndex = (index * 3) % PIECE_SIZES.length
      const duration = FALL_TIMES[sizeIndex] + (index * 47) % 165
      const delay = (index * 17) % 49
      const burstEnd = BURST_TIME / duration
      const side = index % 2 === 0 ? -1 : 1
      const spread = ((index * 53) % 97) / 96
      const angle = (index * 73) % 160 - 80
      const distance = side * width * (.06 + spread * .35)
      const lift = -height * (.025 + ((index * 19) % 91) / 1000)
      const drop = height * (.54 + ((index * 31) % 26) / 100)
      const drift = ((index * 47) % 71 - 35) * Math.min(1, width / 520)
      const spin = 70 + (index * 37) % 120
      const transform = (x: number, y: number, turn: number, squash: number) =>
        `translate(${x}px, ${y}px) rotate(${angle + side * turn}deg) scaleY(${squash})`

      return piece.animate([
        { offset: 0, transform: transform(0, 0, 0, 1), opacity: .85, easing: 'cubic-bezier(.12,.78,.28,1)' },
        { offset: burstEnd, transform: transform(distance, lift, spin * .22, .95), opacity: 1, easing: 'cubic-bezier(.44,.12,.57,.95)' },
        { offset: .52, transform: transform(distance + drift, drop * .36, spin * .5, .88), opacity: .95, easing: 'ease-in-out' },
        { offset: .82, transform: transform(distance - drift * .32, drop * .73, spin * .8, 1), opacity: .85 },
        { offset: 1, transform: transform(distance + drift * .56, drop, spin, .9), opacity: 0 },
      ], { duration, delay, fill: 'forwards' })
    })
    void Promise.all(animations.map(animation => animation.finished)).then(onComplete, () => {})
    window.addEventListener('exploration:reading-open', onComplete, { once: true })
    return () => {
      animations.forEach(animation => animation.cancel())
      window.removeEventListener('exploration:reading-open', onComplete)
    }
  }, [onComplete])
  return createPortal(<div ref={root} className="ribbon-celebration" data-testid="ribbon-celebration" aria-hidden="true">
    {Array.from({ length: PIECE_COUNT }, (_, index) => (
      <i key={index} className="celebration-ribbon" style={{
        left: index % 2 === 0 ? '45%' : '55%',
        top: `${13 + index % 4}%`,
        width: PIECE_SIZES[(index * 3) % PIECE_SIZES.length],
        aspectRatio: index % 3 === 0 ? '1.2' : '1',
        background: COLOURS[index % COLOURS.length],
      }} />
    ))}
    <span className="celebration-glow" />
  </div>, document.body)
}
