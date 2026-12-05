import { useI18n } from '../lib/i18n'
import { useEffect, useRef, useState } from 'react'
import { api, ApiError, newIdempotencyKey } from '../api/client'
import type { CommentsView } from '../api/types'
import { sourceUrl } from '../lib/editorial'

export function CommentsSection({ cardNo, withdrawn = false }: { cardNo: number; withdrawn?: boolean }) {
  const { t } = useI18n()
  const [data, setData] = useState<CommentsView | null>(null)
  const [body, setBody] = useState('')
  const [error, setError] = useState('')
  const [pending, setPending] = useState(false)
  const [morePending, setMorePending] = useState(false)
  const [reload, setReload] = useState(0)
  const [status, setStatus] = useState('')
  const draftKey = useRef<string | null>(null)
  useEffect(() => {
    let alive = true
    api.comments(cardNo).then((view) => { if (alive) { setData(view); setError('') } })
      .catch(() => { if (alive) setError('评论暂时加载失败，请重试。') })
    return () => { alive = false }
  }, [cardNo, reload])

  async function submit() {
    const text = body.trim()
    if (!text || pending || withdrawn) return
    const key = draftKey.current ?? newIdempotencyKey()
    draftKey.current = key
    setPending(true); setError(''); setStatus('')
    try {
      const item = await api.postComment(cardNo, text, key)
      setData((previous) => {
        const view = previous ?? { items: [], total: 0, nextCursor: null }
        return view.items.some((comment) => comment.id === item.id) ? view : { ...view, total: view.total + 1, items: [item, ...view.items] }
      })
      setBody(''); draftKey.current = null; setStatus('评论已发布')
    } catch (e) {
      setError(e instanceof ApiError && e.status === 429 ? '说得有点快，稍等一会儿再发布吧。' : '评论未能确认发布，请重试；原文字已保留。')
    } finally { setPending(false) }
  }
  async function more() {
    if (!data?.nextCursor || morePending) return
    setMorePending(true); setError('')
    try {
      const view = await api.comments(cardNo, data.nextCursor)
      setData((previous) => previous ? { ...view, items: [...previous.items, ...view.items.filter((item) => !previous.items.some((old) => old.id === item.id))] } : view)
    } catch { setError('更多评论暂时加载失败，可以重试。') }
    finally { setMorePending(false) }
  }
  return <section id="comments" className="editorial-comments" aria-labelledby="comments-title" tabIndex={-1}>
    <header><h2 id="comments-title">{t('评论')} <span>{data?.total ?? 0}</span></h2><p>{t('把你的发现，也留在这一页。')}</p></header>
    <form onSubmit={(event) => { event.preventDefault(); void submit() }}>
      <label className="sr-only" htmlFor={`comment-${cardNo}`}>{t('写下你的评论')}</label>
      <textarea id={`comment-${cardNo}`} value={body} maxLength={500} rows={3} disabled={pending || withdrawn} placeholder={t(withdrawn ? '此卡片已存档，暂不开放新评论' : '你猜对了吗？还有什么想追问的？')} onChange={(event) => { setBody(event.target.value); draftKey.current = null; setStatus('') }} />
      <div className="editorial-comment-compose-footer"><span>{body.length} / 500</span><button type="submit" disabled={!body.trim() || pending || withdrawn} className="editorial-button editorial-button-primary">{t(pending ? '发布中…' : '发布评论')}</button></div>
    </form>
    {status && <p role="status" className="editorial-comment-status">{t(status)}</p>}
    {error && <p role="alert" className="editorial-comment-status">{t(error)} {!data && <button type="button" onClick={() => setReload((n) => n + 1)}>{t('重新加载')}</button>}</p>}
    {!data && !error && <p role="status" className="editorial-small">{t('正在加载评论…')}</p>}
    {data?.items.length === 0 && <p className="editorial-comment-empty">{t('还没有评论。第一个新问题，可能就从你开始。')}</p>}
    <ol className="editorial-comment-list">{data?.items.map((comment) => <li key={comment.id}>
      <div className="editorial-comment-avatar">{sourceUrl(comment.avatarUrl) ? <img src={comment.avatarUrl} alt="" loading="lazy" /> : <span>{comment.author.charAt(0)}</span>}</div>
      <div className="editorial-comment-content"><div className="editorial-comment-author"><strong>{comment.author}</strong>{comment.isMine && <small>{t('我')}</small>}<time dateTime={comment.createdAt}>{new Date(comment.createdAt).toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</time></div><p>{comment.body}</p></div>
    </li>)}</ol>
    {data?.nextCursor && <button type="button" className="editorial-comment-more" disabled={morePending} onClick={() => void more()}>{t(morePending ? '加载中…' : '查看更多评论')}</button>}
  </section>
}
