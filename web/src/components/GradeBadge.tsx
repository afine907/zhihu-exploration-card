import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import type { Grade } from '../api/types'
import { GRADE_META } from '../api/types'
import { useI18n } from '../lib/i18n'

const DETAILS: Record<Grade, string> = {
  verified: '有可复查的观测或实验支撑', consensus: '多项来源基本一致的主流解释',
  contested: '不同来源或研究之间仍有分歧', speculative: '有推理基础，但尚缺充分验证',
  legend: '流传的故事，证据仍需核对', fiction: '创作与想象中的设定',
}

/** 卡面只呈现小色块；名称、含义和当前分级在点开的说明窗中展示。 */
export function GradeBadge({ grade, size = 'sm' }: { grade: Grade; size?: 'sm' | 'md' }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const [position, setPosition] = useState({ top: 80, left: 16, width: 320 })
  const trigger = useRef<HTMLButtonElement>(null)
  const panel = useRef<HTMLDivElement>(null)
  const closeButton = useRef<HTMLButtonElement>(null)
  function close() { setOpen(false); trigger.current?.focus() }
  useEffect(() => {
    if (!open) return
    const box = trigger.current!.getBoundingClientRect()
    const width = Math.min(330, window.innerWidth - 32)
    setPosition({ width, left: Math.max(16, Math.min(window.innerWidth - width - 16, box.right - width)), top: Math.min(box.bottom + 10, Math.max(16, window.innerHeight - 460)) })
    closeButton.current?.focus()
    const outside = (event: PointerEvent) => { if (!panel.current?.contains(event.target as Node) && !trigger.current?.contains(event.target as Node)) setOpen(false) }
    const resize = () => setOpen(false)
    document.addEventListener('pointerdown', outside)
    window.addEventListener('resize', resize)
    return () => { document.removeEventListener('pointerdown', outside); window.removeEventListener('resize', resize) }
  }, [open])
  return <span className="grade-dot-wrap" onClick={(event) => event.stopPropagation()} onKeyDown={(event) => { if (open || event.key === 'Enter' || event.key === ' ') event.stopPropagation() }}>
    <button ref={trigger} type="button" className={`grade-dot grade-dot-${size}`} data-grade={grade} aria-expanded={open} aria-label={t('查看认知色块说明')} title={t('查看认知色块说明')} onClick={(event) => { event.preventDefault(); event.stopPropagation(); setOpen((value) => !value) }}>
      <svg width="10" height="10" viewBox="0 0 12 12" aria-hidden="true">
        <rect x="1" y="1" width="10" height="10" rx="1.5"
          fill={grade === 'fiction' ? 'none' : GRADE_META[grade].color}
          stroke={grade === 'fiction' ? GRADE_META.fiction.color : undefined}
          strokeWidth={grade === 'fiction' ? 1.6 : undefined} />
      </svg>
    </button>
    {open && createPortal(<div ref={panel} role="dialog" aria-label={t('认知色块说明')} className="grade-popover" style={position} onClick={(event) => { event.preventDefault(); event.stopPropagation() }} onKeyDown={(event) => {
      event.stopPropagation()
      if (event.key === 'Escape') close()
      if (event.key === 'Tab') { event.preventDefault(); closeButton.current?.focus() }
    }}>
      <header><h2>{t('色块说明')}</h2><button ref={closeButton} type="button" onClick={close} aria-label={t('关闭色块说明')}><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" aria-hidden="true"><path d="m6 6 12 12M6 18 18 6" /></svg></button></header>
      <ul>{(Object.keys(DETAILS) as Grade[]).map((key) => <li key={key} className={key === grade ? 'is-current' : ''}><span className="grade-legend-square" data-grade={key} style={key === 'fiction' ? { borderColor: GRADE_META[key].color } : { backgroundColor: GRADE_META[key].color }} /><div><strong>{t(GRADE_META[key].label)}</strong>{key === grade && <small>{t('当前')}</small>}<p>{t(DETAILS[key])}</p></div></li>)}</ul>
      <p className="grade-popover-note">{t('色块标识证据性质，也请留意正文的适用边界。')}</p>
    </div>, document.body)}
  </span>
}
