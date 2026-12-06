import { useI18n } from '../lib/i18n'
import { useEffect, useState } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { motion } from 'motion/react'
import { api, ApiError } from '../api/client'
import type { Grade, LibraryItem, LibraryResult, Me, TrajectoryResult } from '../api/types'
import { GRADE_META } from '../api/types'
import { GradeBadge } from '../components/GradeBadge'
import { illustrationPath } from '../lib/editorial'
import { StarIcon } from '../components/ReadingIcons'

/* ---------------- 卡片库 ---------------- */

const ALL_GRADES: Grade[] = ['verified', 'consensus', 'contested', 'speculative', 'legend', 'fiction']

export function LibraryPage() {
  const [grades, setGrades] = useState<Grade[]>([])
  const [data, setData] = useState<LibraryResult | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const location = useLocation()

  useEffect(() => {
    let alive = true
    setLoading(true)
    api.library({ grades, limit: 30 })
      .then((r) => { if (alive) { setData(r); setError(null) } })
      .catch((e) => { if (alive) setError(e instanceof ApiError ? e.message : '卡片库取不到') })
      .finally(() => { if (alive) setLoading(false) })
    return () => { alive = false }
  }, [grades])

  function toggleGrade(g: Grade) {
    setGrades((prev) => (prev.includes(g) ? prev.filter((x) => x !== g) : [...prev, g]))
  }

  return (
    <div className="mx-auto w-full max-w-[760px] px-4 py-6">
      <header className="mb-4">
        <h1 className="font-headline text-headline-md text-on-surface">卡片库</h1>
        <p className="mt-1 font-caption text-caption text-on-surface-variant">
          按实证、共识、争议、推测、传说与虚构六级可信度归档
        </p>
      </header>

      <div className="mb-4 flex flex-wrap gap-2">
        {ALL_GRADES.map((g) => {
          const on = grades.includes(g)
          return (
            <button key={g} type="button" onClick={() => toggleGrade(g)}
              aria-pressed={on}
              className={[
                'inline-flex min-h-[44px] items-center gap-1 rounded-md border px-3 font-body text-body-sm transition-colors duration-150',
                on ? 'border-zhihu-blue bg-zhihu-blue-tint text-primary-text' : 'border-outline bg-white text-on-surface-variant',
              ].join(' ')}>
              <span className="inline-block h-2 w-2 rounded-sm" style={{ background: GRADE_META[g].color }} />
              {GRADE_META[g].label}
              {data?.gradeFacets[g] !== undefined && (
                <span className="tabular-nums text-[11px] opacity-70">{data.gradeFacets[g]}</span>
              )}
            </button>
          )
        })}
        {grades.length > 0 && (
          <button type="button" onClick={() => setGrades([])}
            className="min-h-[44px] rounded-md px-3 font-body text-body-sm text-on-surface-variant underline underline-offset-2">
            清除筛选
          </button>
        )}
      </div>

      {loading && <p className="py-8 text-center font-body text-body-sm text-on-surface-variant">加载中…</p>}
      {error && <p className="py-8 text-center font-body text-body-sm text-grade-contested">{error}</p>}

      {!loading && !error && data && data.items.length === 0 && (
        <p className="py-8 text-center font-body text-body-sm text-on-surface-variant">这个分级下还没有卡片</p>
      )}

      <ul className="space-y-3">
        {data?.items.map((item) => <LibraryRow key={item.cardNo} item={item} background={location} />)}
      </ul>

      {data?.hasMore && (
        <p className="mt-4 text-center font-caption text-caption text-grade-legend">
          还有更多 · 继续翻页请使用游标 {data.nextCursor}
        </p>
      )}
    </div>
  )
}

function LibraryRow({ item, background }: { item: LibraryItem; background: ReturnType<typeof useLocation> }) {
  return (
    <motion.li
      initial={{ opacity: 0, y: 10 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.26, ease: [0.22, 1, 0.36, 1] }}
    >
      <Link to={`/cards/${item.cardNo}`} state={{ background }}
        className="block rounded-xl border border-outline bg-white p-4 transition-colors duration-150 hover:border-outline-strong">
        <div className="flex items-center justify-between">
          <span className="font-mono font-caption text-caption tabular-nums text-on-surface-variant">
            {item.cardNoLabel} · {item.bizDate}
          </span>
          <GradeBadge grade={item.grade} />
        </div>
        <h2 className="mt-2 line-clamp-2 text-[15px] font-semibold leading-[22px] text-on-surface">
          {item.title}
        </h2>
        <p className="mt-1 line-clamp-2 font-body text-body-sm text-on-surface-variant">{item.summary}</p>
        <div className="mt-2 flex items-center gap-3 font-caption text-caption text-grade-legend">
          <span>{item.discipline}</span>
          <span className="tabular-nums">{item.readingMinutes} 分钟</span>
          {item.isDrawn && <span className="text-grade-verified">已抽到</span>}
          {item.isCollected && <span className="text-primary-text">已收藏</span>}
        </div>
      </Link>
    </motion.li>
  )
}

/* ---------------- 历史卡阅读（复用同一阅读页语义，入口不同） ---------------- */

/* ---------------- 我的轨迹 ---------------- */

