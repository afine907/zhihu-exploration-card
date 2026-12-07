import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { api, ApiError } from '../../api/client'
import type { CardDetail } from '../../api/types'
import { ReadingPage } from '../ReadingPage'
import { TrajectoryPage } from '../OtherPages'
import { LanguageProvider } from '../../lib/i18n'

vi.mock('../../api/client', async (original) => ({
  ...await original<typeof import('../../api/client')>(),
  api: { openReading: vi.fn(), card: vi.fn(), vote: vi.fn(), collect: vi.fn(), progress: vi.fn(), trajectory: vi.fn(), comments: vi.fn(), postComment: vi.fn() },
}))
const card: CardDetail = {
  cardNo: 101, cardNoLabel: 'NO. 101', grade: 'consensus', gradeLabel: '共识', discipline: '生存物理',
  title: '深海鱼为什么不会被压扁？', summary: '关键是压力差。', verifier: '内容稿整理', verifiedAt: '2026-12-05', readingMinutes: 2,
  readingBoundary: '', isCollected: false, isWithdrawn: false, readingProgress: { maxPct: 0, completed: false },
  editorial: { shortTitle: '深海之下，\n柔软的生存术', eyebrow: '看山的知识小刊', cover: '/illustrations/01/cover.webp', coverAlt: '深海封面', issue: '01', imageNote: '情境演绎' },
  blocks: [{ id: 11, seq: 1, type: 'inline_poll', payload: { question: '你觉得是什么原因？', options: [{ key: 'low', label: '硬扛' }, { key: 'optimal', label: '减小压差' }, { key: 'high', label: '特殊涂层' }], correctKey: 'optimal', resultBody: '体液可以传递压力。' } },
    ...[1, 2, 3].map((n) => ({ id: 20+n, seq: n+1, type: 'illustration' as const, payload: { title: `故事${n}`, text: `解释${n}`, src: `/illustrations/01/story-${n}.webp`, alt: `插图${n}` } }))],
  sources: { summary: '参考来源', count: 1, items: [{ seq: 1, citation: '署名原文', url: 'https://www.zhihu.com/question/1', peerReviewed: false }] },
}
function read() { return render(<MemoryRouter initialEntries={['/cards/101']}><Routes><Route path="/cards/:cardNo" element={<ReadingPage />} /><Route path="/today" element={<p>今日页面</p>} /></Routes></MemoryRouter>) }
beforeEach(() => { vi.resetAllMocks(); vi.mocked(api.openReading).mockResolvedValue(card); vi.mocked(api.progress).mockResolvedValue({ saved: true }); vi.mocked(api.comments).mockResolvedValue({ items: [], total: 0, nextCursor: null }) })

