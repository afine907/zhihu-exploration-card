import { useEffect, useRef } from 'react'
import { createPortal } from 'react-dom'
import { useI18n } from '../lib/i18n'

/**
 * 游客用完免费额度后，第 4 次抽卡时的登录引导窗。
 *
 * 四条设计约束（评审意见）：
 *  1. 不是拦截：ESC、点遮罩、「先不登录」都能随手关掉，关掉后页面完全可用。
 *  2. 不制造焦虑：正文只说已经拿到什么、登录后能继续，不写「还剩几张」。
 *  3. 不诱导焦点：初始焦点落在关闭按钮（沿用 PosterDialog 的先例）。
 *  4. 打开期间把 #root 设为 inert：焦点与读屏都进不到背后的今日页，
 *     否则用户点到正文时焦点会回到 body，Tab 直接跳进底下的卡片（对照 App.tsx 对阅读 Overlay 的处理）。
 */
export function LoginGateDialog({
  freeCount,
  onClose,
  onLogin,
}: {
  /** 已发放的免费张数，用于把正文说准，避免写死后端一改就对不上。 */
  freeCount: number
  onClose: () => void
  onLogin: () => void
}) {
  const { t } = useI18n()
  const closeRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null
    // 弹窗是 createPortal 到 body 的，所以给 #root 设 inert 不会波及弹窗自身。
    const root = document.getElementById('root')
    const rootHadInert = root?.hasAttribute('inert') ?? false
    root?.setAttribute('inert', '')
    root?.setAttribute('aria-hidden', 'true')

    const prevOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'

    closeRef.current?.focus()

    // ESC 挂在 document 上：焦点一旦离开弹窗（例如用户点了正文），遮罩上的 onKeyDown 就收不到了。
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault()
        onClose()
      }
    }
    document.addEventListener('keydown', onKeyDown)

    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.body.style.overflow = prevOverflow
      if (!rootHadInert) {
        root?.removeAttribute('inert')
        root?.removeAttribute('aria-hidden')
      }
      previous?.focus()
    }
  }, [onClose])

  return createPortal(
    <div
      className="poster-backdrop login-gate-backdrop"
      onClick={onClose}
      onKeyDown={(event) => {
        // ESC 交给 document 监听；这里只负责把 Tab 关在弹窗内。
        if (event.key === 'Tab') {
          const buttons = Array.from(
            event.currentTarget.querySelectorAll<HTMLElement>('button:not(:disabled), a[href]'),
          )
          const first = buttons[0]
          const last = buttons[buttons.length - 1]
          if (event.shiftKey && document.activeElement === first) {
            event.preventDefault()
            last?.focus()
          } else if (!event.shiftKey && document.activeElement === last) {
            event.preventDefault()
            first?.focus()
          }
          event.stopPropagation()
        }
      }}
    >
      <section
        role="dialog"
        aria-modal="true"
        aria-labelledby="login-gate-title"
        aria-describedby="login-gate-body"
        className="poster-dialog login-gate-dialog"
        onClick={(event) => event.stopPropagation()}
      >
        <header>
          <h2 id="login-gate-title">{t('继续抽今天的卡')}</h2>
          <button ref={closeRef} type="button" onClick={onClose} aria-label={t('关闭')}>
            ×
          </button>
        </header>
        <p id="login-gate-body" className="login-gate-body">
          {t('你已经抽了 {count} 张。用知乎账号登录，今天的额度继续用，已经抽到的都会保留。', {
            count: freeCount,
          })}
        </p>
        <div className="login-gate-actions">
          <button type="button" className="editorial-button editorial-button-primary" onClick={onLogin}>
            {t('用知乎登录，继续抽')}
          </button>
          <button type="button" className="editorial-button" onClick={onClose}>
            {t('先不登录')}
          </button>
        </div>
        <p className="editorial-small">{t('只读取你的公开资料，不会代你发内容。')}</p>
      </section>
    </div>,
    document.body,
  )
}