export function TrajectoryPage() {
  const { t: tr } = useI18n()
  const [data, setData] = useState<TrajectoryResult | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [onlyCollected, setOnlyCollected] = useState(false)
  const location = useLocation()

  useEffect(() => {
    let alive = true
    const load = () => api.trajectory()
      .then((result) => { if (alive) { setData(result); setError(null) } })
      .catch((e) => { if (alive) setError(e instanceof ApiError ? e.message : '轨迹取不到') })
    void load()
    window.addEventListener('exploration:collection-change', load)
    window.addEventListener('exploration:read-saved', load)
    return () => { alive = false; window.removeEventListener('exploration:collection-change', load); window.removeEventListener('exploration:read-saved', load) }
  }, [])

  if (error) return <p className="py-8 text-center font-body text-body-sm text-grade-contested">{error}</p>
  if (!data) return <p className="py-8 text-center font-body text-body-sm text-on-surface-variant">{tr('加载中…')}</p>

  return (
    <div className="mx-auto w-full max-w-[760px] px-4 py-6">
      <h1 className="font-headline text-headline-md text-on-surface">{tr('我的轨迹')}</h1>

      {data.guestNotice && (
        <p className="mt-3 rounded-md bg-zhihu-blue-tint px-3 py-2 font-caption text-caption text-primary-text">
          {tr('绑定知乎账号后可长期同步阅读轨迹')}
        </p>
      )}

      <div className="mt-4 grid grid-cols-3 gap-3">
        <Stat label={tr('已阅读卡片')} value={data.stats.cardsRead} />
        <Stat label={tr('涉及领域')} value={data.stats.disciplines} />
        <Stat label={tr('连续天数')} value={data.stats.streakDays} />
      </div>

      {data.stats.preferredGrades.length > 0 && (
        <section className="mt-4 rounded-xl border border-outline p-4">
          <h2 className="font-body text-body-sm font-semibold leading-5 text-on-surface">{tr('偏好可信度')}</h2>
          <ul className="mt-2 space-y-1">
            {data.stats.preferredGrades.map((g) => (
              <li key={g.grade} className="flex items-center justify-between font-body text-body-sm text-on-surface-variant">
                <span>{tr(g.gradeLabel)}</span>
                <span className="tabular-nums">{Math.round(g.ratio * 100)}%</span>
              </li>
            ))}
          </ul>
        </section>
      )}

      <div className="trajectory-filter"><h2>{tr('阅读历史')} <small>{tr('{count} 张', { count: (onlyCollected ? data.timeline.filter((t) => t.isCollected) : data.timeline).length })}</small></h2>
        <button type="button" aria-pressed={onlyCollected} onClick={() => setOnlyCollected((on) => !on)} className="editorial-button trajectory-collection-filter"><StarIcon filled={onlyCollected} />{tr('只看收藏')}</button></div>
      {(onlyCollected ? data.timeline.filter((t) => t.isCollected) : data.timeline).length === 0 ? (
        <p className="mt-3 font-body text-body-sm text-on-surface-variant">{tr(onlyCollected ? '还没有收藏。在卡片详情中点亮星号，就会出现在这里。' : '还没有阅读记录，打开卡片详情就会保存在这里。')}</p>
      ) : (
        <ul className="trajectory-cards">
          {(onlyCollected ? data.timeline.filter((t) => t.isCollected) : data.timeline).map((t) => (
            <li key={t.cardNo} className="trajectory-card">
              <Link to={`/cards/${t.cardNo}`} state={{ background: location }}>
                {illustrationPath(t.cover) && <img src={t.cover} alt="" loading="lazy" />}
                <div><span className="editorial-small">{t.cardNoLabel} · {t.bizDate}</span><h3>{t.title}</h3>
                  <span className="editorial-small">{tr('阅读进度 {progress}%', { progress: t.maxPct })}</span></div>
                {t.isCollected && <span className="trajectory-star" aria-label="已收藏"><StarIcon filled /></span>}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function Stat({ label, value }: { label: string; value: number }) {
  return (
    <div className="rounded-xl border border-outline p-3 text-center">
      <p className="font-headline text-headline-md tabular-nums text-on-surface">{value}</p>
      <p className="mt-1 font-caption text-caption text-on-surface-variant">{label}</p>
    </div>
  )
}

/* ---------------- 我的 ---------------- */

export function MePage() {
  const { t } = useI18n()
  const [me, setMe] = useState<Me | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    api.me().then(setMe).catch((e) => setError(e instanceof ApiError ? e.message : '账号信息取不到'))
  }, [])

  if (error) return <p className="py-8 text-center font-body text-body-sm text-grade-contested">{error}</p>
  if (!me) return <p className="py-8 text-center font-body text-body-sm text-on-surface-variant">{t('加载中…')}</p>

  return (
    <div className="mx-auto w-full max-w-[760px] px-4 py-6">
      <h1 className="font-headline text-headline-md text-on-surface">{t('我的')}</h1>

      <div className="mt-4 rounded-xl border border-outline p-4">
        <p className="text-[15px] font-semibold leading-[22px] text-on-surface">{me.nickname}</p>
        <p className="mt-1 font-caption text-caption text-on-surface-variant">{me.subtitle}</p>
        <ul className="mt-3 space-y-1 font-caption text-caption text-on-surface-variant">
          <li>{t('可抽卡')}：{t(me.capabilities.canDraw ? '是' : '否')}</li>
          <li>{t('可收藏')}：{t(me.capabilities.canCollect ? '是' : '需绑定知乎账号')}</li>
          <li>{t('轨迹同步')}：{t(me.capabilities.canSyncTrajectory ? '已开启' : '需绑定知乎账号')}</li>
        </ul>
      </div>
    </div>
  )
}
