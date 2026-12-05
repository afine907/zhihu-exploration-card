import { useI18n } from '../lib/i18n'
import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, ApiError } from '../api/client'
import type { ZhihuContent, ZhihuFollowee, ZhihuPaging, ZhihuProfileView } from '../api/types'

/**
 * 我的知乎（右上角头像落地页）。
 *
 * 结构：资料卡 → 关注的人 → 创作。两个列表都用上游的 offset/NextOffset 分页，
 * 点「加载更多」按 NextOffset 原样请求，不自己算偏移（上游的分页语义以它为准）。
 */

const PAGE_SIZE = 20

function formatCount(n: number): string {
  if (n >= 100_000_000) return `${(n / 100_000_000).toFixed(1)} 亿`
  if (n >= 10_000) return `${(n / 10_000).toFixed(1)} 万`
  return String(n)
}

function formatDate(ts: number): string {
  if (!ts) return ''
  const d = new Date(ts * 1000)
  return `${d.getFullYear()}.${String(d.getMonth() + 1).padStart(2, '0')}.${String(d.getDate()).padStart(2, '0')}`
}

const CONTENT_LABEL: Record<string, string> = {
  answer: '回答', article: '文章', zvideo: '视频', pin: '想法', question: '问题',
}

/** 列表分页状态：items + paging + 加载中/错误，供两个列表复用。 */
function usePagedList<T>(load: (offset: number) => Promise<{ items: T[]; paging: ZhihuPaging }>, enabled: boolean) {
  const [items, setItems] = useState<T[]>([])
  const [paging, setPaging] = useState<ZhihuPaging | null>(null)
  const [offset, setOffset] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const loadMore = useCallback(async (next: number) => {
    setBusy(true)
    setError(null)
    try {
      const res = await load(next)
      setItems((prev) => (next === 0 ? res.items : [...prev, ...res.items]))
      setPaging(res.paging)
      setOffset(Number(res.paging?.nextOffset ?? next + PAGE_SIZE))
    } catch (e) {
      setError(e instanceof ApiError ? e.message : '加载失败，请重试')
    } finally {
      setBusy(false)
    }
  }, [load])

  useEffect(() => {
    if (!enabled) return
    setItems([])
    setPaging(null)
    setOffset(0)
    void loadMore(0)
  }, [enabled, loadMore])

  return { items, paging, offset, busy, error, loadMore }
}

