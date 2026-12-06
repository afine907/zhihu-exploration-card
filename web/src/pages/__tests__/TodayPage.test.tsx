import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { TodayPage } from '../TodayPage'
import { api } from '../../api/client'
import type { TodayView } from '../../api/types'

/** 产品明确要求：动效不可调整，红框内的开关/跳过/状态条都不应再渲染。 */

function makeToday(over: Partial<TodayView> = {}): TodayView {
  return {
    bizDate: '2026-12-04',
    drawState: 'fresh',
    poolSize: 20,
    drawnCount: 0,
    remaining: 20,
    drawnCards: [],
    justDrawn: null,
    cardBack: { cardNoLabel: 'NO. ???', brandMark: 'ZHIHU · EXPLORE' },
    nextResetAt: '2026-12-05T00:00:00+08:00',
    ...over,
  }
}

beforeEach(() => {
  vi.restoreAllMocks()
})

describe('TodayPage', () => {
  it('不渲染减弱动态、跳过动画与三态状态条', async () => {
    vi.spyOn(api, 'today').mockResolvedValue(makeToday())

    render(
      <MemoryRouter>
        <TodayPage />
      </MemoryRouter>,
    )

    expect(await screen.findByText('今日探索卡')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /抽今日卡/ })).toBeInTheDocument()

    for (const removed of ['减弱动态', '跳过动画 / Skip', '牌堆待抽', '翻转中态', '今日落定']) {
      expect(screen.queryByText(removed)).not.toBeInTheDocument()
    }
  })

  it('展示每天最多十张的额度，不能把内容池容量当作每日额度', async () => {
    vi.spyOn(api, 'today').mockResolvedValue(makeToday())

    render(
      <MemoryRouter>
        <TodayPage />
      </MemoryRouter>,
    )

    expect((await screen.findAllByText(/每日最多 10 张/)).length).toBeGreaterThan(0)
  })
})
