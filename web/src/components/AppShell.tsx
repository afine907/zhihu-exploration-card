import type { ReactNode } from 'react'
import { BottomTabBar, SideRail } from './PrimaryNav'

/**
 * 应用外壳（交互稿 app_shell_4_tabs_*）。
 *
 * 移动端：内容区 + 固定底栏，内容底部留 88px 避免被底栏遮挡（稿内 pb-[88px]）。
 * 桌面端：左 rail + 内容区，内容居中不拉伸。
 */
export function AppShell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-screen bg-surface">
      <SideRail />
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex-1 pb-[88px] lg:pb-0">{children}</div>
      </div>
      <BottomTabBar />
    </div>
  )
}