describe('杂志阅读页', () => {
  it('中英文正文可原地切换，无需再次记录打开阅读', async () => {
    const english = {
      title: 'Why can deep-sea fish survive?',
      shortTitle: 'Under Pressure',
      hook: 'A fish swims past a crushed bottle.',
      summary: 'Pressure difference matters.',
      stages: [1, 2, 3].map(n => ({ title: `Stage ${n}`, text: `English paragraph ${n}` })),
    }
    vi.mocked(api.openReading).mockResolvedValue({
      ...card,
      editorial: { ...card.editorial!, english },
      blocks: [...card.blocks, { id: 44, seq: 6, type: 'conclusion', payload: { text: '中文结语' } }],
    })
    render(<LanguageProvider><MemoryRouter initialEntries={['/cards/101']}><Routes>
      <Route path="/cards/:cardNo" element={<ReadingPage />} />
    </Routes></MemoryRouter></LanguageProvider>)
    expect(await screen.findByText('解释3')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Switch to English' }))
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(english.shortTitle)
    for (const stage of english.stages) expect(screen.getByText(stage.text)).toBeInTheDocument()
    expect(screen.getByText(english.summary)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '切换为中文' }))
    expect(screen.getByText('解释3')).toBeInTheDocument()
    expect(api.openReading).toHaveBeenCalledTimes(1)
  })
  it('显示完整封面、三幅带文字的故事和可点击署名来源，跳过互动也能阅读', async () => {
    read()
    expect(await screen.findByRole('heading', { level: 1 })).toHaveTextContent('柔软的生存术')
    expect(screen.getAllByAltText(/^插图/)).toHaveLength(3)
    expect(document.querySelector('.editorial-masthead .grade-dot')).toBeInTheDocument()
    expect(screen.queryByText(/图解演绎/)).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: /署名原文/ })).toHaveAttribute('href', 'https://www.zhihu.com/question/1')
    expect(screen.getByRole('link', { name: /跳过/ })).toHaveAttribute('href', '#story-start')
    // 封面按多分辨率切换，宽高保留避免 CLS，首屏 eager 加载
    const cover = screen.getByAltText('深海封面')
    expect(cover).toHaveAttribute('srcset', '/illustrations/01/cover-480.webp 480w, /illustrations/01/cover-960.webp 960w, /illustrations/01/cover.webp 1600w')
    expect(cover).toHaveAttribute('sizes', '(max-width: 1024px) 100vw, 720px')
    expect(cover).toHaveAttribute('loading', 'eager')
    expect(cover).toHaveAttribute('decoding', 'async')
    await userEvent.click(screen.getByRole('button', { name: '收起返回今日探索卡' }))
    expect(screen.getByText('今日页面')).toBeInTheDocument()
    expect(api.collect).not.toHaveBeenCalled()
    expect(api.vote).not.toHaveBeenCalled()
  })
  it('投票失败后可重试，成功后保留真实选择并禁止重复提交，不虚构百分比', async () => {
    vi.mocked(api.vote).mockRejectedValueOnce(new Error('offline')).mockResolvedValue({ userVote: 'optimal', isCorrect: true, distribution: null })
    read()
    const choice = await screen.findByRole('button', { name: /减小压差/ })
    await userEvent.click(choice)
    expect(await screen.findByRole('alert')).toHaveTextContent('提交失败')
    await userEvent.click(choice)
    expect(await screen.findByText(/猜中了/)).toBeInTheDocument()
    expect(choice).toBeDisabled()
    expect(screen.getByText('样本不足，暂不展示占比')).toBeInTheDocument()
    expect(api.vote).toHaveBeenLastCalledWith(101, 11, 'optimal')
  })
  it('收藏成功再更新星号；取消收藏保留抽卡记录', async () => {
    vi.mocked(api.collect).mockResolvedValueOnce({ isCollected: true }).mockResolvedValueOnce({ isCollected: false })
    read()
    await userEvent.click(await screen.findByRole('button', { name: '收藏' }))
    expect(await screen.findByRole('button', { name: '取消收藏' })).toHaveAttribute('aria-pressed', 'true')
    await userEvent.click(screen.getByRole('button', { name: '取消收藏' }))
    expect(await screen.findByText(/阅读记录仍保留/)).toBeInTheDocument()
  })
  it('游客不能假收藏，保留阅读并提示绑定', async () => {
    vi.mocked(api.collect).mockRejectedValue(new ApiError(40301, '游客禁止', 403))
    read(); await userEvent.click(await screen.findByRole('button', { name: '收藏' }))
    expect(await screen.findByText(/收藏需要先绑定知乎账号/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '收藏' })).toHaveAttribute('aria-pressed', 'false')
    // 提示必须带出口：点一下就能去登录，而不是只告诉用户「需要绑定」
    expect(screen.getByRole('button', { name: '用知乎登录，收藏这张卡' })).toBeInTheDocument()
  })
  it('评论与正文并行加载：正文未返回时评论已挂载', async () => {
    let resolveCard!: (value: CardDetail) => void
    vi.mocked(api.openReading).mockImplementation(() => new Promise<CardDetail>((resolve) => { resolveCard = resolve }))
    read()
    expect(await screen.findByText('还没有评论。第一个新问题，可能就从你开始。')).toBeInTheDocument()
    expect(api.comments).toHaveBeenCalled()
    await act(async () => { resolveCard(card) })
    expect(await screen.findByRole('heading', { level: 1 })).toHaveTextContent('柔软的生存术')
  })
  it('未解锁时不给正文，并提供回今日入口', async () => {
    vi.mocked(api.openReading).mockRejectedValue(new ApiError(40302, '未解锁', 403))
    read()
    expect(await screen.findByRole('alert')).toHaveTextContent('还没抽到')
    expect(screen.queryByAltText('深海封面')).not.toBeInTheDocument()
  })
  it('评论失败保留原文字和幂等键，重试成功后显示真实评论', async () => {
    vi.mocked(api.postComment).mockRejectedValueOnce(new Error('offline')).mockResolvedValue({ id: 7, author: '访客读者', body: '还想了解鱼鳔', createdAt: '2026-12-05T12:00:00Z', isMine: true })
    read()
    const input = await screen.findByRole('textbox', { name: '写下你的评论' })
    await userEvent.type(input, '还想了解鱼鳔')
    await userEvent.click(screen.getByRole('button', { name: '发布评论' }))
    expect(await screen.findByText(/原文字已保留/)).toBeInTheDocument()
    expect(input).toHaveValue('还想了解鱼鳔')
    const originalKey = vi.mocked(api.postComment).mock.calls[0][2]
    await userEvent.click(screen.getByRole('button', { name: '发布评论' }))
    expect(await screen.findByText('评论已发布')).toBeInTheDocument()
    expect(screen.getByText('还想了解鱼鳔')).toBeInTheDocument()
    expect(vi.mocked(api.postComment).mock.calls[1][2]).toBe(originalKey)
    expect(input).toHaveValue('')
  })
})

