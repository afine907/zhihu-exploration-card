import { useI18n } from './lib/i18n'
import { useCallback, useEffect, useRef, useState } from 'react'
import { matchPath, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { AnimatePresence } from 'motion/react'
import { api } from './api/client'
import { ReadingOverlay } from './components/ReadingOverlay'
import { TodayPage } from './pages/TodayPage'
import { LibraryPage, MePage, TrajectoryPage } from './pages/OtherPages'
import { ZhihuProfilePage } from './pages/ZhihuProfilePage'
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
 */

type AuthState = 'checking' | 'authed' | 'anon'

const READING_PATHS = ['/today/reading/:cardNo', '/cards/:cardNo']

function isReadingPath(pathname: string): boolean {
  return READING_PATHS.some((p) => matchPath(p, pathname) !== null)
}

/** 壳布局：四 tab 外壳 + 内容区过渡；未登录重定向到 /welcome。 */
function AuthedShell({ auth }: { auth: AuthState }) {
  if (auth !== 'authed') return <Navigate to="/welcome" replace />
  return (
    <AppShell>
      <AnimatedOutlet />
    </AppShell>
  )
}

export function App() {
  const { t } = useI18n()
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

  if (auth === 'checking') {
    return (
      <main className="flex min-h-screen-dvh items-center justify-center bg-surface">
        <p className="font-body text-body-sm text-on-surface-variant">{t('加载中…')}</p>
      </main>
    )
  }

  const readingState = location.state as { background?: typeof location; origin?: unknown } | null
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
            <Route path="/library" element={<LibraryPage />} />
            <Route path="/trajectory" element={<TrajectoryPage />} />
            <Route path="/me" element={<MePage />} />
            <Route path="/me/profile" element={<ZhihuProfilePage />} />
          </Route>
          <Route path="/" element={<Navigate to={auth === 'authed' ? '/today' : '/welcome'} replace />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </div>

      <AnimatePresence>
        {auth === 'authed' && reading && (
          <ReadingOverlay key={location.pathname} location={location} />
        )}
      </AnimatePresence>
    </main>
  )
}
