/**
 * 桌面端（1440×1024）旅程验证。
 *
 * 移动端与桌面端是两套导航形态（底部 tab bar vs 左侧 240px rail），
 * 只测移动端会漏掉 rail 的点击与布局问题。视觉稿也是双端两份。
 */

import { chromium } from 'playwright'

const BASE = process.argv[2] ?? 'http://127.0.0.1:8805'

let pass = 0
let fail = 0
const ok = (m) => { pass++; console.log(`  \x1b[32m✓\x1b[0m ${m}`) }
const bad = (m) => { fail++; console.log(`  \x1b[31m✗\x1b[0m ${m}`) }
const eq = (l, got, want) => got === want ? ok(`${l} = ${got}`) : bad(`${l}: 期望 ${want}，实际 ${got}`)

async function clickAtCenter(page, selector) {
  const handles = await page.$$(selector)
  let el = null
  for (const h of handles) {
    const b = await h.boundingBox()
    if (b && b.width > 0 && b.height > 0) { el = h; break }
  }
  if (!el) return { clicked: false, reason: handles.length ? '元素不可见' : '元素不存在' }
  const b = await el.boundingBox()
  const x = Math.round(b.x + b.width / 2)
  const y = Math.round(b.y + b.height / 2)
  const vp = page.viewportSize()
  if (x < 0 || y < 0 || x > vp.width || y > vp.height) {
    return { clicked: false, reason: `中心 (${x},${y}) 越出视口 ${vp.width}×${vp.height}` }
  }
  await page.mouse.click(x, y)
  return { clicked: true }
}

const run = async () => {
  const executablePath =
    process.env.BOX_AGENT_PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH ||
    process.env.BOX_AGENT_BROWSER_EXECUTABLE_PATH || undefined
  const browser = await chromium.launch(executablePath ? { executablePath } : {})
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 1024 } })
  const page = await ctx.newPage()

  console.log('\n【桌面 1】双列布局与左 rail')
  await page.goto(BASE, { waitUntil: 'load' })
  await page.waitForSelector('button:has-text("先看看今日卡")')
  await page.locator('button:has-text("先看看今日卡")').click()
  await page.waitForURL('**/today')
  await page.waitForSelector('[data-testid="card-back"]')
  await page.waitForTimeout(500)

  const layout = await page.evaluate(() => {
    const rail = document.querySelector('aside[aria-label="主导航"]')
    const bottom = document.querySelector('nav[aria-label="主导航"]')
    const grid = document.querySelector('.lg\\:grid')
    const gradeLegend = [...document.querySelectorAll('h2')].find((h) => h.textContent?.includes('认知分级'))
    const r = rail?.getBoundingClientRect()
    return {
      railDisplay: rail ? getComputedStyle(rail).display : null,
      railWidth: r ? Math.round(r.width) : null,
      bottomDisplay: bottom ? getComputedStyle(bottom).display : null,
      hasTwoColGrid: Boolean(grid),
      hasGradeLegend: Boolean(gradeLegend),
    }
  })
  layout.railDisplay !== 'none' ? ok('左 rail 可见') : bad('左 rail 未显示')
  eq('rail 宽度', layout.railWidth, 240)
  layout.bottomDisplay === 'none' ? ok('桌面端无底部 tab bar') : bad('桌面端仍显示底部 tab bar')
  layout.hasTwoColGrid ? ok('双列栅格生效') : bad('未检测到双列栅格')
  layout.hasGradeLegend ? ok('右列渲染分级图例') : bad('分级图例缺失')

  console.log('\n【桌面 2】rail 四个 tab 真实坐标点击')
  for (const t of [
    { href: '/library', h1: '卡片库' },
    { href: '/trajectory', h1: '我的轨迹' },
    { href: '/me', h1: '我的' },
    { href: '/today', h1: '今日探索卡' },
  ]) {
    const res = await clickAtCenter(page, `aside[aria-label="主导航"] a[href="${t.href}"]`)
    if (!res.clicked) { bad(`${t.href}: ${res.reason}`); continue }
    try {
      await page.waitForURL(`**${t.href}`, { timeout: 4000 })
    } catch {
      bad(`${t.href}: 未跳转`); continue
    }
    await page.waitForTimeout(400)
    const h1 = await page.evaluate(() => document.querySelector('h1')?.textContent?.trim() ?? null)
    eq(`${t.href} 标题`, h1, t.h1)
  }

  console.log('\n【桌面 3】抽卡与卡组条（桌面端点）')
  await page.goto(`${BASE}/today`, { waitUntil: 'load' })
  await page.waitForSelector('[data-testid="card-back"]')
  await page.waitForTimeout(400)
  const d = await clickAtCenter(page, 'button:has-text("抽今日卡")')
  if (!d.clicked) bad(`抽卡不可点：${d.reason}`)
  else {
    await page.waitForSelector('[data-testid="card-face"]', { timeout: 6000 })
    // 抽卡演出 1.6s，卡组条在落定后才出现；桌面端只认右列 aside 里那份
    // （移动端的紧凑卡组条在桌面是 display:none，会先于可见元素被匹配到）
    await page.waitForSelector('aside section[aria-label="今日卡组"]', { state: 'visible', timeout: 6000 })
    ok('桌面端抽卡成功，卡面可见')
  }
  const stripInfo = await page.evaluate(() => {
    const secs = [...document.querySelectorAll('section[aria-label="今日卡组"]')]
    const visible = secs.filter((s) => {
      const b = s.getBoundingClientRect()
      return b.width > 0 && b.height > 0
    })
    return { total: secs.length, visible: visible.length, inViewport: visible.every((s) => s.getBoundingClientRect().top < innerHeight) }
  })
  eq('卡组条可见副本数', stripInfo.visible, 1)
  stripInfo.inViewport ? ok('桌面端卡组条在首屏内') : bad('桌面端卡组条超出视口')

  console.log('\n【桌面 4】阅读页正文与 aside')
  const open = await clickAtCenter(page, 'section[aria-label="今日卡组"] button')
  if (open.clicked) {
    await page.waitForURL('**/today/reading/**', { timeout: 5000 })
    await page.waitForSelector('[data-testid="reading-overlay"] article h1', { timeout: 6000 })
    await page.waitForTimeout(500)
    const reading = await page.evaluate(() => {
      const overlay = document.querySelector('[data-testid="reading-overlay"]')
      return {
        h1: overlay?.querySelector('article h1')?.textContent?.trim() ?? null,
        blocks: overlay?.querySelectorAll('article p').length ?? 0,
        poll: [...(overlay?.querySelectorAll('button') ?? [])].filter((b) => /能力/.test(b.textContent || '')).length,
      }
    })
    reading.h1 ? ok(`阅读页标题：${reading.h1.slice(0, 18)}…`) : bad('桌面端阅读页标题缺失')
    reading.blocks >= 4 ? ok(`正文段落 ${reading.blocks} 个`) : bad(`正文段落仅 ${reading.blocks} 个`)
    eq('投票选项数', reading.poll, 3)
  } else bad(`卡组条不可点：${open.reason}`)

  await browser.close()
  console.log('\n================================')
  console.log(`桌面端旅程验证：通过 ${pass}，失败 ${fail}`)
  console.log('================================\n')
  process.exit(fail === 0 ? 0 : 1)
}

run().catch((e) => { console.error(e); process.exit(1) })
