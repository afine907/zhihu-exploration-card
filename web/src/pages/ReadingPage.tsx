import { TrajectoryHint } from '../components/TrajectoryHint'
import { LanguageSwitch } from '../components/LanguageSwitch'
import { useI18n } from '../lib/i18n'
import { lazy, memo, Suspense, useCallback, useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import { api, ApiError } from '../api/client'
import { GRADE_META, type Block, type CardDetail, type Grade, type TranslatedStage } from '../api/types'
import { GradeBadge } from '../components/GradeBadge'
import { StarIcon, ShareIcon, GlassArrowIcon } from '../components/ReadingIcons'
import { CommentsSection } from '../components/CommentsSection'
import { coverSizes, coverSrcSet } from '../lib/cover'
import { illustrationPath, sourceUrl } from '../lib/editorial'
import { getEditorialCoverGrade, getEditorialEvidenceNote, type EditorialEvidenceNote } from '../lib/editorialEvidence'
import { startedReading, type ReadingNavigation } from '../lib/readingPreparation'
import { ReadingCoverPreview } from '../components/ReadingCoverPreview'
import { zhihuLogin } from '../lib/auth'

/** 海报生成依赖 canvas 排版，只在用户点「分享或保存」时才需要。 */
const PosterDialog = lazy(() =>
  import('../components/PosterDialog').then((m) => ({ default: m.PosterDialog })),
)

/**
 * 阅读页。
 *
 * 滚动性能：进度条是独立小组件，只做 transform: scaleX 的合成层动画；
 * 滚动回调经 requestAnimationFrame 合并，正文组件 memo 化后滚动期间不重渲染。
 */
export function ReadingPage() {
  const { t } = useI18n()
  const { cardNo } = useParams<{ cardNo: string }>()
  const location = useLocation()
  const navigate = useNavigate()
  const no = Number(cardNo)
  const navigation = location.state as (ReadingNavigation & { background?: unknown }) | null
  const summaryCard = navigation?.card?.cardNo === no ? navigation.card : undefined
  const [card, setCard] = useState<CardDetail | null>(() => startedReading(navigation?.readKey, no)?.preview ?? null)
  const [error, setError] = useState<{ code?: number; message: string } | null>(null)
  const [loading, setLoading] = useState(true)
  const [reload, setReload] = useState(0)
  const hasBackground = Boolean(navigation?.background)
  const readKey = navigation?.readKey
  const close = useCallback(() => {
    if (hasBackground) navigate(-1)
    else navigate('/today')
  }, [hasBackground, navigate])

  useEffect(() => {
    const controller = new AbortController()
    const opening = reload === 0 ? startedReading(readKey, no) : undefined
    setLoading(true); setError(null); setCard(opening?.preview ?? null)
    const request = opening?.request ?? api.openReading(no, controller.signal)
    request.then((data) => { if (!controller.signal.aborted) { setCard(data); window.dispatchEvent(new Event('exploration:read-saved')) } })
      .catch((e) => { if (!controller.signal.aborted) setError({ code: e instanceof ApiError ? e.code : undefined, message: e instanceof ApiError ? e.message : '正文暂时取不到' }) })
      .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [no, readKey, reload])
  return <div className="editorial-reader">
    {loading && !card && summaryCard && !error ? <>
      <button type="button" data-reading-close className="editorial-button" onClick={close}>{t('← 收起')}</button>
      <ReadingCoverPreview card={summaryCard} />
    </> : error || !card ? <div className="editorial-state">
      <p role={error ? 'alert' : 'status'}>{t(loading ? '正在展开这一页…' : error?.code === 40302 ? '这张卡还没抽到，先回今日页探索吧。' : error?.message ?? '正文暂时取不到')}</p>
      <div className="editorial-actions"><button type="button" data-reading-close className="editorial-button" onClick={close}>{t('返回今日')}</button>
        {error && error.code !== 40302 && <button type="button" className="editorial-button" onClick={() => setReload((n) => n + 1)}>{t('重新加载')}</button>}</div>
    </div> : <><EditorialArticle key={card.cardNo} card={card} close={close} readSaved={!loading} />
      {!loading && <TrajectoryHint />}</>}
    {!error && Number.isInteger(no) && no > 0 && <div className="editorial-article">
      <CommentsSection key={no} cardNo={no} withdrawn={Boolean(card?.isWithdrawn)} />
    </div>}
  </div>
}

/**
 * 阅读进度条：独立小组件。
 * 用 transform: scaleX 触发合成层动画（不再改 width 触发整条工具栏/正文布局），
 * scroll 事件用 rAF 合并，且不经过 React state —— 滚动时不引发任何 reconcile。
 */
const ReadingProgress = memo(function ReadingProgress({ initial, cardNo }: { initial: number; cardNo: number }) {
  const bar = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const element = bar.current
    const scroller = element?.closest<HTMLElement>('[data-reading-scroll]')
    if (!element || !scroller) return
    let raf = 0
    // 与阅读进度上报一致：只前进不后退，恢复阅读时保留历史最大进度
    let maxPct = Math.max(0, Math.min(100, initial))
    let sent = maxPct
    let timer: ReturnType<typeof setTimeout> | undefined
    const started = Date.now()
    const flush = () => {
      if (maxPct <= sent) return
      const pct = maxPct
      void api.progress(cardNo, pct, Date.now() - started).then(() => { sent = Math.max(sent, pct) }).catch(() => {})
    }
    const update = () => {
      raf = 0
      const available = scroller.scrollHeight - scroller.clientHeight
      const pct = available > 0 ? Math.min(100, Math.round(scroller.scrollTop / available * 100)) : 0
      if (pct > maxPct) {
        maxPct = pct
        clearTimeout(timer)
        timer = setTimeout(flush, 800)
      }
      element.style.transform = `scaleX(${maxPct / 100})`
    }
    const onScroll = () => {
      if (raf) return
      raf = requestAnimationFrame(update)
    }
    update()
    scroller.addEventListener('scroll', onScroll, { passive: true })
    return () => {
      if (raf) cancelAnimationFrame(raf)
      clearTimeout(timer)
      scroller.removeEventListener('scroll', onScroll)
      flush()
    }
  }, [cardNo, initial])
  const ratio = Math.max(0, Math.min(100, initial)) / 100
  return (
    <div
      className="editorial-progress"
      ref={bar}
      style={{ width: '100%', transform: `scaleX(${ratio})`, transformOrigin: 'left' }}
      aria-hidden="true"
    />
  )
})

