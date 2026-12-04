import { useCallback, useEffect, useState } from 'react'
import { Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { api } from './api/client'
import { ReadingPage } from './pages/ReadingPage'
import { TodayPage } from './pages/TodayPage'
import { LibraryPage, MePage, TrajectoryPage } from './pages/OtherPages'
import { ZhihuProfilePage } from './pages/ZhihuProfilePage'
import { Welcome } from './Welcome'
import { AppShell } from './components/AppShell'

/**
 * 路由（技术方案 2.1）。
 * 关键点：阅读页卡号在路径上；/today/reading 无卡号时退回今日页。
 * 会话守卫不缓存「已登录」事实：每次启动都问一次 /me，避免刷新后状态错乱（8.1-④）。
 */

type AuthState = 'checking' | 'authed' | 'anon'

/** 路由守卫 + 是否套用四 tab 外壳 */
function guard(auth: AuthState, el: JSX.Element, withShell = true) {
  if (auth !== 'authed') return <Navigate to="/welcome" replace />
  return withShell ? <AppShell>{el}</AppShell> : el
}

export function App() {
  const [auth, setAuth] = useState<AuthState>('checking')
  const location = useLocation()

  const recheck = useCallback(() => {
    setAuth('checking')
    // 用 sessionProbe 而非 /me：未登录是正常初始态，不该产生 401 控制台噪声
    api.session()
      .then((s) => setAuth(s.authed ? 'authed' : 'anon'))
      .catch(() => setAuth('anon'))
  }, [])

  useEffect(() => { recheck() }, [recheck, location.pathname === '/welcome'])

  if (auth === 'checking') {
    return (
      <main className="flex min-h-screen items-center justify-center bg-surface">
        <p className="font-body text-body-sm text-on-surface-variant">加载中…</p>
      </main>
    )
  }

  return (
    <main className="min-h-screen bg-surface text-on-surface">
      <Routes>
        <Route path="/welcome" element={<Welcome onAuthed={recheck} />} />
        <Route path="/" element={<Navigate to={auth === 'authed' ? '/today' : '/welcome'} replace />} />
        <Route path="/today" element={guard(auth, <TodayPage />)} />
        {/* 阅读页是全屏沉浸态，不套外壳（交互稿 overlay 语义） */}
        <Route path="/today/reading/:cardNo" element={guard(auth, <ReadingPage />, false)} />
        <Route path="/cards/:cardNo" element={guard(auth, <ReadingPage />, false)} />
        <Route path="/library" element={guard(auth, <LibraryPage />)} />
        <Route path="/trajectory" element={guard(auth, <TrajectoryPage />)} />
        <Route path="/me" element={guard(auth, <MePage />)} />
        {/* 右上角头像落地页：知乎资料 + 关注 + 创作 */}
        <Route path="/me/profile" element={guard(auth, <ZhihuProfilePage />)} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </main>
  )
}