export function ZhihuProfilePage() {
  const { t } = useI18n()
  const [view, setView] = useState<ZhihuProfileView | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    api.meProfile()
      .then(setView)
      .catch((e) => setError(e instanceof ApiError ? e.message : '资料加载失败'))
  }, [])

  const linked = view?.linked === true
  const ready = view?.userDataReady === true

  const loadFollowees = useCallback(
    (offset: number) => api.zhihuFollowees(offset, PAGE_SIZE),
    [],
  )
  const loadContents = useCallback(
    (offset: number) => api.zhihuContents(offset, PAGE_SIZE),
    [],
  )
  const followees = usePagedList<ZhihuFollowee>(loadFollowees, linked && ready)
  const contents = usePagedList<ZhihuContent>(loadContents, linked && ready)

  if (error) {
    return <p className="py-10 text-center font-body text-body-sm text-grade-contested">{t(error)}</p>
  }
  if (!view) {
    return <p className="py-10 text-center font-body text-body-sm text-on-surface-variant">{t('加载中…')}</p>
  }

  if (!view.linked) {
    return (
      <div className="mx-auto w-full max-w-[760px] px-space-16 py-space-24">
        <h1 className="font-headline text-headline-md text-on-surface">{t('我的知乎')}</h1>
        <div className="mt-space-16 rounded-lg border border-outline bg-surface-card p-space-24 text-center">
          <p className="font-body text-body-md text-on-surface">{t('还没有绑定知乎账号')}</p>
          <p className="mt-space-8 font-caption text-caption text-on-surface-variant">
            {t('绑定后可在这里看到你的知乎资料、关注的人与创作内容；游客期间抽到的卡片会保留并合并。')}
          </p>
          <a
            href="/api/v1/auth/zhihu/authorize"
            className="mt-space-16 inline-flex h-11 items-center justify-center rounded-md bg-zhihu-blue px-space-24 font-label text-label-md text-on-primary"
          >
            {t('使用知乎账号登录')}
          </a>
        </div>
      </div>
    )
  }

  const profile = view.profile!

  return (
    <div className="mx-auto w-full max-w-[760px] px-space-16 py-space-24">
      <h1 className="font-headline text-headline-md text-on-surface">{t('我的知乎')}</h1>

      {/* 资料卡 */}
      <section aria-label={t('知乎资料')} className="mt-space-16 rounded-lg border border-outline bg-surface-card p-space-24">
        <div className="flex items-start gap-space-16">
          <img
            src={profile.avatarUrl}
            alt=""
            className="h-16 w-16 flex-none rounded-full object-cover"
            loading="lazy"
          />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-baseline gap-space-8">
              <h2 className="font-headline text-title-sm text-on-surface">{profile.fullname}</h2>
              <span className="font-mono font-caption text-caption text-on-surface-variant">UID {profile.uid}</span>
            </div>
            {profile.headline && (
              <p className="mt-space-4 font-body text-body-sm text-on-surface">{profile.headline}</p>
            )}
            {profile.description && (
              <p className="mt-space-4 line-clamp-3 font-body text-body-sm text-on-surface-variant">{profile.description}</p>
            )}
          </div>
        </div>
      </section>

      {!ready && (
        <p className="mt-space-16 rounded-md border border-outline bg-zhihu-blue-tint px-space-16 py-space-12 font-caption text-caption text-primary-text">
          {t('关注与创作内容暂时无法加载，请稍后再试。')}
        </p>
      )}

      {/* 关注的人 */}
      <section aria-label={t('关注的人')} className="mt-space-24">
        <header className="flex items-baseline justify-between">
          <h2 className="font-headline text-title-sm text-on-surface">{t('关注的人')}</h2>
          {followees.paging && (
            <span className="font-caption text-caption text-on-surface-variant">{t('共 {count} 人', { count: formatCount(followees.paging.totals) })}</span>
          )}
        </header>

        {followees.error && <p className="mt-space-8 font-caption text-caption text-grade-contested">{t(followees.error)}</p>}
        <ul className="mt-space-12 divide-y divide-outline rounded-lg border border-outline bg-surface-card">
          {followees.items.map((f) => (
            <li key={f.urlToken || f.url} className="flex items-center gap-space-12 p-space-16">
              <img src={f.avatarUrl} alt="" className="h-10 w-10 flex-none rounded-full object-cover" loading="lazy" />
              <div className="min-w-0 flex-1">
                <a href={f.url} target="_blank" rel="noreferrer" className="truncate font-label text-label-md text-on-surface hover:text-primary-text">
                  {f.fullname}
                </a>
                <p className="truncate font-caption text-caption text-on-surface-variant">{f.headline || '—'}</p>
              </div>
              <span className="flex-none font-caption text-caption text-on-surface-variant">
                {t('{count} 粉丝', { count: formatCount(f.followerCount) })}
              </span>
            </li>
          ))}
          {!followees.busy && followees.items.length === 0 && (
            <li className="p-space-16 text-center font-body text-body-sm text-on-surface-variant">
              {t(ready ? '还没有公开关注' : '等待配置后加载')}
            </li>
          )}
        </ul>
        {followees.paging && !followees.paging.isEnd && (
          <button
            type="button"
            onClick={() => void followees.loadMore(followees.offset)}
            disabled={followees.busy}
            className="mt-space-12 flex h-11 w-full items-center justify-center rounded-md border border-outline-strong font-label text-label-md text-on-surface disabled:opacity-60"
          >
            {t(followees.busy ? '加载中…' : '加载更多关注')}
          </button>
        )}
      </section>

      {/* 创作 */}
      <section aria-label={t('创作')} className="mt-space-24">
        <header className="flex items-baseline justify-between">
          <h2 className="font-headline text-title-sm text-on-surface">{t('创作')}</h2>
          {contents.paging && (
            <span className="font-caption text-caption text-on-surface-variant">{t('共 {count} 篇', { count: formatCount(contents.paging.totals) })}</span>
          )}
        </header>

        {contents.error && <p className="mt-space-8 font-caption text-caption text-grade-contested">{t(contents.error)}</p>}
        <ul className="mt-space-12 space-y-space-12">
          {contents.items.map((it) => (
            <li key={it.url} className="rounded-lg border border-outline bg-surface-card p-space-16">
              <a href={it.url} target="_blank" rel="noreferrer" className="font-label text-label-md text-on-surface hover:text-primary-text">
                {it.title || t('（无标题）')}
              </a>
              <p className="mt-space-4 line-clamp-2 font-body text-body-sm text-on-surface-variant">{it.summary}</p>
              <div className="mt-space-8 flex flex-wrap gap-space-12 font-caption text-caption text-on-surface-variant">
                <span>{t(CONTENT_LABEL[it.contentType] ?? it.contentType)}</span>
                <span>{formatDate(it.createdAt)}</span>
                <span>{t('赞 {count}', {count: formatCount(it.likeCount)})}</span>
                <span>{t('评论 {count}', {count: formatCount(it.commentCount)})}</span>
              </div>
            </li>
          ))}
          {!contents.busy && contents.items.length === 0 && (
            <li className="rounded-lg border border-dashed border-outline p-space-16 text-center font-body text-body-sm text-on-surface-variant">
              {t(ready ? '还没有公开创作' : '等待配置后加载')}
            </li>
          )}
        </ul>
        {contents.paging && !contents.paging.isEnd && (
          <button
            type="button"
            onClick={() => void contents.loadMore(contents.offset)}
            disabled={contents.busy}
            className="mt-space-12 flex h-11 w-full items-center justify-center rounded-md border border-outline-strong font-label text-label-md text-on-surface disabled:opacity-60"
          >
            {t(contents.busy ? '加载中…' : '加载更多创作')}
          </button>
        )}
      </section>

      <p className="mt-space-24 font-caption text-caption text-on-surface-variant">
        {t('数据来自知乎开放平台，仅展示你授权范围内的公开内容')} ·{' '}
        <Link to="/me" className="text-primary-text underline-offset-2 hover:underline">
          {t('返回账号设置')}
        </Link>
      </p>
    </div>
  )
}
