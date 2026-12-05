import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { CSSProperties } from 'react'
import { createPortal } from 'react-dom'
import { useI18n } from '../lib/i18n'

export const TRAIL_HINT_KEY = 'exploration.hide-trail-hint'
export function TrajectoryHint() {
  const { t } = useI18n()
  const [hidden, setHidden] = useState(() => { try { return localStorage.getItem(TRAIL_HINT_KEY) === '1' } catch { return false } })
  const [skip, setSkip] = useState(false)
  const [position, setPosition] = useState({ top: 0, left: 16, width: 300, arrow: 200, mobile: true })
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const reading = () => setHidden(true)
    window.addEventListener('exploration:reading-open', reading)
    return () => window.removeEventListener('exploration:reading-open', reading)
  }, [])
  useLayoutEffect(() => {
    if (hidden) return
    function place() {
      const target = Array.from(document.querySelectorAll<HTMLElement>('[data-trajectory-link]')).find((element) => element.getBoundingClientRect().width > 0)
      if (!target) { setHidden(true); return }
      const rect = target.getBoundingClientRect()
      const width = Math.min(300, innerWidth - 32)
      const height = box.current?.offsetHeight ?? 170
      const mobile = innerWidth < 1024
      const left = mobile ? Math.max(16, Math.min(innerWidth - width - 16, rect.x + rect.width / 2 - width / 2)) : rect.right + 14
      const top = mobile ? Math.max(16, rect.top - height - 14) : Math.max(16, rect.y + rect.height / 2 - height / 2)
      setPosition({ top, left, width, mobile, arrow: mobile ? rect.x + rect.width / 2 - left : rect.y + rect.height / 2 - top })
    }
    place(); window.addEventListener('resize', place)
    return () => window.removeEventListener('resize', place)
  }, [hidden, t])
  function dismiss() {
    if (skip) { try { localStorage.setItem(TRAIL_HINT_KEY, '1') } catch { /* 当前会话仍会关闭提示。 */ } }
    setHidden(true)
  }
  if (hidden) return null
  return createPortal(<div ref={box} role="dialog" aria-label={t('轨迹提示')} className="trajectory-hint" data-placement={position.mobile ? 'above' : 'right'} style={{ top: position.top, left: position.left, width: position.width, '--hint-arrow': `${position.arrow}px` } as CSSProperties}>
    <p>{t('翻过、阅览或收藏的卡片都会放在这里哦！')}</p>
    <label><input type="checkbox" checked={skip} onChange={(event) => setSkip(event.target.checked)} />{t('下次不再出现')}</label>
    <button type="button" onClick={dismiss}>{t('我知道了')}</button>
  </div>, document.body)
}