/** 正文不随滚动进度更新。 */
const EditorialArticle = memo(function EditorialArticle({ card, close, readSaved }: { card: CardDetail; close: () => void; readSaved: boolean }) {
  const { t, locale } = useI18n()
  const [collected, setCollected] = useState(card.isCollected)
  const [pending, setPending] = useState(false)
  const [notice, setNotice] = useState('')
  /** 收藏被 403 拦下：不是失败提示，而是「绑一下账号就能收藏」的入口。 */
  const [needLogin, setNeedLogin] = useState(false)
  const [poster, setPoster] = useState(false)
  const editorial = card.editorial
  const english = locale === 'en' ? editorial?.english : undefined
  const articleTitle = english?.title ?? card.title
  const cover = illustrationPath(editorial?.cover)
  const evidenceIssue = cover ? editorial?.issue : undefined
  const evidenceNote = getEditorialEvidenceNote(evidenceIssue)
  const polls = card.blocks.filter((b) => b.type === 'inline_poll')
  const body = card.blocks.filter((b) => b.type !== 'editorial' && b.type !== 'inline_poll')
  const comics = body.filter((b) => b.type === 'illustration')
  async function collect() {
    if (pending) return
    setPending(true); setNotice(''); setNeedLogin(false)
    try {
      const result = await api.collect(card.cardNo)
      setCollected(result.isCollected)
      setNotice(result.isCollected ? '已收藏，在「我的轨迹」中可以只看收藏。' : '已取消收藏，阅读记录仍保留。')
      window.dispatchEvent(new Event('exploration:collection-change'))
    } catch (e) {
      if (e instanceof ApiError && e.status === 403) {
        setNeedLogin(true)
        setNotice('收藏需要先绑定知乎账号；你仍然可以阅读和保存海报。')
      } else {
        setNotice('收藏暂未成功，请重试。')
      }
    } finally { setPending(false) }
  }
  return <>
    <header className="editorial-toolbar">
      <button type="button" data-reading-close onClick={close} aria-label={t('收起返回今日探索卡')}>{t('← 收起')}</button><span className="editorial-brand"><b>知乎</b><i />{t('探索卡')}</span>
      <div className="editorial-top-actions"><LanguageSwitch />
        <button type="button" className={collected ? 'is-collected' : ''} disabled={pending} aria-pressed={collected} onClick={() => void collect()} aria-label={t(collected ? '取消收藏' : '收藏')} title={t(collected ? '取消收藏' : '收藏')}><StarIcon filled={collected} /></button>
        <button type="button" onClick={() => setPoster(true)} aria-label={t('分享或保存')} title={t('分享或保存')}><ShareIcon /></button>
      </div>
      <ReadingProgress initial={card.readingProgress.maxPct} cardNo={card.cardNo} />
    </header>
    {notice && (
      <div role="status" className="editorial-top-notice">
        <span>{t(notice)}</span>
        {needLogin && (
          <button type="button" className="editorial-top-login" onClick={() => zhihuLogin()}>
            {t('用知乎登录，收藏这张卡')}
          </button>
        )}
      </div>
    )}
    <article className="editorial-article">
      <div className="editorial-masthead"><span>{t('看山的知识手记')}</span><div className="editorial-masthead-meta"><span>{card.discipline} · {t('约 {minutes} 分钟', { minutes: card.readingMinutes })}</span><GradeBadge grade={getEditorialCoverGrade(evidenceIssue, card.grade)} /></div></div>
      <section className={`editorial-hero ${cover ? '' : 'editorial-hero-text'}`} aria-labelledby="story-title">
        <div className="editorial-heading"><p className="editorial-kicker">{english ? `Kanshan's Field Notes · ${editorial?.issue}` : editorial?.eyebrow ?? card.cardNoLabel}</p><h1 id="story-title">{english?.shortTitle ?? editorial?.shortTitle ?? card.title}</h1>
          <p className="editorial-deck">{english?.hook ?? editorial?.hook ?? (editorial ? card.title : card.summary)}</p>
        </div>
        {cover && <figure className="editorial-cover"><img src={cover} srcSet={coverSrcSet(cover)} sizes={coverSizes()} width="941" height="1672" alt={english?.title ?? editorial?.coverAlt ?? card.title} loading="eager" decoding="async" /><figcaption>FIG. {editorial?.issue} / {articleTitle}</figcaption></figure>}
      </section>
      {polls[0] && <InlinePoll key={polls[0].id} block={polls[0]} cardNo={card.cardNo} />}
      <div id="story-start" className="editorial-story" tabIndex={-1}>
        {comics.length > 0 && <ComicSequence blocks={comics} evidenceNote={evidenceNote} translation={english?.stages} />}
        {body.filter((b) => b.type !== 'illustration').map((block) => <BlockView key={block.id} block={block} conclusion={english?.summary} />)}
      </div>
      {polls.slice(1).map((poll) => <InlinePoll key={poll.id} block={poll} cardNo={card.cardNo} />)}
      {cover && editorial?.imageNote && <p className="editorial-image-note"><SourceEvidenceTag kind="fiction" /> {editorial.imageNote}</p>}
      <section className="editorial-sources" aria-labelledby="source-heading">
        <div><p className="editorial-kicker">{t('继续追问')}</p><h2 id="source-heading">{t('每个发现，都有来处。')}</h2><p>{card.sources.summary}</p></div>
        <ol>{card.sources.items.map((s) => <li key={s.seq}><span className="editorial-source-index">{String(s.seq).padStart(2, '0')}</span><div>
          {sourceUrl(s.url) ? <a href={sourceUrl(s.url)} target="_blank" rel="noopener noreferrer">{s.citation}<span aria-hidden="true"> ↗</span><span className="sr-only">{t('（在新标签页打开）')}</span></a> : <span>{s.citation}</span>}
          {s.peerReviewed && <small>{t('同行评审文献')}</small>}</div></li>)}</ol>
      </section>
      {card.gradeRationale && <p className="editorial-small">{t('证据说明 / ')}{card.gradeRationale}</p>}
      {card.isWithdrawn && <p role="status" className="editorial-notice">{t('这张卡已下架，当前为存档阅读。')}</p>}
      <footer className="editorial-end"><span>{t('这一页的发现，到这里。')}</span>{readSaved && <p>{t('已自动保存到我的轨迹，随时回来继续阅读。')}</p>}<button type="button" className="editorial-button" onClick={close}>{t('返回今日，继续探索')}</button></footer>
    </article>
    {poster && <Suspense fallback={null}><PosterDialog card={card} onClose={() => setPoster(false)} /></Suspense>}
  </>
})

