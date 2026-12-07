import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { TodayPage } from '../TodayPage'
import { api } from '../../api/client'
import { zhihuLogin } from '../../lib/auth'
import type { TodayView } from '../../api/types'

/**
 * 产品明确要求：动效不可调整，红框内的开关/跳过/状态条都不应再渲染。
 * 游客额度用完后的登录引导见文件末尾的 describe。
 */

vi.mock('../../lib/auth', () => ({
  zhihuLogin: vi.fn(),
  currentReturnTo: () => '/today',
}))

/** 与页面实现一致：关窗标记按业务日存，跨天会重新引导。 */
const GATE_KEY = 'ec.login-gate-dismissed:2026-12-04'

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

/** 游客已免费抽满 3 张：remaining 已被服务端收敛到 0，池子里还有卡。 */
function guestGateView(over: Partial<TodayView> = {}): TodayView {
  return makeToday({
    drawState: 'exhausted',
    drawnCount: 3,
    remaining: 0,
    availableCount: 17,
    dailyLimit: 10,
    guestDrawLimit: 3,
    reason: 'login_required',
    ...over,
  })
}

beforeEach(() => {
  vi.restoreAllMocks()
  vi.clearAllMocks()
  sessionStorage.clear()
})

afterEach(() => {
  sessionStorage.clear()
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

describe('游客额度用完后的登录引导', () => {
  it('第 4 次点抽卡先弹引导窗，不消耗额度也不报错', async () => {
    vi.spyOn(api, 'today').mockResolvedValue(guestGateView())
    const draw = vi.spyOn(api, 'draw').mockResolvedValue(guestGateView())

    render(
      <MemoryRouter>
        <TodayPage />
      </MemoryRouter>,
    )

    await userEvent.click(await screen.findByRole('button', { name: '再抽一张' }))

    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    expect(screen.getByText('继续抽今天的卡')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '用知乎登录，继续抽' })).toBeInTheDocument()
    // 关键：弹窗只是引导，不能顺手把第 4 张抽掉
    expect(draw).not.toHaveBeenCalled()
  })

  it('「先不登录」关掉后页面照常可用，按钮变为「登录后继续抽」且不再弹窗', async () => {
    vi.spyOn(api, 'today').mockResolvedValue(guestGateView())
    const draw = vi.spyOn(api, 'draw').mockResolvedValue(guestGateView())

    render(
      <MemoryRouter>
        <TodayPage />
      </MemoryRouter>,
    )

    await userEvent.click(await screen.findByRole('button', { name: '再抽一张' }))
    await userEvent.click(await screen.findByRole('button', { name: '先不登录' }))

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(sessionStorage.getItem(GATE_KEY)).toBe('1')

    const cta = await screen.findByRole('button', { name: '登录后继续抽' })
    await userEvent.click(cta)

    // 不再重复弹窗，直接去登录；抽卡请求自始至终没有发出
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(zhihuLogin).toHaveBeenCalledTimes(1)
    expect(draw).not.toHaveBeenCalled()
  })

  it('本会话已关过窗：直接展示登录入口，额度数字只出现在小字里', async () => {
    sessionStorage.setItem(GATE_KEY, '1')
    vi.spyOn(api, 'today').mockResolvedValue(guestGateView())

    render(
      <MemoryRouter>
        <TodayPage />
      </MemoryRouter>,
    )

    const cta = await screen.findByRole('button', { name: '登录后继续抽' })
    // 按钮文案里不能有数字，避免「还剩 N 张」的催促感
    expect(cta).toHaveTextContent(/^登录后继续抽$/)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(screen.getByText(/今天还剩 7 张/)).toBeInTheDocument()
    expect(screen.getByText(/登录后不会丢/)).toBeInTheDocument()
  })

  it('池子比额度更小时，小字里的剩余张数跟着收敛', async () => {
    sessionStorage.setItem(GATE_KEY, '1')
    // 只剩 2 张可抽（比如当天多数卡已读过），不能写死「还剩 7 张」
    vi.spyOn(api, 'today').mockResolvedValue(guestGateView({ availableCount: 2 }))

    render(
      <MemoryRouter>
        <TodayPage />
      </MemoryRouter>,
    )

    expect(await screen.findByRole('button', { name: '登录后继续抽' })).toBeInTheDocument()
    expect(screen.getByText(/今天还剩 2 张/)).toBeInTheDocument()
  })

  it('只抽了 2 张时仍是正常抽卡按钮，不提前打扰', async () => {
    vi.spyOn(api, 'today').mockResolvedValue(
      makeToday({ drawnCount: 2, remaining: 1, availableCount: 18, dailyLimit: 10, guestDrawLimit: 3 }),
    )

    render(
      <MemoryRouter>
        <TodayPage />
      </MemoryRouter>,
    )

    expect(await screen.findByRole('button', { name: /再抽一张（剩 1）/ })).toBeInTheDocument()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('已绑定知乎的用户（无 guestDrawLimit）不会进入引导形态', async () => {
    vi.spyOn(api, 'today').mockResolvedValue(
      makeToday({ drawState: 'exhausted', drawnCount: 10, remaining: 0, availableCount: 0, dailyLimit: 10 }),
    )

    render(
      <MemoryRouter>
        <TodayPage />
      </MemoryRouter>,
    )

    expect(await screen.findByText('今日已抽满 10 张，明天再来吧～')).toBeInTheDocument()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })
})
