import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { GradeBadge } from '../GradeBadge'
import { getEditorialCoverGrade } from '../../lib/editorialEvidence'
import type { Grade } from '../../api/types'

describe('GradeBadge', () => {
  it('卡面只显示可操作色块，点开后呈现六种证据含义与当前分级', async () => {
    const { container } = render(<GradeBadge grade="consensus" />)
    expect(screen.queryByText('共识')).not.toBeInTheDocument()
    expect(container.querySelector('svg rect')).toBeTruthy()
    await userEvent.click(screen.getByRole('button', { name: '查看认知色块说明' }))
    expect(screen.getByRole('dialog', { name: '认知色块说明' })).toBeInTheDocument()
    for (const label of ['实证','共识','争议','推测','传说','虚构']) expect(screen.getByText(label)).toBeInTheDocument()
    expect(screen.getByText('共识').closest('li')).toHaveClass('is-current')
    expect(screen.getByText('多项来源基本一致的主流解释')).toBeInTheDocument()
  })
  it('Escape 只关闭说明窗并将焦点还给色块按钮', async () => {
    render(<GradeBadge grade="verified" />)
    const button = screen.getByRole('button', { name: '查看认知色块说明' })
    await userEvent.click(button)
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(button).toHaveFocus()
  })

  const guide: Array<[Grade, string]> = [
    ['verified', '#3478DB'], ['consensus', '#2DA76F'], ['contested', '#8657D2'],
    ['speculative', '#FFD04F'], ['legend', '#F87937'], ['fiction', '#F15A70'],
  ]
  it.each(guide)('证据等级 %s 只显示一个对应色块', (grade, color) => {
    const { container } = render(<GradeBadge grade={grade} />)
    const squares = container.querySelectorAll('button svg rect')
    expect(squares).toHaveLength(1)
    expect(squares[0]).toHaveAttribute('fill', grade === 'fiction' ? 'none' : color)
    if (grade === 'fiction') expect(squares[0]).toHaveAttribute('stroke', color)
  })

  it('混合证据的插画卡依主结论显示实证，兼容历史共识值', () => {
    expect(getEditorialCoverGrade('06', 'consensus')).toBe('verified')
    expect(getEditorialCoverGrade('09', 'consensus')).toBe('speculative')
    expect(getEditorialCoverGrade('12', 'verified')).toBe('legend')
    expect(getEditorialCoverGrade(undefined, 'consensus')).toBe('consensus')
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

  it('使用用户确认的统一看山卡背，且不泄露真实卡号', () => {
    const { container } = render(<CardBack cardNoLabel="NO. ???" brandMark="ZHIHU · EXPLORE" />)
    expect(screen.getByText('NO. ???')).toBeInTheDocument()
    expect(screen.getByText('ZHIHU · EXPLORE')).toBeInTheDocument()
    // 卡背用 640w 单档（约 264 CSS px @2x），与 .poker-card-back 的 CSS 背景共用 URL。
    expect(container.querySelector('img')).toHaveAttribute('src', '/illustrations/card-back-640.webp')
    expect(screen.getByText('探索卡 · 今日牌堆')).toBeInTheDocument()
    expect(screen.getByText('轻触或点击下方按钮翻开')).toBeInTheDocument()
  })
})

import { CardFace } from '../ExplorationCard'
import type { DrawnCard } from '../../api/types'

describe('CardFace 文字封面', () => {
  const card: DrawnCard = {
    cardNo: 116,
    cardNoLabel: 'NO. 116',
    drawSeq: 1,
    drawnAt: '2026-12-09T00:00:00+08:00',
    grade: 'consensus',
    gradeLabel: '共识',
    discipline: '生存物理',
    title: '深海鱼为什么不会被水压压扁？',
    summary: '关键是压力差，而不只是外界压力的绝对值。',
    readingMinutes: 2,
    verifier: '卡思',
    verifiedAt: '2026-12-09',
    sourceCount: 2,
    isCollected: false,
    isWithdrawn: false,
    progressMaxPct: 0,
    completed: false,
    editorial: {
      shortTitle: '深海之下，\n柔软的生存术',
      eyebrow: '卡思知识小刊 · 2026.12.09',
      cover: '',
      coverAlt: '',
      issue: '2026.12.09',
      imageNote: '本文为文字版，无插图。',
      hook: '三千米深处，连瓶子都被压瘪了。',
    },
  }

  it('无封面时渲染文字封面而不是卡背图', () => {
    const { container } = render(<CardFace card={card} />)
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('[data-cover-kind="text"]')).toBeTruthy()
    expect(screen.getByText('卡思知识小刊 · 2026.12.09')).toBeInTheDocument()
    expect(screen.getByText(/深海之下/)).toBeInTheDocument()
    expect(screen.getByText(/三千米深处/)).toBeInTheDocument()
  })
})
