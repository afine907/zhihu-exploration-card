import { Component, lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react'
import { loadReadingPage, type ReadingNavigation } from './lib/readingPreparation'
import { ReadingCoverPreview } from './components/ReadingCoverPreview'
import type { ComponentType, ReactNode } from 'react'
import { matchPath, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { AnimatePresence } from 'motion/react'
import { api } from './api/client'
import { useI18n } from './lib/i18n'
import { ReadingOverlay } from './components/ReadingOverlay'
import { Skeleton } from './components/Skeleton'
import { TodayPage } from './pages/TodayPage'
import { Welcome } from './Welcome'
import { AppShell } from './components/AppShell'
import { AnimatedOutlet } from './components/AnimatedOutlet'

/**
 * 路由（技术方案 2.1）。
 *
 * 阅读页不再是「整页替换」：它作为全屏 Overlay 叠在壳布局之上，
 * 底下页面保持挂载（抽卡状态、滚动位置都不丢）。这是本轮富交互改造的核心。
 *
 * 读卡有两种入口：今日卡（/today/reading/:cardNo）与卡片库历史卡（/cards/:cardNo）。
 * Overlay 打开时真实 URL 是阅读路径，但 <Routes> 用 location.state.background 渲染底图；
 * 深链进入时没有 background，则把 /today 作为底图。
 *
 * 今日页之外的路由全部懒加载：首包只含壳 + 今日页，阅读/海报/评论与
 * 卡片库/轨迹/知乎主页各自成 chunk。
 */

type AuthState = 'checking' | 'authed' | 'anon'

const READING_PATHS = ['/today/reading/:cardNo', '/cards/:cardNo']

/** chunk 加载失败时的整页刷新标记；刷新一次后只提示不再自动刷新，防止循环。 */
const CHUNK_RELOAD_KEY = 'exploration.chunk-reload'
const chunkReloadedBefore = (() => {
  try {
    return sessionStorage.getItem(CHUNK_RELOAD_KEY) !== null
  } catch {
    return true
  }
})()

function markChunkReload() {
  try {
    sessionStorage.setItem(CHUNK_RELOAD_KEY, '1')
  } catch {
    /* 隐私模式禁用 sessionStorage：此时只提示，不自动刷新 */
  }
}

function lazyPage(loader: () => Promise<{ default: ComponentType }>) {
  return lazy(() =>
    loader().catch((error: unknown) => {
      // 新版本发布后旧 chunk 会被清理，或网络抖动：记录标记并交给 ErrorBoundary 提示 + 刷新一次
      markChunkReload()
      throw error
    }),
  )
}

const LibraryPage = lazyPage(() =>
  import('./pages/OtherPages').then((m) => ({ default: m.LibraryPage })),
)
const TrajectoryPage = lazyPage(() =>
  import('./pages/OtherPages').then((m) => ({ default: m.TrajectoryPage })),
)
const MePage = lazyPage(() =>
  import('./pages/OtherPages').then((m) => ({ default: m.MePage })),
)
const ZhihuProfilePage = lazyPage(() =>
  import('./pages/ZhihuProfilePage').then((m) => ({ default: m.ZhihuProfilePage })),
)
const ReadingPage = lazyPage(loadReadingPage)

interface ChunkBoundaryState {
  failed: boolean
}

/** 懒加载 chunk 失败兜底：首次自动整页刷新一次，之后只给手动重试。 */
class ChunkErrorBoundary extends Component<{ children: ReactNode; t: (key: string) => string }, ChunkBoundaryState> {
  state: ChunkBoundaryState = { failed: false }
  private timer: ReturnType<typeof setTimeout> | undefined

  static getDerivedStateFromError(): ChunkBoundaryState {
    return { failed: true }
  }

  componentDidCatch() {
    if (!chunkReloadedBefore) {
      this.timer = setTimeout(() => window.location.reload(), 1200)
    }
  }

  componentWillUnmount() {
    if (this.timer) clearTimeout(this.timer)
  }

  render() {
    if (!this.state.failed) return this.props.children
    const { t } = this.props
    return (
      <main className="flex min-h-screen-dvh flex-col items-center justify-center gap-space-16 bg-surface px-space-24 text-center">
        <p role="alert" className="font-body text-body-md text-on-surface">
          {chunkReloadedBefore ? t('页面资源加载失败，请重新加载。') : t('页面资源加载失败，正在刷新…')}
        </p>
        <button
          type="button"
          onClick={() => window.location.reload()}
          className="min-h-[44px] rounded-md bg-zhihu-blue px-space-24 font-label text-label-md text-on-primary"
        >
          {t('重新加载')}
        </button>
      </main>
    )
  }
}

/** 懒加载路由的 Suspense + 错误边界；fallback 复用今日页骨架，尺寸一致。 */
function LazyRoute({ children, fallback = <Skeleton /> }: { children: ReactNode; fallback?: ReactNode }) {
  const { t } = useI18n()
  return (
    <ChunkErrorBoundary t={t}>
      <Suspense fallback={fallback}>{children}</Suspense>
    </ChunkErrorBoundary>
  )
}

function isReadingPath(pathname: string): boolean {
  return READING_PATHS.some((p) => matchPath(p, pathname) !== null)
}

/**
 * 壳布局：四 tab 外壳 + 内容区过渡。
 *
 * auth 仍是 'checking' 时也要渲染内容：会话探测与今日页数据并行发起，
 * 不用全屏 loading 把数据请求阻塞在会话之后。只有确认未登录才重定向。
 */
function AuthedShell({ auth }: { auth: AuthState }) {
  if (auth === 'anon') return <Navigate to="/welcome" replace />
  return (
    <AppShell>
      <AnimatedOutlet />
    </AppShell>
  )
}

/** 根路径要等会话探测结果才能决定落地页；此时展示骨架而不是转圈阻塞。 */
function RootRedirect({ auth }: { auth: AuthState }) {
  if (auth === 'checking') return <Skeleton />
  return <Navigate to={auth === 'authed' ? '/today' : '/welcome'} replace />
}

export function App() {
  const [auth, setAuth] = useState<AuthState>('checking')
  const location = useLocation()
  const shellRef = useRef<HTMLDivElement>(null)

  const recheck = useCallback(() => {
    setAuth('checking')
    // 用 sessionProbe 而非 /me：未登录是正常初始态，不该产生 401 控制台噪声
    api.session()
      .then((s) => setAuth(s.authed ? 'authed' : 'anon'))
      .catch(() => setAuth('anon'))
  }, [])

  useEffect(() => { recheck() }, [recheck, location.pathname === '/welcome'])

  const reading = isReadingPath(location.pathname)

  // 阅读 Overlay 打开时把底图从可交互/可读树中摘掉，避免键盘 Tab 与读屏进入背后页面。
  // 必须放在任何 early return 之前，保证 Hook 调用顺序稳定。
  useEffect(() => {
    const el = shellRef.current
    if (!el) return
    if (reading) el.setAttribute('inert', '')
    else el.removeAttribute('inert')
  }, [reading])

  const readingState = location.state as (ReadingNavigation & { background?: typeof location }) | null
  const background = reading
    ? (readingState?.background ?? { ...location, pathname: '/today', search: '', hash: '' })
    : location

  return (
    <main className="min-h-screen-dvh bg-surface text-on-surface">
      <div ref={shellRef} aria-hidden={reading || undefined}>
        <Routes location={background}>
          <Route path="/welcome" element={<Welcome onAuthed={recheck} />} />
          <Route element={<AuthedShell auth={auth} />}>
            <Route path="/today" element={<TodayPage />} />
            <Route path="/library" element={<LazyRoute><LibraryPage /></LazyRoute>} />
            <Route path="/trajectory" element={<LazyRoute><TrajectoryPage /></LazyRoute>} />
            <Route path="/me" element={<LazyRoute><MePage /></LazyRoute>} />
            <Route path="/me/profile" element={<LazyRoute><ZhihuProfilePage /></LazyRoute>} />
          </Route>
          <Route path="/" element={<RootRedirect auth={auth} />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </div>

      <AnimatePresence>
        {auth === 'authed' && reading && (
          <ReadingOverlay
            key={location.pathname}
            location={location}
            page={<LazyRoute fallback={readingState?.card ? <ReadingCoverPreview card={readingState.card} /> : <Skeleton withCardArt />}><ReadingPage /></LazyRoute>}
          />
        )}
      </AnimatePresence>
    </main>
  )
}