describe('我的轨迹', () => {
  it('默认展示全部记录；星号标记收藏，按钮只筛选收藏，切回不丢记录', async () => {
    vi.mocked(api.trajectory).mockResolvedValue({ stats: { cardsRead: 0, disciplines: 0, streakDays: 1, totalDrawn: 2, preferredGrades: [] }, timeline: [
      { cardNo: 101, cardNoLabel: 'NO. 101', bizDate: '2026-12-05', title: '收藏的鱼', grade: 'consensus', gradeLabel: '共识', maxPct: 0, isCollected: true },
      { cardNo: 102, cardNoLabel: 'NO. 102', bizDate: '2026-12-05', title: '未收藏的企鹅', grade: 'consensus', gradeLabel: '共识', maxPct: 0, isCollected: false },
    ], nextCursor: null, hasMore: false })
    render(<MemoryRouter><TrajectoryPage /></MemoryRouter>)
    expect(await screen.findByText('未收藏的企鹅')).toBeInTheDocument()
    expect(screen.getAllByLabelText('已收藏')).toHaveLength(1)
    await userEvent.click(screen.getByRole('button', { name: /只看收藏/ }))
    expect(screen.queryByText('未收藏的企鹅')).not.toBeInTheDocument()
    expect(screen.getByText('收藏的鱼')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: /只看收藏/ }))
    await waitFor(() => expect(screen.getByText('未收藏的企鹅')).toBeInTheDocument())
  })

  it('加载更多按 nextCursor 追加去重、不清空已加载项，统计始终取后端全量', async () => {
    const stats = { cardsRead: 99, disciplines: 7, streakDays: 3, totalDrawn: 120, preferredGrades: [] }
    vi.mocked(api.trajectory)
      .mockResolvedValueOnce({ stats, timeline: [
        { cardNo: 101, cardNoLabel: 'NO. 101', bizDate: '2026-12-05', title: '第一页的鱼', grade: 'consensus', gradeLabel: '共识', maxPct: 0, isCollected: false },
        { cardNo: 102, cardNoLabel: 'NO. 102', bizDate: '2026-12-05', title: '第一页的企鹅', grade: 'consensus', gradeLabel: '共识', maxPct: 0, isCollected: false },
      ], nextCursor: 100, hasMore: true })
      .mockResolvedValueOnce({ stats, timeline: [
        { cardNo: 103, cardNoLabel: 'NO. 103', bizDate: '2026-12-04', title: '第二页的鲸鱼', grade: 'consensus', gradeLabel: '共识', maxPct: 0, isCollected: false },
        { cardNo: 102, cardNoLabel: 'NO. 102', bizDate: '2026-12-05', title: '第一页的企鹅', grade: 'consensus', gradeLabel: '共识', maxPct: 0, isCollected: false },
      ], nextCursor: null, hasMore: false })
    render(<MemoryRouter><TrajectoryPage /></MemoryRouter>)
    expect(await screen.findByText('第一页的鱼')).toBeInTheDocument()
    expect(screen.getByText('99')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '加载更多' }))
    expect(await screen.findByText('第二页的鲸鱼')).toBeInTheDocument()
    // 不清空已加载项，重复 cardNo 不重复追加
    expect(screen.getByText('第一页的鱼')).toBeInTheDocument()
    expect(screen.getAllByText('第一页的企鹅')).toHaveLength(1)
    expect(screen.getByText('99')).toBeInTheDocument()
    expect(api.trajectory).toHaveBeenLastCalledWith(100, 20, expect.anything())
    await waitFor(() => expect(screen.queryByRole('button', { name: '加载更多' })).not.toBeInTheDocument())
  })
})

