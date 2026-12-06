import { useEffect, useRef } from 'react'
import { createPortal } from 'react-dom'

const COLOURS = ['#438ee2', '#a9c7ee', '#d0ac60', '#f7f0d5']

/** 翻面时从页面上沿散落的纸质彩带；1.06 秒内结束，不遮挡点击。 */
export function RibbonCelebration({ onComplete }: { onComplete: () => void }) {
  const root = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const pieces = root.current?.querySelectorAll<HTMLElement>('.celebration-ribbon')
    if (!pieces?.length) { onComplete(); return }
    const animations: Animation[] = []
    pieces.forEach((el, i) => {
      if (!el.animate) return
      const drift = ((i * 43) % 91) - 45
      const angle = (i * 73) % 180 - 90
      animations.push(el.animate([
        { transform: `translate(0,-30px) rotate(${angle}deg) rotateY(0deg)`, opacity: 0, offset: 0 },
        { transform: `translate(${drift * .4}px,${innerHeight * .10}px) rotate(${angle + 80}deg) rotateY(100deg)`, opacity: 1, offset: .16 },
        { transform: `translate(${drift}px,${innerHeight * .40}px) rotate(${angle + 200}deg) rotateY(240deg)`, opacity: .95, offset: .56 },
        { transform: `translate(${drift * .6}px,${innerHeight * .72}px) rotate(${angle + 330}deg) rotateY(380deg)`, opacity: 0, offset: 1 },
      ], { duration: 960, delay: (i % 6) * 20, fill: 'both', easing: 'cubic-bezier(.15,.45,.4,1)' }))
    })
    const timer = setTimeout(onComplete, 1080)
    window.addEventListener('exploration:reading-open', onComplete, { once: true })
    return () => { clearTimeout(timer); animations.forEach((a) => a.cancel()); window.removeEventListener('exploration:reading-open', onComplete) }
  }, [onComplete])
  return createPortal(<div ref={root} className="ribbon-celebration" data-testid="ribbon-celebration" aria-hidden="true">
    {Array.from({ length: 42 }, (_, i) => <i key={i} className="celebration-ribbon" style={{ left: `${5 + ((i * 67) % 91)}%`, top: `${(i % 4) * 8}px`, width: i % 3 === 0 ? 6 : 4, height: i % 3 === 0 ? 18 : 11, background: COLOURS[i % COLOURS.length], borderRadius: i % 4 === 0 ? '3px 1px' : '1px' }} />)}
    <span className="celebration-glow" />
  </div>, document.body)
}
