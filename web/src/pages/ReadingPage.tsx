import { useEffect, useState } from 'react'
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom'
import { motion } from 'motion/react'
import { api, ApiError } from '../api/client'
import type { Block, CardDetail } from '../api/types'
import { GradeBadge } from '../components/GradeBadge'

/**
 * 阅读页（技术方案 2.2 / 2.6.2 / 2.6.4）。
 * 卡号在路由上（/today/reading/:cardNo）：当日可能已抽多张，无卡号无法确定读哪张。
 * 越权（40302）时不白屏，引导回今日页或卡片库。
 *
 * 页面本身由 App 渲染成全屏 Overlay；这里只负责内容与关闭入口，
 * 关闭时若存在 background 就后退（保留今日页状态），深链进入则回今日页。
 */

export function ReadingPage() {
  const { cardNo } = useParams<{ cardNo: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const [card, setCard] = useState<CardDetail | null>(null)
  const [error, setError] = useState<{ code?: number; message: string } | null>(null)
  const [loading, setLoading] = useState(true)
  const no = Number(cardNo)
  const hasBackground = Boolean((location.state as { background?: unknown } | null)?.background)
  const close = () => {
    if (hasBackground) navigate(-1)
    else navigate('/today')
  }

  useEffect(() => {
    let alive = true
    setLoading(true)
    api.card(no)
      .then((c) => { if (alive) { setCard(c); setError(null) } })
      .catch((e) => {
        if (!alive) return
        if (e instanceof ApiError) setError({ code: e.code, message: e.message })
        else setError({ message: '正文暂时取不到' })
      })
      .finally(() => { if (alive) setLoading(false) })
    return () => { alive = false }
  }, [no])

  if (loading) {
    return (
      <div className="mx-auto w-full max-w-[375px] px-4 py-6">
        <div className="h-6 w-32 animate-pulse rounded bg-outline" />
        <div className="mt-6 h-8 w-full animate-pulse rounded bg-outline" />
        <div className="mt-3 h-4 w-3/4 animate-pulse rounded bg-outline" />
        <div className="mt-8 space-y-2">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="h-4 w-full animate-pulse rounded bg-outline" />
          ))}
        </div>
      </div>
    )
  }

  if (error || !card) {
    const locked = error?.code === 40302
    return (
      <div className="mx-auto flex min-h-[812px] w-full max-w-[375px] flex-col items-center justify-center gap-4 px-6 text-center">
        <p className="font-headline text-title-sm text-on-surface">
          {locked ? '这张卡还没抽到' : (error?.message ?? '正文暂时取不到')}
        </p>
        <p className="font-body text-body-sm leading-5 text-on-surface-variant">
          {locked ? '先回今日页抽取，或到卡片库浏览已发布的历史卡。' : '请检查网络后重试。'}
        </p>
        <div className="flex gap-3">
          <button type="button" onClick={close}
            className="min-h-[44px] rounded-md bg-zhihu-blue px-5 font-label text-label-md text-white">
            回今日页
          </button>
          <Link to="/library"
            className="min-h-[44px] rounded-md border border-outline px-5 font-body text-body-sm leading-[44px] text-primary-text">
            卡片库
          </Link>
        </div>
      </div>
    )
  }

  return (
    <div className="mx-auto w-full max-w-[760px] px-4 pb-16">
      <header className="sticky top-0 z-10 -mx-4 flex items-center justify-between border-b border-outline bg-white/95 px-4 py-2 backdrop-blur-0">
        <button type="button" onClick={close}
          className="inline-flex min-h-[44px] items-center gap-1 font-body text-body-sm text-primary-text"
          aria-label="收起返回今日探索卡">
          ← 收起
        </button>
        <span className="font-caption text-caption text-on-surface-variant">
          来自今日探索卡 · {card.cardNoLabel}
        </span>
      </header>

      <motion.article
        className="pt-6"
        initial={{ opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.32, delay: 0.06, ease: [0.22, 1, 0.36, 1] }}
      >
        <h1 className="font-headline text-headline-md text-on-surface md:text-[24px] md:leading-8">
          {card.title}
        </h1>
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <GradeBadge grade={card.grade} />
          <span className="font-caption text-caption text-on-surface-variant">
            {card.verifier} · {card.discipline}
          </span>
          <span className="font-caption text-caption tabular-nums text-on-surface-variant">
            约 {card.readingMinutes} 分钟
          </span>
        </div>

        <div className="mt-6 space-y-5">
          {card.blocks.map((b) => (
            <BlockView key={b.id} block={b} cardNo={card.cardNo} />
          ))}
        </div>

        <motion.section
          className="mt-8 rounded-xl border border-outline bg-surface p-4"
          initial={{ opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.3, delay: 0.12, ease: [0.22, 1, 0.36, 1] }}
        >
          <h2 className="font-body text-body-sm font-semibold leading-5 text-on-surface">查看溯源 / View sources</h2>
          <p className="mt-1 font-caption text-caption text-on-surface-variant">{card.sources.summary}</p>
          <ul className="mt-3 space-y-2">
            {card.sources.items.map((s) => (
              <li key={s.seq} className="font-caption text-caption text-on-surface-variant">
                <span className="mr-1 tabular-nums">[{s.seq}]</span>
                {s.citation}
                {s.peerReviewed && <span className="ml-1 text-grade-verified">· 同行评审</span>}
              </li>
            ))}
          </ul>
        </motion.section>

        {card.isWithdrawn && (
          <p className="mt-4 rounded-md bg-zhihu-blue-tint px-3 py-2 font-caption text-caption text-grade-contested">
            这张卡已被下架，内容仅作存档阅读。
          </p>
        )}

        <p className="mt-6 font-caption text-caption text-grade-legend">{card.readingBoundary}</p>
      </motion.article>
    </div>
  )
}

