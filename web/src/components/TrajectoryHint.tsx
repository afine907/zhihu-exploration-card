import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { createPortal } from 'react-dom'
import { useI18n } from '../lib/i18n'

export const TRAIL_HINT_KEY = 'exploration.hide-trail-hint'
export const TRAIL_HINT_MS = 5000
export function TrajectoryHint() {
  const { t } = useI18n()
  const [hidden, setHidden] = useState(() => { try { return localStorage.getItem(TRAIL_HINT_KEY) === '1' } catch { return false } })
  const [skip, setSkip] = useState(false)
  const [paused, setPaused] = useState(false)
  const [position, setPosition] = useState({ top: 0, left: 16, width: 300, arrow: 200, mobile: true })
  const box = useRef<HTMLDivElement>(null)
  const remaining = useRef(TRAIL_HINT_MS)
  function toggleSkip(value: boolean) {
    setSkip(value)
    try { if (value) localStorage.setItem(TRAIL_HINT_KEY, '1'); else localStorage.removeItem(TRAIL_HINT_KEY) } catch { /* 当前提示仍可关闭。 */ }
  }
  useEffect(() => {
    if (hidden || paused) return
    const started = Date.now()
    const timer = setTimeout(() => setHidden(true), remaining.current)
    return () => { clearTimeout(timer); remaining.current = Math.max(0, remaining.current - (Date.now() - started)) }
  }, [hidden, paused])
  useLayoutEffect(() => {
    if (hidden) return
    function place() {
      const overlay = document.querySelector('[data-testid="reading-overlay"]')
      const target = Array.from((overlay ?? document).querySelectorAll<HTMLElement>('[data-trajectory-link]')).find((el) => el.getBoundingClientRect().width > 0)
      if (!target) { setHidden(true); return }
      const rect = target.getBoundingClientRect(), width = Math.min(300, innerWidth - 32), height = box.current?.offsetHeight ?? 140
      const mobile = innerWidth < 1024
      const left = mobile ? Math.max(16, Math.min(innerWidth - width - 16, rect.x + rect.width / 2 - width / 2)) : rect.right + 14
      const top = mobile ? Math.max(16, rect.top - height - 14) : Math.max(16, rect.y + rect.height / 2 - height / 2)
      setPosition({ top, left, width, mobile, arrow: mobile ? rect.x + rect.width / 2 - left : rect.y + rect.height / 2 - top })
    }
    place(); window.addEventListener('resize', place)
    return () => window.removeEventListener('resize', place)
  }, [hidden, t])
  if (hidden) return null
  const host = document.querySelector('[data-testid="reading-overlay"]') ?? document.body
  return createPortal(<div ref={box} role="dialog" aria-modal="false" aria-label={t('轨迹提示')} className="trajectory-hint"
    onMouseEnter={() => setPaused(true)} onMouseLeave={() => setPaused(Boolean(box.current?.contains(document.activeElement)))}
    onFocus={() => setPaused(true)} onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget)) setPaused(false) }}
    data-placement={position.mobile ? 'above' : 'right'} style={{ top: position.top, left: position.left, width: position.width, '--hint-arrow': `${position.arrow}px` } as CSSProperties}>
    <p>{t('阅览/收藏的卡片会放在这里哦！')}</p>
    <label><input type="checkbox" checked={skip} onChange={(e) => toggleSkip(e.target.checked)} />{t('下次不再出现')}</label>
    <button type="button" onClick={() => setHidden(true)}>{t('我知道了')}</button>
  </div>, host)
}
