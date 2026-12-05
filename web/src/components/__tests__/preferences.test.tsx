import { beforeEach, describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { LanguageProvider, LANGUAGE_KEY, useI18n } from '../../lib/i18n'
import { LanguageSwitch } from '../LanguageSwitch'
import { TrajectoryHint, TRAIL_HINT_KEY } from '../TrajectoryHint'

function Example() {
  const { t } = useI18n()
  return <><LanguageSwitch /><button>{t('抽今日卡')}</button><p>深海鱼为什么不会被压扁？</p></>
}
beforeEach(() => localStorage.clear())
describe('界面语言', () => {
  it('切换并记住界面语言，正文内容保持中文，按钮每次只出现一种语言', async () => {
    const view = render(<LanguageProvider><Example /></LanguageProvider>)
    await userEvent.click(screen.getByRole('button', { name: 'Switch to English' }))
    expect(screen.getByRole('button', { name: 'Draw a card' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '抽今日卡' })).not.toBeInTheDocument()
    expect(screen.getByText('深海鱼为什么不会被压扁？')).toBeInTheDocument()
    expect(document.documentElement.lang).toBe('en')
    expect(localStorage.getItem(LANGUAGE_KEY)).toBe('en')
    view.unmount()
    render(<LanguageProvider><Example /></LanguageProvider>)
    expect(screen.getByRole('button', { name: 'Draw a card' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '切换为中文' }))
    expect(screen.getByRole('button', { name: '抽今日卡' })).toBeInTheDocument()
  })
})
function Target() { return <a data-trajectory-link ref={(node) => { if (node) node.getBoundingClientRect = () => ({ x: 190, y: 700, top: 700, right: 380, bottom: 760, left: 190, width: 190, height: 60, toJSON() {} }) }}>我的轨迹</a> }
describe('轨迹引导', () => {
  it('勾选后点击我知道了会持久记住不再提示', async () => {
    const view = render(<><Target /><TrajectoryHint /></>)
    expect(screen.getByRole('dialog', { name: '轨迹提示' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('checkbox', { name: '下次不再出现' }))
    await userEvent.click(screen.getByRole('button', { name: '我知道了' }))
    expect(localStorage.getItem(TRAIL_HINT_KEY)).toBe('1')
    view.unmount()
    render(<><Target /><TrajectoryHint /></>)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })
  it('直接确认只关闭当前提示，下次仍可出现', async () => {
    const view = render(<><Target /><TrajectoryHint /></>)
    await userEvent.click(screen.getByRole('button', { name: '我知道了' }))
    expect(localStorage.getItem(TRAIL_HINT_KEY)).toBeNull()
    view.unmount()
    render(<><Target /><TrajectoryHint /></>)
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })
})
