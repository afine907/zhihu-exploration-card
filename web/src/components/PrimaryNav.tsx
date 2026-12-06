import { NavLink, useLocation } from 'react-router-dom'
import { motion } from 'motion/react'
import { useI18n } from '../lib/i18n'

/**
 * 今日与我的轨迹：双端共用的导航入口。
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

/** 自绘 SVG：叠放卡片与轨迹折线。 */
const ITEMS: Item[] = [
  {
    to: '/today',
    label: '今日',
    icon: (a) => (
      <svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true"
        fill="none" stroke="currentColor" strokeWidth={a ? '1.8' : '1.5'} strokeLinejoin="round">
        <rect x="4" y="4" width="13" height="16" rx="2.6" transform="rotate(-15 10.5 12)" fill="white" />
        <rect x="8" y="4" width="13" height="16" rx="2.6" transform="rotate(15 14.5 12)" fill="white" />
        <rect x="6" y="5" width="13" height="16" rx="2.6" fill={a ? '#f2f4f7' : 'white'} />
      </svg>
    ),
  },
  {
    to: '/trajectory',
    label: '我的轨迹',
    icon: (a) => (
      <svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true"
        fill="none" stroke="currentColor" strokeWidth={a ? '1.9' : '1.5'} strokeLinecap="round">
        <path d="M3 17l5-5 4 3 5-7" strokeLinejoin="round" />
        <circle cx="20" cy="7" r="1.6" fill={a ? 'currentColor' : 'none'} />
      </svg>
    ),
  },
]

/** 移动端：固定底栏 */
export function BottomTabBar({ reading = false }: { reading?: boolean }) {
  const { t } = useI18n()
  // 今日页整屏是浅蓝底：底栏跟着用同一块底色 + 极轻的模糊，不再用白底把它和上面切开。
  // 其他页面是浅色内容区，保持原来的白底 + 分隔线。
  const isToday = useLocation().pathname.startsWith('/today')
  return (
    // BUG-6：原来写死 max-w-[375px]。当页面出现竖向滚动条时视口可用宽变成 360px，
    // 固定 375 的底栏被截断，右侧留下约 15px 死区，最右的「我的」tab 命中区被切掉近 1/6，
    // 手指略偏右就点不到。改为跟随视口宽度（left/right-0 + w-full），不再固定像素。
    <nav
      aria-label={t('主导航')}
      className={[
        'tab-bar-safe fixed bottom-0 left-0 right-0 z-20 flex w-full lg:hidden',
        reading ? 'bg-white' : isToday
          ? 'bg-[#E0EDFE]/95 backdrop-blur-sm'
          : 'border-t border-outline/70 bg-surface-card',
      ].join(' ')}
    >
      {ITEMS.map((it) => (
        <NavLink
          key={it.to}
          to={it.to}
          aria-label={t(it.label)}
          data-trajectory-link={it.to === '/trajectory' ? '' : undefined}
          className={({ isActive }) =>
            [
              'relative flex min-h-[44px] flex-1 flex-col items-center justify-center gap-[3px] py-[6px]',
              'font-caption text-caption transition-colors duration-state-change active:scale-[0.97]',
              isActive ? 'text-[#1772F6]' : 'text-[#707a88]',
            ].join(' ')
          }
        >
          {({ isActive }) => (
            <>
              {it.icon(isActive)}
              <span>{t(it.label)}</span>
            </>
          )}
        </NavLink>
      ))}
    </nav>
  )
}

/** 桌面端：左侧 240px rail */
export function SideRail({ reading = false }: { reading?: boolean }) {
  const { t, locale } = useI18n()
  return (
    <aside
      aria-label={t('主导航')}
      className={`hidden w-[240px] shrink-0 flex-col border-r border-outline px-space-16 py-space-24 lg:flex ${reading ? 'bg-white' : 'bg-surface-card'}`}
    >
      <div className="mb-space-32 flex items-center gap-space-12 px-space-8">
        <img className="side-rail-brand-icon h-9 w-9 shrink-0" src="/assets/cast/cast-logo.svg" alt="" width="36" height="36" />
        <div>
          <p className="flex items-baseline gap-1 text-[#17365a]"><span className="font-text-display text-[24px] leading-none tracking-[-.05em]" lang="en">Cast</span>{locale === 'zh' && <span className="font-text-serif text-[15px] font-medium">卡思</span>}</p>
          <p className="mt-1 font-caption text-caption text-on-surface-variant">{t('你的每日知乎探索卡片')}</p>
        </div>
      </div>

      <nav className="side-rail-nav flex flex-col gap-space-8">
        {ITEMS.map((it) => (
          <NavLink
            key={it.to}
            to={it.to}
            aria-label={t(it.label)}
            data-trajectory-link={it.to === '/trajectory' ? '' : undefined}
            className={({ isActive }) =>
              [
                'relative flex min-h-[44px] items-center gap-space-12 rounded-md px-space-12',
                'font-label text-label-md transition-colors duration-state-change active:scale-[0.99]',
                isActive
                  ? 'text-[#1772F6]'
                  : 'text-[#707a88] hover:bg-surface',
              ].join(' ')
            }
          >
            {({ isActive }) => (
              <>
                {isActive && !reading && (
                  <motion.span
                    layoutId="rail-active-indicator"
                    className="absolute inset-0 rounded-md bg-zhihu-blue-tint"
                    transition={{ type: 'spring', stiffness: 420, damping: 34 }}
                  />
                )}
                <span className="rail-nav-item-content relative z-10 flex w-full items-center justify-between gap-space-12">
                  {it.icon(isActive)}
                  <span className={`rail-nav-label ${locale === 'zh' ? 'rail-nav-label-zh' : ''}`}>{t(it.label)}</span>
                </span>
              </>
            )}
          </NavLink>
        ))}
      </nav>
    </aside>
  )
}
