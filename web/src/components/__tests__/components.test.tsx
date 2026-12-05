import { describe, it, expect, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { GradeBadge } from '../GradeBadge'
import { DrawnCardsStrip } from '../DrawnCardsStrip'
import type { DrawnCard } from '../../api/types'

/**
 * 设计系统硬约束：分级徽章必须 icon + 文本 + 色三件套，颜色不得单独表意。
 * 因此测试断言的是「文本 + 可访问图标形状」，而不是颜色。
 */

describe('GradeBadge', () => {
  it('渲染中文分级文本（不依赖颜色表达语义）', () => {
    render(<GradeBadge grade="verified" />)
    expect(screen.getByText('实证')).toBeInTheDocument()
  })

  it('六级分级都有对应文本', () => {
    const cases: Array<[Parameters<typeof GradeBadge>[0]['grade'], string]> = [
      ['verified', '实证'], ['consensus', '共识'], ['contested', '争议'],
      ['speculative', '推测'], ['legend', '传说'], ['fiction', '虚构'],
    ]
    for (const [grade, label] of cases) {
      const { unmount } = render(<GradeBadge grade={grade} />)
      expect(screen.getByText(label)).toBeInTheDocument()
      unmount()
    }
  })

  it('图标形状随分级变化，且对屏幕阅读器隐藏（语义由文本承担）', () => {
    const { container } = render(<GradeBadge grade="contested" />)
    const svg = container.querySelector('svg')
    expect(svg).toBeTruthy()
    expect(svg?.getAttribute('aria-hidden')).toBe('true')
    // 争议为空心方：stroke 而非 fill
    expect(svg?.getAttribute('fill')).toBe('none')
  })
})

function card(over: Partial<DrawnCard> = {}): DrawnCard {
  return {
    cardNo: 42, cardNoLabel: 'NO. 042', drawSeq: 1, drawnAt: '2026-12-04T08:14:02+08:00',
    grade: 'verified', gradeLabel: '实证', discipline: '认知科学',
    title: '为什么「心流」往往发生在任务难度略高于能力 4% 的时刻？',
    summary: '摘要', readingMinutes: 3, verifier: '知乎专业编辑部',
    verifiedAt: '2026-12-02', sourceCount: 2, isCollected: false,
    isWithdrawn: false, progressMaxPct: 0, completed: false,
    ...over,
  }
}

describe('DrawnCardsStrip', () => {
  it('按抽到的先后顺序渲染卡组', () => {
    const cards = [
      card({ cardNo: 42, cardNoLabel: 'NO. 042', drawSeq: 1, title: '第一张' }),
      card({ cardNo: 43, cardNoLabel: 'NO. 043', drawSeq: 2, title: '第二张' }),
    ]
    render(<DrawnCardsStrip cards={cards} onPick={() => {}} />)
    const items = screen.getAllByRole('button')
    expect(items).toHaveLength(2)
    expect(items[0]).toHaveTextContent('NO. 042')
    expect(items[1]).toHaveTextContent('NO. 043')
  })

  it('点击某张卡回调对应卡号（进入阅读页的入口）', async () => {
    const onPick = vi.fn()
    render(<DrawnCardsStrip cards={[card({ cardNo: 43 })]} onPick={onPick} />)
    await userEvent.click(screen.getByRole('button'))
    expect(onPick).toHaveBeenCalledWith(43, expect.anything())
  })

  it('compact 变体只展示单行标题（移动端一屏用）', () => {
    render(<DrawnCardsStrip compact cards={[card()]} onPick={() => {}} />)
    expect(screen.getByText('为什么「心流」往往发生在任务难度略高于能力 4% 的时刻？').className)
      .toMatch(/line-clamp-1/)
  })

  it('已读卡显示已读标记（口径 maxPct>=80，需-14）', () => {
    const cards = [card({ progressMaxPct: 100, completed: true })]
    render(<DrawnCardsStrip cards={cards} onPick={() => {}} />)
    expect(screen.getByLabelText('已读')).toBeInTheDocument()
  })

  it('未读完的卡不显示已读标记', () => {
    const cards = [card({ progressMaxPct: 40, completed: false })]
    render(<DrawnCardsStrip cards={cards} onPick={() => {}} />)
    expect(screen.queryByLabelText('已读')).not.toBeInTheDocument()
  })

  it('被撤稿的卡标注「已下架」但仍可点开', () => {
    const cards = [card({ isWithdrawn: true })]
    render(<DrawnCardsStrip cards={cards} onPick={() => {}} />)
    expect(screen.getByText('已下架')).toBeInTheDocument()
    expect(screen.getByRole('button')).toBeEnabled()
  })

  it('无卡时不渲染容器（避免空占位撑高页面）', () => {
    const { container } = render(<DrawnCardsStrip cards={[]} onPick={() => {}} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('卡组条可横向滚动且触达目标不小于 44px', () => {
    render(<DrawnCardsStrip cards={[card()]} onPick={() => {}} />)
    const btn = screen.getByRole('button')
    expect(btn.className).toMatch(/ec-strip-item/)
    // 尺寸由 CSS 保证，这里断言关键 class 存在，避免样式回退时静默失效
    expect(btn.className).toMatch(/min-h-/)
  })
})

import { Card3DScene, CardBack } from '../ExplorationCard'

/**
 * BUG-5 回归：卡背带 rotateY(180deg) + backface-visibility:hidden，
 * 父层必须同时带 .is-flipped 才能让背面转正；否则卡背 DOM 存在却被浏览器隐藏，
 * 表现为「空白卡面」。这是视觉还原度缺口里最大的一项。
 */
describe('Card3DScene 翻转状态', () => {
  it('未抽卡（showBack）时容器必须带 is-flipped', () => {
    const { container } = render(
      <Card3DScene flipping={false} showBack>
        <CardBack cardNoLabel="NO. ???" brandMark="ZHIHU · EXPLORE" />
      </Card3DScene>,
    )
    const scene = container.querySelector('.card-3d')
    expect(scene?.className).toMatch(/is-flipped/)
  })

  it('翻转中用 is-drawing，且不叠加 is-flipped（否则动画终点错位）', () => {
    const { container } = render(
      <Card3DScene flipping showBack>
        <CardBack cardNoLabel="NO. ???" brandMark="ZHIHU · EXPLORE" />
      </Card3DScene>,
    )
    const scene = container.querySelector('.card-3d')
    expect(scene?.className).toMatch(/is-drawing/)
    expect(scene?.className).not.toMatch(/is-flipped/)
  })

  it('已抽卡（showBack=false）时不带任何翻转类，正面朝外', () => {
    const { container } = render(
      <Card3DScene flipping={false} showBack={false}>
        <div data-testid="front" />
      </Card3DScene>,
    )
    const scene = container.querySelector('.card-3d')
    expect(scene?.className).not.toMatch(/is-flipped/)
    expect(scene?.className).not.toMatch(/is-drawing/)
  })

  it('卡背必须渲染交互稿的全部文字元素，且不泄露真实卡号', () => {
    render(<CardBack cardNoLabel="NO. ???" brandMark="ZHIHU · EXPLORE" />)
    expect(screen.getByText('NO. ???')).toBeInTheDocument()
    expect(screen.getByText('ZHIHU · EXPLORE')).toBeInTheDocument()
    expect(screen.getByText('知')).toBeInTheDocument()
    expect(screen.getByText('探索卡 · 今日牌堆')).toBeInTheDocument()
    expect(screen.getByText('轻触或点击下方按钮翻开')).toBeInTheDocument()
  })
})