function BlockView({ block, cardNo }: { block: Block; cardNo: number }) {
  const payload = block.payload as Record<string, unknown>
  switch (block.type) {
    case 'lead':
      return (
        <p className="font-body text-body-md text-on-surface">
          {String(payload.text ?? '')}
        </p>
      )
    case 'paragraph':
      return (
        <p className="font-body text-body-md text-on-surface">
          {String(payload.text ?? '')}
        </p>
      )
    case 'mechanism_card':
      return (
        <div className="rounded-xl border border-outline bg-white p-4">
          <h3 className="font-body text-body-sm font-semibold leading-5 text-on-surface">
            {String(payload.title ?? '')}
          </h3>
          <p className="mt-2 font-body text-body-sm text-on-surface-variant">
            {String(payload.body ?? '')}
          </p>
        </div>
      )
    case 'conclusion':
      return (
        <div className="flex gap-3">
          <GradeBadge grade={(block.grade ?? 'consensus')} />
          <p className="flex-1 font-body text-body-md text-on-surface">
            {String(payload.text ?? '')}
          </p>
        </div>
      )
    case 'inline_poll':
      return <InlinePoll block={block} cardNo={cardNo} />
    default:
      // 前向兼容：未知 block 类型静默跳过（技术方案 4.3）
      return null
  }
}

type OptionKey = 'low' | 'optimal' | 'high'

function InlinePoll({ block, cardNo }: { block: Block; cardNo: number }) {
  const payload = block.payload as {
    eyebrow?: string
    question?: string
    options?: { key: OptionKey; label: string }[]
    resultTitle?: string
    resultBody?: string
  }
  // 交互稿里 B 选项默认选中会污染分布，这里刻意无默认选择（8.1-③）
  const [voted, setVoted] = useState<OptionKey | null>(block.userVote ?? null)
  const [dist, setDist] = useState(block.distribution ?? null)
  const [pending, setPending] = useState<OptionKey | null>(null)
  const [err, setErr] = useState<string | null>(null)

  async function choose(key: OptionKey) {
    if (voted || pending) return
    setPending(key)
    setErr(null)
    try {
      const res = await api.vote(cardNo, block.id, key)
      setVoted(res.userVote)
      setDist(res.distribution)
    } catch (e) {
      setErr(e instanceof ApiError ? e.message : '提交失败，请重试')
    } finally {
      setPending(null)
    }
  }

  return (
    <section className="rounded-xl border border-outline bg-zhihu-blue-tint p-4">
      <p className="font-caption text-caption text-primary-text">{payload.eyebrow ?? '卡片内嵌思考'}</p>
      <p className="mt-1 font-body text-body-md font-medium text-on-surface">{payload.question}</p>

      <ul className="mt-3 space-y-2">
        {(payload.options ?? []).map((o) => {
          const isPicked = voted === o.key
          const pct = dist ? (dist as Record<string, number>)[o.key] : undefined
          return (
            <li key={o.key}>
              <button
                type="button"
                onClick={() => void choose(o.key)}
                disabled={Boolean(voted) || Boolean(pending)}
                aria-pressed={isPicked}
                aria-busy={pending === o.key}
                className={[
                  'flex min-h-[44px] w-full items-center justify-between rounded-md border px-3 py-2 text-left font-body text-body-sm transition-colors duration-150',
                  isPicked ? 'border-zhihu-blue bg-white' : 'border-outline bg-white',
                  voted ? 'cursor-default' : 'hover:border-zhihu-blue',
                ].join(' ')}
              >
                <span className="text-on-surface">{o.label}</span>
                {pct !== undefined && (
                  <span className="ml-2 shrink-0 tabular-nums font-caption text-caption text-on-surface-variant">
                    {Math.round(pct * 100)}%
                  </span>
                )}
              </button>
            </li>
          )
        })}
      </ul>

      {err && (
        <p role="alert" className="mt-2 font-caption text-caption text-grade-contested">{err}</p>
      )}

      {voted && (
        <div className="mt-3 border-t border-outline-strong pt-3">
          <p className="font-body text-body-sm font-semibold leading-5 text-on-surface">{payload.resultTitle}</p>
          <p className="mt-1 font-body text-body-sm text-on-surface-variant">{payload.resultBody}</p>
          {!dist && (
            <p className="mt-2 font-caption text-caption text-grade-legend">样本不足，暂不展示占比</p>
          )}
        </div>
      )}
    </section>
  )
}
