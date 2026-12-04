import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../../api/client'
import { ZhihuProfilePage } from '../ZhihuProfilePage'

vi.mock('../../api/client', () => ({
  ApiError: class ApiError extends Error {},
  api: {
    meProfile: vi.fn(),
    zhihuFollowees: vi.fn(),
    zhihuContents: vi.fn(),
  },
}))

const profile = {
  uid: '969570047710216200',
  hashId: 'h1',
  fullname: '小明',
  avatarUrl: 'https://picx.zhimg.com/a.jpg',
  headline: '一句话介绍',
  description: '详细描述',
  updatedAt: '',
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/me/profile']}>
      <ZhihuProfilePage />
    </MemoryRouter>,
  )
}

describe('ZhihuProfilePage', () => {
  beforeEach(() => {
    vi.mocked(api.meProfile).mockReset()
    vi.mocked(api.zhihuFollowees).mockReset()
    vi.mocked(api.zhihuContents).mockReset()
  })

  it('游客未绑定知乎时展示登录入口', async () => {
    vi.mocked(api.meProfile).mockResolvedValue({ linked: false, userDataReady: true })
    renderPage()

    expect(await screen.findByText('还没有绑定知乎账号')).toBeInTheDocument()
    const link = screen.getByRole('link', { name: '使用知乎账号登录' })
    expect(link).toHaveAttribute('href', '/api/v1/auth/zhihu/authorize')
  })

  it('展示资料、关注与创作', async () => {
    vi.mocked(api.meProfile).mockResolvedValue({
      linked: true, userDataReady: true, profile,
    })
    vi.mocked(api.zhihuFollowees).mockResolvedValue({
      items: [{ fullname: '知乎日报', urlToken: 't', url: 'https://www.zhihu.com/people/t',
        avatarUrl: 'https://pic1.zhimg.com/a.jpg', headline: '热门的', gender: 1, followerCount: 398489115 }],
      paging: { isEnd: false, nextOffset: '20', totals: 57 },
      profile,
    })
    vi.mocked(api.zhihuContents).mockResolvedValue({
      items: [{ contentType: 'answer', url: 'https://www.zhihu.com/answer/1', createdAt: 1700000000,
        likeCount: 3, commentCount: 1, favoriteCount: 0, title: '一条回答', summary: '摘要' }],
      paging: { isEnd: true, totals: 1 },
      profile,
    })

    renderPage()

    expect(await screen.findByText('小明')).toBeInTheDocument()
    expect(screen.getByText('UID 969570047710216200')).toBeInTheDocument()
    expect(await screen.findByText('知乎日报')).toBeInTheDocument()
    expect(await screen.findByText('一条回答')).toBeInTheDocument()

    // 关注列表未到底：点加载更多应带上游 NextOffset（20），而不是自己 +limit
    fireEvent.click(screen.getByRole('button', { name: '加载更多关注' }))
    await waitFor(() => expect(api.zhihuFollowees).toHaveBeenCalledWith(20, 20))

    // 创作列表已到底：没有加载更多按钮
    expect(screen.queryByRole('button', { name: '加载更多创作' })).toBeNull()
  })

  it('服务端缺少 Access Secret 时给出提示但不挡资料展示', async () => {
    vi.mocked(api.meProfile).mockResolvedValue({ linked: true, userDataReady: false, profile })
    renderPage()

    expect(await screen.findByText('小明')).toBeInTheDocument()
    expect(screen.getByText(/尚未配置知乎 Access Secret/)).toBeInTheDocument()
    expect(api.zhihuFollowees).not.toHaveBeenCalled()
  })
})
