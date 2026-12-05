import { useEffect, useState } from 'react'
import type { ReactNode } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { api } from '../api/client'
import type { Me } from '../api/types'
import { BottomTabBar, SideRail } from './PrimaryNav'
import { LanguageSwitch } from './LanguageSwitch'
import { useI18n } from '../lib/i18n'

/**
 * 应用外壳（交互稿 app_shell_4_tabs_*）。
 *
 * 移动端：内容区 + 固定底栏，内容底部留 88px 避免被底栏遮挡（稿内 pb-[88px]）。
 * 桌面端：左 rail + 内容区，内容居中不拉伸。
 *
 * 「我的知乎」头像入口：桌面今日页与标题同行，移动端和其他页面使用顶栏，
 * 点击进入用户主页（资料 + 关注 + 创作）。未登录/游客显示昵称首字母。
 */
export function AppShell({ children }: { children: ReactNode }) {
  const { t } = useI18n()
  const [me, setMe] = useState<Me | null>(null)

  useEffect(() => {
    // 头像信息失败不该打断主流程：静默降级成首字母
    api.me().then(setMe).catch(() => setMe(null))
  }, [])

  const initial = me?.nickname?.trim().charAt(0) || '知'
  // 今日页内容区使用浅蓝底，左侧菜单栏保持原底色
  const isToday = useLocation().pathname.startsWith('/today')

  return (
    <div className="flex min-h-screen-dvh bg-surface">
      <SideRail />
      <div className={`flex min-w-0 flex-1 flex-col ${isToday ? 'bg-[#E0EDFE]' : ''}`}>
        <header className={`app-user-controls ${isToday ? 'app-user-controls-today' : ''} sticky top-0 z-20 flex h-14 items-center justify-end border-b border-outline px-space-16 backdrop-blur ${isToday ? 'bg-[#E0EDFE]/95' : 'bg-surface/95'}`}>
          <div className="app-user-control-group flex items-center gap-space-12">
          <span className="hidden max-w-[160px] truncate font-caption text-caption text-on-surface-variant sm:inline">
            {me?.nickname ?? ''}
          </span>
          <LanguageSwitch />
          <Link
            to="/me/profile"
            aria-label={t('我的知乎主页')}
            data-testid="me-avatar-link"
            className="flex h-9 w-9 items-center justify-center overflow-hidden rounded-full border border-outline bg-surface-card transition-colors duration-state-change hover:border-outline-strong"
          >
            {me?.avatarUrl ? (
              <img src={me.avatarUrl} alt="" className="h-full w-full object-cover" loading="lazy" />
            ) : (
              <span className="font-label text-label-md text-on-surface-variant">{initial}</span>
            )}
          </Link>
          </div>
        </header>
        <div className="flex-1 pb-[var(--app-tabbar-reserve)] lg:pb-0">{children}</div>
      </div>
      <BottomTabBar />
    </div>
  )
}
