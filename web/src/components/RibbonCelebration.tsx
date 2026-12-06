import { useEffect, useRef } from 'react'
import { createPortal } from 'react-dom'

const COLOURS = ['#438ee2', '#80addf', '#d0ac60', '#e7c882']
const PIECE_COUNT = 28
const FALL_DURATION = 1460
const MAX_DELAY = 48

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
      const side = index % 2 === 0 ? -1 : 1
      const spread = ((index * 53) % 97) / 96
      const angle = (index * 73) % 160 - 80
      const distance = side * width * (.06 + spread * .35)
      const lift = -height * (.035 + ((index * 19) % 67) / 1000)
      const drop = height * (.52 + ((index * 31) % 17) / 100)
      const transform = (x: number, y: number, turn: number, squash: number) =>
        `translate(${x}px, ${y}px) rotate(${angle + side * turn}deg) scaleY(${squash})`

      return piece.animate([
        { offset: 0, transform: transform(0, 0, 0, 1), opacity: .85, easing: 'cubic-bezier(.12,.78,.28,1)' },
        { offset: .12, transform: transform(distance, lift, 35, .95), opacity: 1, easing: 'cubic-bezier(.44,.12,.57,.95)' },
        { offset: .56, transform: transform(distance * 1.04, drop * .38, 75, .84), opacity: .95 },
        { offset: .84, transform: transform(distance * .94, drop * .80, 105, 1), opacity: .8 },
        { offset: 1, transform: transform(distance, drop, 140, .9), opacity: 0 },
      ], { duration: FALL_DURATION, delay: (index % 5) * 12, fill: 'forwards' })
    })
    const timer = setTimeout(onComplete, FALL_DURATION + MAX_DELAY + 20)
    window.addEventListener('exploration:reading-open', onComplete, { once: true })
    return () => { clearTimeout(timer); animations.forEach((a) => a.cancel()); window.removeEventListener('exploration:reading-open', onComplete) }
  }, [onComplete])
  return createPortal(<div ref={root} className="ribbon-celebration" data-testid="ribbon-celebration" aria-hidden="true">
    {Array.from({ length: PIECE_COUNT }, (_, index) => (
      <i key={index} className="celebration-ribbon" style={{
        left: index % 2 === 0 ? '45%' : '55%',
        top: `${13 + index % 4}%`,
        width: 8 + index % 5,
        aspectRatio: index % 3 === 0 ? '1.2' : '1',
        background: COLOURS[index % COLOURS.length],
      }} />
    ))}
    <span className="celebration-glow" />
  </div>, document.body)
}
