import { NavLink } from 'react-router-dom'
import { motion } from 'motion/react'

/**
 * 四 tab 导航（交互稿 app_shell_4_tabs_mobile / _web）。
 *
 * 双端同构但形态不同：
 *   <1024px → fixed bottom tab bar（移动稿 nav.fixed.bottom-0，min-h-48px）
 *   ≥1024px → 左侧 240px rail（Web 稿 grid-cols-[240px_1fr]）
 * 语义统一用 nav > a[aria-current="page"]（收口交互稿双端 tablist/aria-current 不一致，见 8.1-⑤）。
 */

interface Item {
  to: string
  label: string
  icon: (active: boolean) => JSX.Element
}

/** 图标与交互稿 Material Symbols 对应：style / collections_bookmark / timeline / person */
const ITEMS: Item[] = [
  {
    to: '/today',
    label: '今日',
    icon: (a) => (
      <svg width="22" height="22" viewBox="0 0 24 24" aria-hidden="true"
        fill={a ? 'currentColor' : 'none'} stroke="currentColor" strokeWidth="1.6">
        <path d="M12 3l2.4 5.2 5.6.7-4.1 3.9 1 5.6-4.9-2.7-4.9 2.7 1-5.6L4 8.9l5.6-.7L12 3z" strokeLinejoin="round" />
      </svg>
    ),
  },
  {
    to: '/library',
    label: '卡片库',
    icon: (a) => (
      <svg width="22" height="22" viewBox="0 0 24 24" aria-hidden="true"
        fill={a ? 'currentColor' : 'none'} stroke="currentColor" strokeWidth="1.6">
        <rect x="4" y="3" width="16" height="18" rx="2" strokeLinejoin="round" />
        <path d="M9 3v8l3-2 3 2V3" strokeLinejoin="round" fill={a ? 'var(--ec-surface-card,#fff)' : 'none'} />
      </svg>
    ),
  },
  {
    to: '/trajectory',
    label: '我的轨迹',
    icon: (a) => (
      <svg width="22" height="22" viewBox="0 0 24 24" aria-hidden="true"
        fill="none" stroke="currentColor" strokeWidth={a ? '2.2' : '1.6'} strokeLinecap="round">
        <path d="M3 17l5-5 4 3 5-7" strokeLinejoin="round" />
        <circle cx="20" cy="7" r="1.6" fill={a ? 'currentColor' : 'none'} />
      </svg>
    ),
  },
  {
    to: '/me',
    label: '我的',
    icon: (a) => (
      <svg width="22" height="22" viewBox="0 0 24 24" aria-hidden="true"
        fill={a ? 'currentColor' : 'none'} stroke="currentColor" strokeWidth="1.6">
        <circle cx="12" cy="8" r="3.6" />
        <path d="M4.5 20c1.4-3.6 4.1-5.4 7.5-5.4s6.1 1.8 7.5 5.4" strokeLinecap="round" />
      </svg>
    ),
  },
]

/** 移动端：固定底栏 */
export function BottomTabBar() {
  return (
    // BUG-6：原来写死 max-w-[375px]。当页面出现竖向滚动条时视口可用宽变成 360px，
    // 固定 375 的底栏被截断，右侧留下约 15px 死区，最右的「我的」tab 命中区被切掉近 1/6，
    // 手指略偏右就点不到。改为跟随视口宽度（left/right-0 + w-full），不再固定像素。
    <nav
      aria-label="主导航"
      className="tab-bar-safe fixed bottom-0 left-0 right-0 z-20 flex w-full border-t border-outline bg-surface-card lg:hidden"
    >
      {ITEMS.map((it) => (
        <NavLink
          key={it.to}
          to={it.to}
          className={({ isActive }) =>
            [
              'relative flex min-h-[48px] flex-1 flex-col items-center justify-center gap-space-4 py-space-8',
              'font-caption text-caption transition-colors duration-state-change active:scale-[0.97]',
              isActive ? 'text-zhihu-blue' : 'text-on-surface-variant',
            ].join(' ')
          }
        >
          {({ isActive }) => (
            <>
              {isActive && (
                <motion.span
                  layoutId="tab-active-indicator"
                  className="absolute inset-x-4 top-0 h-0.5 rounded-full bg-zhihu-blue"
                  transition={{ type: 'spring', stiffness: 420, damping: 34 }}
                />
              )}
              {it.icon(isActive)}
              <span>{it.label}</span>
            </>
          )}
        </NavLink>
      ))}
    </nav>
  )
}

/** 桌面端：左侧 240px rail */
export function SideRail() {
  return (
    <aside
      aria-label="主导航"
      className="hidden w-[240px] shrink-0 flex-col border-r border-outline bg-surface-card px-space-16 py-space-24 lg:flex"
    >
      <div className="mb-space-32 flex items-center gap-space-12 px-space-8">
        <div className="flex h-9 w-9 items-center justify-center rounded-md bg-zhihu-blue font-headline text-title-sm text-on-primary">
          知
        </div>
        <div>
          <p className="font-headline text-title-sm text-on-surface">探索卡</p>
          <p className="font-caption text-caption text-on-surface-variant">Exploration Card</p>
        </div>
      </div>

      <nav className="flex flex-col gap-space-4">
        {ITEMS.map((it) => (
          <NavLink
            key={it.to}
            to={it.to}
            className={({ isActive }) =>
              [
                'relative flex min-h-[44px] items-center gap-space-12 rounded-md px-space-12',
                'font-label text-label-md transition-colors duration-state-change active:scale-[0.99]',
                isActive
                  ? 'text-zhihu-blue'
                  : 'text-on-surface-variant hover:bg-surface',
              ].join(' ')
            }
          >
            {({ isActive }) => (
              <>
                {isActive && (
                  <motion.span
                    layoutId="rail-active-indicator"
                    className="absolute inset-0 rounded-md bg-zhihu-blue-tint"
                    transition={{ type: 'spring', stiffness: 420, damping: 34 }}
                  />
                )}
                <span className="relative z-10 flex items-center gap-space-12">
                  {it.icon(isActive)}
                  <span>{it.label}</span>
                </span>
              </>
            )}
          </NavLink>
        ))}
      </nav>

      <p className="mt-auto px-space-8 font-caption text-caption text-on-surface-variant">
        双端同构导航 · 每日一组卡
      </p>
    </aside>
  )
}
