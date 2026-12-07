import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { MePage, TrajectoryPage } from '../OtherPages'
import { api } from '../../api/client'
import type { Me, TrajectoryResult } from '../../api/types'

/**
 * 「只有文字、没有出口」的三处补齐后，这里钉住其中两处的登录入口：
 *  - 「我的」页能力清单下的登录按钮
 *  - 「我的轨迹」页 guestNotice 横幅上的登录按钮
 * （第三处是阅读页收藏被 403 拦下，见 ReadingPage.test.tsx。）
 */

function makeMe(over: Partial<Me> = {}): Me {
  return {
    userId: 1,
    isGuest: true,
    nickname: '访客',
    avatarUrl: '',
    subtitle: '游客',
    capabilities: { canDraw: true, canCollect: false, canSyncTrajectory: false, canManageTags: false },
    ...over,
  }
}

function makeTrajectory(over: Partial<TrajectoryResult> = {}): TrajectoryResult {
  return {
    stats: { cardsRead: 3, disciplines: 2, streakDays: 1, totalDrawn: 3, preferredGrades: [] },
    timeline: [],
    nextCursor: null,
    hasMore: false,
    ...over,
  }
}

beforeEach(() => {
  vi.restoreAllMocks()
})

describe('「我的」页的登录入口', () => {
  it('游客看得到「用知乎登录，同步收藏与轨迹」', async () => {
    vi.spyOn(api, 'me').mockResolvedValue(makeMe())

    render(
      <MemoryRouter>
        <MePage />
      </MemoryRouter>,
    )

    expect(await screen.findByRole('button', { name: '用知乎登录，同步收藏与轨迹' })).toBeInTheDocument()
  })

  it('已绑定用户不再显示该按钮', async () => {
    vi.spyOn(api, 'me').mockResolvedValue(
      makeMe({ isGuest: false, zhihuLinked: true, capabilities: { canDraw: true, canCollect: true, canSyncTrajectory: true, canManageTags: false } }),
    )

    render(
      <MemoryRouter>
        <MePage />
      </MemoryRouter>,
    )

    expect(await screen.findByText('访客')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '用知乎登录，同步收藏与轨迹' })).not.toBeInTheDocument()
  })
})

describe('「我的轨迹」页的登录入口', () => {
  it('guestNotice 存在时给出登录按钮', async () => {
    vi.spyOn(api, 'trajectory').mockResolvedValue(makeTrajectory({ guestNotice: '绑定知乎账号后可长期同步阅读轨迹' }))

    render(
      <MemoryRouter>
        <TrajectoryPage />
      </MemoryRouter>,
    )

    expect(await screen.findByText('绑定知乎账号后可长期同步阅读轨迹')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '用知乎登录' })).toBeInTheDocument()
  })

  it('已绑定用户没有 guestNotice 时不出现登录按钮', async () => {
    vi.spyOn(api, 'trajectory').mockResolvedValue(makeTrajectory())

    render(
      <MemoryRouter>
        <TrajectoryPage />
      </MemoryRouter>,
    )

    expect(await screen.findByText('我的轨迹')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '用知乎登录' })).not.toBeInTheDocument()
  })
})