describe('文字版小刊', () => {
  const textCard: CardDetail = {
    ...card,
    cardNo: 117,
    title: '心流状态是怎么产生的？',
    editorial: {
      shortTitle: '先把问题\n放进场景', eyebrow: '卡思知识小刊 · 2026.12.07',
      cover: '', coverAlt: '心流状态是怎么产生的？ · 文字版', issue: '2026.12.07',
      imageNote: '本文为文字版，无插图。', hook: '同样一个现象，换一个条件就会得到不同的结果。',
    },
    blocks: [
      { id: 51, seq: 1, type: 'editorial', payload: {} },
      { id: 52, seq: 2, type: 'inline_poll', payload: { question: '心流状态是怎么产生的？', options: [{ key: 'low', label: 'A' }, { key: 'optimal', label: 'B' }, { key: 'high', label: 'C' }], correctKey: 'optimal', resultBody: '机制解释' } },
      ...[1, 2, 3].map((n) => ({ id: 60 + n, seq: n + 2, type: 'story_stage' as const, payload: { title: `第${n}幕`, text: `第${n}幕正文` } })),
      { id: 70, seq: 6, type: 'conclusion', payload: { text: '带走一个新发现。' } },
      { id: 71, seq: 7, type: 'inline_poll', payload: { position: 'end', question: '再想一步？', options: [{ key: 'low', label: 'A' }, { key: 'optimal', label: 'B' }, { key: 'high', label: 'C' }], correctKey: 'optimal', resultBody: '解释' } },
    ],
  }

  it('无封面时渲染三幕文字与两道投票，不渲染漫画或图片', async () => {
    vi.mocked(api.openReading).mockResolvedValue(textCard)
    render(<MemoryRouter initialEntries={['/cards/117']}><Routes><Route path="/cards/:cardNo" element={<ReadingPage />} /><Route path="/today" element={<p>今日页面</p>} /></Routes></MemoryRouter>)
    expect(await screen.findByRole('heading', { level: 1 })).toHaveTextContent('先把问题')
    expect(document.querySelectorAll('.editorial-stage')).toHaveLength(3)
    expect(document.querySelector('.editorial-comics')).toBeNull()
    expect(document.querySelectorAll('img')).toHaveLength(0)
    expect(screen.getByText('第1幕正文')).toBeInTheDocument()
    expect(screen.getByText('带走一个新发现。')).toBeInTheDocument()
  })
})
