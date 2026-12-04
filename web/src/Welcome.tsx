import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { motion } from 'motion/react'
import { api, ApiError, uuid } from './api/client'

/**
 * 登录/游客入口（交互稿 zhihu_oauth_entry_*）。
 * 交互稿明确「不强制登录，访客模式即可完整体验」，因此游客入口与登录按钮同等显著。
 */
export function Welcome({ onAuthed }: { onAuthed: () => void }) {
  const navigate = useNavigate()
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)

  async function enterAsGuest() {
    setBusy(true)
    setErr(null)
    try {
      // deviceId 持久化，使同一设备重复进入复用同一游客账号（服务端 device_id 唯一）
      let dev = localStorage.getItem('ec.deviceId')
      if (!dev) {
        dev = uuid()
        localStorage.setItem('ec.deviceId', dev)
      }
      await api.guestLogin(dev)
      onAuthed()
      navigate('/today', { replace: true })
    } catch (e) {
      setErr(e instanceof ApiError ? e.message : '进入失败，请重试')
    } finally {
      setBusy(false)
    }
  }

  function loginZhihu() {
    setBusy(true)
    setErr(null)
    // 整页跳转：后端 302 到知乎授权页，授权后回调换 token、建会话，
    // 再 302 落地到用户主页。OAuth 令牌全程只在服务端。
    window.location.assign('/api/v1/auth/zhihu/authorize')
  }

  return (
    <div className="mx-auto flex min-h-screen w-full max-w-[375px] flex-col justify-between border-x border-outline bg-surface px-space-24 py-space-32">
      <motion.header
        className="flex flex-col items-center gap-3 pt-3 text-center"
        initial={{ opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.35, ease: [0.22, 1, 0.36, 1] }}
      >
        <div className="flex h-11 w-11 items-center justify-center rounded-md bg-zhihu-blue text-[20px] font-semibold text-white">
          知
        </div>
        <div>
          <h1 className="font-headline text-headline-md text-on-surface">探索卡</h1>
          <p className="mt-1 font-caption text-caption text-on-surface-variant">知乎每日知识卡片 · Exploration Card</p>
        </div>
      </motion.header>

      <motion.section
        aria-label="探索卡示例堆叠"
        className="flex flex-col items-center justify-center py-4"
        initial={{ opacity: 0, y: 16, scale: 0.97 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ duration: 0.45, delay: 0.08, ease: [0.22, 1, 0.36, 1] }}
      >
        <div className="relative flex h-[330px] w-[240px] items-center justify-center">
          <div aria-hidden="true" className="poker-card-back stack-layer h-[288px] w-[204px]"
            style={{ transform: 'translate(-14px, 6px) rotate(-6deg)' }} />
          <div aria-hidden="true" className="poker-card-back stack-layer h-[288px] w-[204px]"
            style={{ transform: 'translate(14px, 4px) rotate(5deg)' }} />
          <article className="poker-card-paper relative flex h-[304px] w-[216px] flex-col justify-between rounded-lg border border-outline p-space-24">
            <div className="flex items-center justify-between">
              <span className="font-mono font-caption text-caption tabular-nums text-on-surface-variant">NO. 042</span>
              <span className="rounded-md border border-outline bg-surface px-2 py-1 font-caption text-caption">实证</span>
            </div>
            <div>
              <p className="mb-2 font-caption text-caption text-primary-text">认知科学 · 今日一卡</p>
              <h2 className="font-headline text-title-sm text-on-surface">
                为什么「心流」往往发生在难度略高 4% 的时刻？
              </h2>
            </div>
            <div className="flex items-center justify-between border-t border-outline pt-3">
              <span className="font-caption text-caption tabular-nums text-on-surface-variant">2026.12.03</span>
              <span className="font-caption text-caption text-primary-text">每日卡组</span>
            </div>
          </article>
        </div>
        <p className="mt-4 max-w-[280px] text-center font-body text-body-sm text-on-surface-variant">
          每天只发经过事实核查的知识卡片，不设无限信息流。
        </p>
      </motion.section>

      <motion.footer
        className="flex flex-col gap-3"
        initial={{ opacity: 0, y: 16 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4, delay: 0.18, ease: [0.22, 1, 0.36, 1] }}
      >
        {err && <p role="alert" className="text-center font-caption text-caption text-grade-contested">{err}</p>}
        <button type="button" onClick={() => void loginZhihu()} disabled={busy}
          className="min-h-[48px] w-full rounded-md bg-zhihu-blue font-label text-label-md text-white disabled:opacity-60">
          使用知乎账号登录 / Continue with Zhihu
        </button>
        <button type="button" onClick={() => void enterAsGuest()} disabled={busy}
          className="min-h-[48px] w-full rounded-md border border-outline bg-white font-label text-label-md text-primary-text disabled:opacity-60">
          先看看今日卡 / Preview as guest
        </button>
        <p className="text-center font-caption text-caption text-on-surface-variant">
          登录即同意
          <a href="#privacy" onClick={(e) => e.preventDefault()} className="mx-1 text-primary-text underline">隐私政策</a>
          与
          <a href="#terms" onClick={(e) => e.preventDefault()} className="mx-1 text-primary-text underline">用户协议</a>
        </p>
      </motion.footer>
    </div>
  )
}
