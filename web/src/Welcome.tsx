import { useI18n } from './lib/i18n'
import { LanguageSwitch } from './components/LanguageSwitch'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { motion } from 'motion/react'
import { api, ApiError, uuid } from './api/client'

/**
 * 登录/游客入口（交互稿 zhihu_oauth_entry_*）。
 * 交互稿明确「不强制登录，访客模式即可完整体验」，因此游客入口与登录按钮同等显著。
 * 桌面端（≥1024px）使用双栏稿；移动端保持原单栏布局，两套布局只渲染其一，避免重复的可交互元素。
 */
function useIsDesktop() {
  const query = '(min-width: 1024px)'
  const [isDesktop, setIsDesktop] = useState(() =>
    typeof window !== 'undefined' && window.matchMedia ? window.matchMedia(query).matches : false,
  )
  useEffect(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return
    const mq = window.matchMedia(query)
    const onChange = () => setIsDesktop(mq.matches)
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [])
  return isDesktop
}
export function Welcome({ onAuthed }: { onAuthed: () => void }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const isDesktop = useIsDesktop()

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

  if (isDesktop) {
    return (
      <div className="grid min-h-screen-dvh grid-cols-2 bg-surface text-on-surface">
        <div className="welcome-language"><LanguageSwitch /></div>
        {/* ---------- 左：视觉展示台 ---------- */}
        <section
          aria-label="探索卡视觉展示"
          className="flex flex-col justify-between border-r border-outline bg-[#E0EDFE] p-space-32"
        >
          <header className="flex items-center gap-space-12">
            <div
              aria-hidden="true"
              className="flex h-9 w-9 items-center justify-center rounded-md bg-zhihu-blue font-headline text-[20px] text-on-primary"
            >
              知
            </div>
            <div>
              <p className="font-headline text-title-sm text-on-surface">{t('探索卡')}</p>
              <p className="font-caption text-caption text-on-surface-variant">{t('知乎每日知识卡片')}</p>
            </div>
          </header>

          <div className="flex flex-1 flex-col items-center justify-center py-space-32">
            <div className="relative flex h-[440px] w-[340px] items-center justify-center">
              <div
                aria-hidden="true"
                className="poker-card-back absolute h-[384px] w-[272px] rounded-lg border border-outline"
                style={{ transform: 'translate(-24px, 10px) rotate(-6deg)' }}
              />
              <div
                aria-hidden="true"
                className="poker-card-back absolute h-[384px] w-[272px] rounded-lg border border-outline"
                style={{ transform: 'translate(24px, 6px) rotate(5deg)' }}
              />

              <article className="poker-card-paper relative flex h-[404px] w-[288px] flex-col justify-between rounded-lg border border-outline p-space-24">
                <div className="flex items-center justify-between gap-space-8">
                  <span className="font-caption text-caption tabular-nums text-on-surface-variant">
                    NO. 042 · 今日一卡
                  </span>
                  <span className="inline-flex items-center gap-space-8 rounded-md border border-outline bg-surface px-space-12 py-space-4 font-caption text-caption">
                    <svg className="text-grade-verified" width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
                      <rect x="1.5" y="1.5" width="9" height="9" rx="1.5" fill="currentColor" />
                    </svg>
                    <span className="text-on-surface">实证</span>
                  </span>
                </div>

                <div className="my-space-24">
                  <p className="mb-space-8 font-caption text-caption text-primary-text">认知科学 · 注意力机制</p>
                  <h2 className="mb-space-12 font-headline text-headline-md text-on-surface">
                    为什么「心流」往往发生在任务难度略高于能力 4% 的时刻？
                  </h2>
                  <p className="font-body text-body-sm text-on-surface-variant">
                    前额叶皮层在恰到好处的挑战下进入「瞬态低额叶」状态，自我监控退场，专注力自然接管。
                  </p>
                </div>

                <div className="flex items-center justify-between border-t border-outline pt-space-16">
                  <span className="font-caption text-caption tabular-nums text-on-surface-variant">2026.12.03</span>
                  <span className="font-caption text-caption text-primary-text">每日卡组</span>
                </div>
              </article>
            </div>
          </div>

          <p className="font-caption text-caption text-on-surface-variant">
            实证 · 共识 · 争议 · 推测 · 传说 · 虚构 — 清晰标注每一条知识的边界
          </p>
        </section>

        {/* ---------- 右：登录与访客入口 ---------- */}
        <section
          aria-label="登录与访客入口"
          className="flex flex-col items-center justify-center bg-surface-card p-space-32"
        >
          <div className="flex w-full max-w-[400px] flex-col gap-space-24">
            <div className="flex flex-col gap-space-12">
              <h1 className="font-headline text-headline-lg text-on-surface">{t('今天你想知道点什么？')}</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                {t('探索有卡，撬开问题的答案')}
              </p>
            </div>

            <div className="flex flex-col gap-space-12 pt-space-8">
              {err && <p role="alert" className="font-caption text-caption text-grade-contested">{t(err)}</p>}
              <button
                type="button"
                onClick={() => void loginZhihu()}
                disabled={busy}
                className="min-h-[48px] w-full rounded-md border border-zhihu-blue bg-zhihu-blue px-space-24 py-space-12 font-label text-label-md text-on-primary transition-colors duration-state-change hover:bg-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zhihu-blue focus-visible:ring-offset-2 disabled:opacity-60"
              >
                {t('使用知乎账号登录')}
              </button>
              <button
                type="button"
                onClick={() => void enterAsGuest()}
                disabled={busy}
                className="min-h-[48px] w-full rounded-md border border-outline bg-surface-card px-space-24 py-space-12 font-label text-label-md text-primary-text transition-colors duration-state-change hover:border-zhihu-blue hover:bg-zhihu-blue-tint focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zhihu-blue disabled:opacity-60"
              >
                {t('先看看今日卡')}
              </button>
            </div>

            <div className="flex flex-col gap-space-8 border-t border-outline pt-space-16">
              <p className="font-caption text-caption text-on-surface-variant">
                {t('使用知乎账号登录可同步你的阅读轨迹，访客模式也可完整体验今日抽卡与专题阅读流程')}
              </p>
              <div className="flex items-center gap-space-8 font-caption text-caption text-on-surface-variant">
                <span>{t('继续即代表同意')}</span>
                <a
                  href="#privacy"
                  onClick={(e) => e.preventDefault()}
                  className="inline-flex min-h-[44px] items-center text-primary-text underline underline-offset-2"
                >
                  {t('隐私政策')}
                </a>
                <span>{t('与')}</span>
                <a
                  href="#terms"
                  onClick={(e) => e.preventDefault()}
                  className="inline-flex min-h-[44px] items-center text-primary-text underline underline-offset-2"
                >
                  {t('用户协议')}
                </a>
              </div>
            </div>
          </div>
        </section>
      </div>
    )
  }

  return (
    <div className="welcome-screen mx-auto flex min-h-screen-dvh w-full max-w-[560px] flex-col justify-between bg-[#E0EDFE] px-space-24 pb-[max(24px,env(safe-area-inset-bottom))] pt-[max(24px,env(safe-area-inset-top))]">
      <div className="welcome-language"><LanguageSwitch /></div>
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
          <h1 className="font-headline text-headline-md text-on-surface">{t('探索卡')}</h1>
          <p className="mt-1 font-caption text-caption text-on-surface-variant">{t('知乎每日知识卡片')}</p>
        </div>
      </motion.header>

      <motion.section
        aria-label="探索卡示例堆叠"
        className="welcome-demo flex flex-col items-center justify-center py-4"
        initial={{ opacity: 0, y: 16, scale: 0.97 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ duration: 0.45, delay: 0.08, ease: [0.22, 1, 0.36, 1] }}
      >
        <div className="welcome-demo-stack relative flex h-[330px] w-[240px] items-center justify-center">
          <div aria-hidden="true" className="poker-card-back stack-layer welcome-demo-back h-[288px] w-[204px]"
            style={{ transform: 'translate(-14px, 6px) rotate(-6deg)' }} />
          <div aria-hidden="true" className="poker-card-back stack-layer welcome-demo-back h-[288px] w-[204px]"
            style={{ transform: 'translate(14px, 4px) rotate(5deg)' }} />
          <article className="poker-card-paper welcome-demo-card relative flex h-[304px] w-[216px] flex-col justify-between rounded-lg border border-outline p-space-24">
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
      </motion.section>

      <motion.footer
        className="flex flex-col gap-3"
        initial={{ opacity: 0, y: 16 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4, delay: 0.18, ease: [0.22, 1, 0.36, 1] }}
      >
        {err && <p role="alert" className="text-center font-caption text-caption text-grade-contested">{t(err)}</p>}
        <button type="button" onClick={() => void loginZhihu()} disabled={busy}
          className="min-h-[48px] w-full rounded-md bg-zhihu-blue font-label text-label-md text-white disabled:opacity-60">
          {t('使用知乎账号登录')}
        </button>
        <button type="button" onClick={() => void enterAsGuest()} disabled={busy}
          className="min-h-[48px] w-full rounded-md border border-outline bg-white font-label text-label-md text-primary-text disabled:opacity-60">
          {t('先看看今日卡')}
        </button>
        <p className="text-center font-caption text-caption text-on-surface-variant">
          {t('登录即同意')}
          <a href="#privacy" onClick={(e) => e.preventDefault()} className="mx-1 text-primary-text underline">{t('隐私政策')}</a>
          {t('与')}
          <a href="#terms" onClick={(e) => e.preventDefault()} className="mx-1 text-primary-text underline">{t('用户协议')}</a>
        </p>
      </motion.footer>
    </div>
  )
}
