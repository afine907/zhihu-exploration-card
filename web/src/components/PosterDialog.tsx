import { useI18n } from '../lib/i18n'
import { useEffect, useRef, useState } from 'react'
import type { CardDetail } from '../api/types'
import { createPoster } from '../lib/poster'

export function PosterDialog({ card, onClose }: { card: CardDetail; onClose: () => void }) {
  const { t } = useI18n()
  const [poster, setPoster] = useState<{ blob: Blob; url: string } | null>(null)
  const [error, setError] = useState('')
  const [attempt, setAttempt] = useState(0)
  const closeRef = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null
    closeRef.current?.focus()
    return () => previous?.focus()
  }, [])
  useEffect(() => {
    let alive = true, objectUrl: string | undefined
    setError(''); setPoster(null)
    createPoster(card).then((blob) => {
      if (!alive) return
      objectUrl = URL.createObjectURL(blob)
      setPoster({ blob, url: objectUrl })
    }).catch((e: Error) => { if (alive) setError(e.message) })
    return () => { alive = false; if (objectUrl) URL.revokeObjectURL(objectUrl) }
  }, [card, attempt])

  async function share() {
    if (!poster) return
    const file = new File([poster.blob], `看山-${card.cardNo}.png`, { type: 'image/png' })
    try {
      if (navigator.canShare?.({ files: [file] }) && navigator.share) {
        await navigator.share({ files: [file], title: card.title })
      } else {
        setError('此浏览器不支持直接分享图片，请先保存海报，再发送给朋友。')
      }
    } catch (e) {
      if (!(e instanceof DOMException && e.name === 'AbortError')) setError('分享未完成，可以先保存海报。')
    }
  }

  return <div className="poster-backdrop" onKeyDown={(event) => {
    if (event.key === 'Escape') { event.stopPropagation(); onClose() }
    if (event.key === 'Tab') {
      const buttons = Array.from(event.currentTarget.querySelectorAll<HTMLElement>('button:not(:disabled), a[href]'))
      const first = buttons[0], last = buttons[buttons.length - 1]
      if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus() }
      else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus() }
      event.stopPropagation()
    }
  }}>
    <section role="dialog" aria-modal="true" aria-labelledby="poster-title" className="poster-dialog">
      <header><h2 id="poster-title">{t('把发现带走')}</h2><button ref={closeRef} type="button" onClick={onClose} aria-label={t('关闭海报')}>×</button></header>
      {poster ? <img className="poster-preview" src={poster.url} alt={`${card.title} · ${t('分享海报预览')}`} /> : <p role="status">{t(error || '正在排版海报…')}</p>}
      {error && <p role="status" className="editorial-notice">{t(error)}</p>}
      {poster && <div className="poster-buttons">
        <a href={poster.url} download={`看山-${card.cardNo}.png`} className="editorial-button editorial-button-primary">{t('保存图片')}</a>
        <button type="button" className="editorial-button" onClick={() => void share()}>{t('分享海报')}</button>
      </div>}
      {!poster && error && <button type="button" className="editorial-button" onClick={() => setAttempt((n) => n + 1)}>{t('重新生成')}</button>}
      <p className="editorial-small">{t('海报含知识摘要与署名来源。保存和分享不会改变收藏状态。')}</p>
    </section>
  </div>
}