function SourceEvidenceTag({ kind }: { kind: Grade }) {
  const { t } = useI18n()
  const entry = GRADE_META[kind]
  return <span className="editorial-source-label" data-grade={kind} style={{ borderColor: entry.color }}>{t(entry.label)}</span>
}

function ComicSequence({ blocks, evidenceNote, translation }: { blocks: Block[]; evidenceNote?: EditorialEvidenceNote; translation?: TranslatedStage[] }) {
  const { t } = useI18n()
  const track = useRef<HTMLDivElement>(null)
  const [active, setActive] = useState(0)
  const [sliding, setSliding] = useState(false)
  const idleTimer = useRef<ReturnType<typeof setTimeout>>()
  useEffect(() => () => clearTimeout(idleTimer.current), [])
  function go(index: number) {
    const element = track.current?.children[index] as HTMLElement | undefined
    if (element && track.current) {
      track.current.scrollTo({ left: element.offsetLeft - track.current.offsetLeft, behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' })
    }
  }
  return <section className="editorial-comics" aria-label={t('看山的三步故事')}>
    <div className="editorial-comic-header"><h2>{t('跟着看山，发现答案。')}</h2><span>{t('三个画面，一个新视角')}</span></div>
    <div className="editorial-comic-viewport">
    <div className="editorial-comic-track" ref={track} tabIndex={0} aria-label={t('故事插图，可左右滑动')} onScroll={() => {
      if (!track.current) return
      const first = track.current.firstElementChild as HTMLElement | null
      if (first) setActive(Math.max(0, Math.min(blocks.length - 1, Math.round(track.current.scrollLeft / (first.offsetWidth + 20)))))
      setSliding(true)
      clearTimeout(idleTimer.current)
      idleTimer.current = setTimeout(() => setSliding(false), 300)
    }} onKeyDown={(event) => {
      if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
        event.preventDefault()
        go(active + (event.key === 'ArrowRight' ? 1 : -1))
      }
    }}>
      {blocks.map((block, i) => <BlockView key={block.id} block={block} chapter={i + 1}
        evidenceNote={evidenceNote?.chapter === i + 1 ? evidenceNote : undefined} translation={translation?.[i]} />)}
    </div>
    <div className={`editorial-comic-arrows ${sliding ? 'is-sliding' : ''}`} aria-hidden={!sliding}>
      <button type="button" tabIndex={sliding ? 0 : -1} onClick={() => go(active - 1)} disabled={active === 0} aria-label={t('上一张漫画')}><GlassArrowIcon left /></button>
      <button type="button" tabIndex={sliding ? 0 : -1} onClick={() => go(active + 1)} disabled={active === blocks.length - 1} aria-label={t('下一张漫画')}><GlassArrowIcon /></button>
    </div>
    <div className="editorial-comic-progress" aria-live="polite">{t('{current} / {total} · 滑动看小漫画', {current: active + 1, total: blocks.length})}</div>
    </div>
  </section>
}

function BlockView({ block, chapter, evidenceNote, translation, conclusion }: {
  block: Block; chapter?: number; evidenceNote?: EditorialEvidenceNote;
  translation?: TranslatedStage; conclusion?: string
}) {
  const { t } = useI18n()
  const p = block.payload
  if (block.type === 'illustration') {
    const src = illustrationPath(p.src)
    return <section className={`editorial-chapter ${(chapter ?? 1) % 2 === 0 ? 'editorial-chapter-reverse' : ''}`}>
      <figure>{src && <img src={src} width="1000" height="1000" loading="lazy" alt={translation?.title ?? String(p.alt ?? p.title ?? '看山故事插图')} />}</figure>
      <div className="editorial-chapter-text">
        <span className="editorial-chapter-no">{String(chapter).padStart(2, '0')}</span>
        <h2>{translation?.title ?? String(p.title ?? '')}</h2><p>{translation?.text ?? String(p.text ?? '')}</p>
        {evidenceNote && <aside className="editorial-chapter-evidence"><SourceEvidenceTag kind={evidenceNote.kind} /> {evidenceNote.detail}</aside>}
      </div>
    </section>
  }
  if (block.type === 'story_stage') {
    const index = Math.max(1, block.seq - 2)
    return <section className="editorial-stage">
      <span className="editorial-stage-index">{String(index).padStart(2, '0')}</span>
      <div><h3>{String(p.title ?? '')}</h3><p>{String(p.text ?? '')}</p></div>
    </section>
  }
  if (block.type === 'conclusion') return <aside className="editorial-takeaway"><p className="editorial-kicker">{t('带走一个新发现')}</p><p>{conclusion ?? String(p.text ?? '')}</p></aside>
  if (block.type === 'lead' || block.type === 'paragraph') return <p className="editorial-paragraph">{String(p.text ?? '')}</p>
  if (block.type === 'mechanism_card') return <section className="editorial-mechanism"><h2>{String(p.title ?? '')}</h2><p>{String(p.body ?? '')}</p></section>
  if (block.type === 'quote') return <blockquote className="editorial-paragraph">{String(p.text ?? '')}</blockquote>
  return null
}

type OptionKey = 'low' | 'optimal' | 'high'
function InlinePoll({ block, cardNo }: { block: Block; cardNo: number }) {
  const { t } = useI18n()
  const p = block.payload as { position?: string; eyebrow?: string; question?: string; options?: { key: OptionKey; label: string }[]; resultTitle?: string; resultBody?: string; correctKey?: string }
  const [vote, setVote] = useState<OptionKey | null>(block.userVote ?? null)
  const [dist, setDist] = useState(block.distribution ?? null)
  const [pending, setPending] = useState(false)
  const [correct, setCorrect] = useState<boolean | null>(block.userVote && p.correctKey ? block.userVote === p.correctKey : null)
  const [error, setError] = useState('')
  async function choose(key: OptionKey) {
    if (vote || pending) return
    setPending(true); setError('')
    try {
      const result = await api.vote(cardNo, block.id, key)
      setVote(result.userVote); setDist(result.distribution); setCorrect(result.isCorrect)
    } catch (e) { setError(e instanceof ApiError ? e.message : '提交失败，请重试') }
    finally { setPending(false) }
  }
  return <section className="editorial-poll" aria-labelledby={`poll-${block.id}`}>
    <div className="editorial-poll-heading"><p className="editorial-kicker">{t(p.eyebrow ?? '读之前，先猜一次')}</p><a href={p.position === 'end' ? '#comments' : '#story-start'} onClick={(event) => {
      event.preventDefault()
      const target = document.getElementById(p.position === 'end' ? 'comments' : 'story-start')
      target?.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth', block: 'start' })
      target?.focus({ preventScroll: true })
    }}>{t(p.position === 'end' ? '去评论区聊聊 ↓' : '跳过，直接阅读 ↓')}</a></div>
    <h2 id={`poll-${block.id}`}>{p.question}</h2>
    <div className="editorial-options">{(p.options ?? []).map((option, i) => <button type="button" key={option.key} disabled={pending || Boolean(vote)} aria-pressed={vote === option.key} onClick={() => void choose(option.key)}><span className="editorial-option-letter">{String.fromCharCode(65 + i)}</span><span>{option.label}</span>{dist && vote && <small>{Math.round((dist[option.key] ?? 0) * 100)}%</small>}</button>)}</div>
    {pending && <p role="status" className="editorial-small">{t('正在提交你的选择…')}</p>}{error && <p role="alert" className="editorial-notice">{t(error)}</p>}
    {vote && <div className="editorial-poll-result" role="status"><strong>{t(correct === true ? '猜中了。' : correct === false ? '答案可能有点意外。' : '你的选择已记录。')}</strong> {p.resultBody ?? p.resultTitle}{!dist && <small>{t('样本不足，暂不展示占比')}</small>}</div>}
  </section>
}
