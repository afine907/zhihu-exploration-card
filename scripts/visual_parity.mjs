/**
 * 视觉还原度回归：用同一套选择器分别量取「交互稿原件」与「实现」的几何与样式，逐项断言。
 *
 * 为什么这样做而不是截图肉眼比：
 *   目测无法稳定复现，也说不出差多少像素。几何量测给出的是可回归的数字，
 *   CI 里任何一次样式改动把卡台尺寸改坏都会立刻失败。
 *
 * 用法：
 *   # 1) 起交互稿静态服务（设计稿基准）
 *   python -m http.server 8899 --bind 127.0.0.1 \
 *     --directory stitch_zhihu_exploration_card_demo/stitch_zhihu_exploration_card_demo
 *   # 2) 起实现服务（后端托管前端产物）
 *   go run ./cmd/api -addr 127.0.0.1:8794 -web ../web/dist
 *   # 3) 跑比对
 *   node scripts/visual_parity.mjs http://127.0.0.1:8899 http://127.0.0.1:8794
 */

import { chromium } from 'playwright'

const REF = process.argv[2] ?? 'http://127.0.0.1:8899'
const IMPL = process.argv[3] ?? 'http://127.0.0.1:8794'

/** 容差：1px 以内算一致（浏览器子像素舍入） */
const TOL = 1

const measureRef = () => {
  const box = (el) => {
    if (!el) return null
    const r = el.getBoundingClientRect()
    const cs = getComputedStyle(el)
    return { w: Math.round(r.width), h: Math.round(r.height), radius: cs.borderRadius }
  }
  const back = document.querySelector('#mobile-card-back')
  const scene = document.querySelector('#mobile-card-3d')
  const cta = document.querySelector('#mobile-draw-cta')
  const chipRow = document.querySelector('.kf-btn')?.parentElement
  const skip = document.querySelector('#mobile-skip-btn')
  const panel = back?.querySelector('.w-\\[152px\\]')
  const badge = back?.querySelector('.rounded-full')
  const cardBox = box(scene)
  const ctaBox = box(cta)
  const sceneRect = scene?.getBoundingClientRect()
  const ctaRect = cta?.getBoundingClientRect()
  return {
    card: cardBox,
    panel: box(panel),
    badge: box(badge),
    badgeBorder: badge ? getComputedStyle(badge).borderColor : null,
    badgeBg: badge ? getComputedStyle(badge).backgroundColor : null,
    cta: ctaBox,
    gapCardToCta: sceneRect && ctaRect ? Math.round(ctaRect.top - sceneRect.bottom) : null,
    backTexts: back ? [...back.querySelectorAll('span')].map((s) => s.textContent.trim()) : [],
    surface: getComputedStyle(document.body).backgroundColor,
    navItems: document.querySelectorAll('nav a, nav button').length,
    chipRowH: chipRow ? Math.round(chipRow.getBoundingClientRect().height) : null,
    gapChipToCard: chipRow && scene
      ? Math.round(scene.getBoundingClientRect().top - chipRow.getBoundingClientRect().bottom) : null,
    backShadowLayers: back ? getComputedStyle(back).boxShadow.split(/,(?![^(]*\))/).length : null,
    skipVisible: skip ? getComputedStyle(skip).display !== 'none' : false,
  }
}

const measureImpl = () => {
  const box = (el) => {
    if (!el) return null
    const r = el.getBoundingClientRect()
    const cs = getComputedStyle(el)
    return { w: Math.round(r.width), h: Math.round(r.height), radius: cs.borderRadius }
  }
  const back = document.querySelector('[data-testid="card-back"]')
  const scene = document.querySelector('.card-3d')
  const chipRow = document.querySelector('ul[aria-label="抽卡状态"]')
  const skip = [...document.querySelectorAll('button')].find((b) => /跳过动画/.test(b.textContent || ''))
  const cta = [...document.querySelectorAll('button')].find((b) =>
    /抽今日卡|再抽一张|已抽完/.test(b.textContent || ''),
  )
  const panel = back?.querySelector('.rounded-md.border')
  const badge = back?.querySelector('.rounded-full')
  const sceneRect = scene?.getBoundingClientRect()
  const ctaRect = cta?.getBoundingClientRect()
  return {
    card: box(scene),
    panel: box(panel),
    badge: box(badge),
    badgeBorder: badge ? getComputedStyle(badge).borderColor : null,
    badgeBg: badge ? getComputedStyle(badge).backgroundColor : null,
    cta: box(cta),
    gapCardToCta: sceneRect && ctaRect ? Math.round(ctaRect.top - sceneRect.bottom) : null,
    backTexts: back ? [...back.querySelectorAll('span')].map((s) => s.textContent.trim()) : [],
    surface: getComputedStyle(document.body).backgroundColor,
    navItems: document.querySelectorAll('nav[aria-label="主导航"] a').length,
    chipRowH: chipRow ? Math.round(chipRow.getBoundingClientRect().height) : null,
    gapChipToCard: chipRow && scene
      ? Math.round(scene.getBoundingClientRect().top - chipRow.getBoundingClientRect().bottom) : null,
    backShadowLayers: back ? getComputedStyle(back).boxShadow.split(/,(?![^(]*\))/).length : null,
    skipVisible: Boolean(skip),
  }
}

let pass = 0
let fail = 0
const okLine = (m) => { pass++; console.log(`  \x1b[32m✓\x1b[0m ${m}`) }
const badLine = (m) => { fail++; console.log(`  \x1b[31m✗\x1b[0m ${m}`) }

function cmpNum(label, a, b, tol = TOL) {
  if (a == null || b == null) return badLine(`${label}: 取值失败 (稿=${a} 实现=${b})`)
  Math.abs(a - b) <= tol ? okLine(`${label} = ${b}（稿 ${a}）`)
    : badLine(`${label}: 稿 ${a}，实现 ${b}，差 ${Math.abs(a - b)}px`)
}

function cmpStr(label, a, b) {
  a === b ? okLine(`${label} = ${b}`) : badLine(`${label}: 稿 "${a}"，实现 "${b}"`)
}

const run = async () => {
  // 复用应用内置的受管 Chromium，不额外下载浏览器
  const executablePath =
    process.env.BOX_AGENT_PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH ||
    process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH ||
    process.env.BOX_AGENT_BROWSER_EXECUTABLE_PATH ||
    undefined
  const browser = await chromium.launch(executablePath ? { executablePath } : {})
  const ctx = await browser.newContext({ viewport: { width: 375, height: 812 } })

  // 设计稿基准
  const p1 = await ctx.newPage()
  await p1.goto(`${REF}/today_draw_mobile_375_812/code.html`, { waitUntil: 'domcontentloaded' })
  await p1.waitForSelector('#mobile-card-back')
  // CDN Tailwind 在受限网络下会拖慢 load 事件，改为等样式真正落到卡台上
  await p1.waitForFunction(() => {
    const el = document.querySelector('#mobile-card-back')
    return el != null && el.getBoundingClientRect().height > 200
  }, { timeout: 20000 })
  await p1.waitForTimeout(800)
  const ref = await p1.evaluate(measureRef)

  // 实现（走游客登录到今日页）
  const p2 = await ctx.newPage()
  await p2.goto(IMPL, { waitUntil: 'load' })
  await p2.locator('button:has-text("先看看今日卡")').click()
  await p2.waitForURL('**/today')
  await p2.waitForSelector('[data-testid="card-back"]')
  // 等页面入场/卡台 spring 动画完全落定，量测的是稳定布局而不是动画中间帧
  await p2.waitForTimeout(800)
  const impl = await p2.evaluate(measureImpl)

  console.log('\n=== 卡台几何 ===')
  cmpNum('卡台宽', ref.card?.w, impl.card?.w)
  cmpNum('卡台高', ref.card?.h, impl.card?.h)
  const r1 = ref.card ? +(ref.card.w / ref.card.h).toFixed(3) : null
  const r2 = impl.card ? +(impl.card.w / impl.card.h).toFixed(3) : null
  Math.abs((r1 ?? 0) - (r2 ?? 1)) <= 0.01
    ? okLine(`卡台宽高比 = ${r2}（稿 ${r1}）`)
    : badLine(`卡台宽高比: 稿 ${r1}，实现 ${r2}`)

  console.log('\n=== 卡背内部版式 ===')
  cmpNum('内嵌面板宽', ref.panel?.w, impl.panel?.w)
  cmpNum('内嵌面板高', ref.panel?.h, impl.panel?.h)
  cmpStr('内嵌面板圆角', ref.panel?.radius, impl.panel?.radius)
  cmpNum('徽章宽', ref.badge?.w, impl.badge?.w)
  cmpNum('徽章高', ref.badge?.h, impl.badge?.h)
  cmpStr('徽章圆角', ref.badge?.radius, impl.badge?.radius)
  cmpStr('徽章描边色', ref.badgeBorder, impl.badgeBorder)
  cmpStr('徽章背景（应透明）', ref.badgeBg, impl.badgeBg)

  console.log('\n=== 卡背文案（顺序敏感） ===')
  const refTexts = ref.backTexts.filter(Boolean)
  const implTexts = impl.backTexts.filter(Boolean)
  cmpNum('文案段数', refTexts.length, implTexts.length, 0)
  for (let i = 1; i < refTexts.length; i++) {
    // 跳过首段：稿为真实期号 NO. 042，实现刻意用 NO. ??? 防池内编号枚举
    cmpStr(`文案[${i}]`, refTexts[i], implTexts[i])
  }
  implTexts[0] === 'NO. ???'
    ? okLine('期号占位 NO. ???（刻意不泄露池内编号）')
    : badLine(`期号应为占位 NO. ???，实际 "${implTexts[0]}"`)

  console.log('\n=== 主按钮与节奏 ===')
  cmpNum('按钮宽', ref.cta?.w, impl.cta?.w, 2)
  cmpNum('按钮高', ref.cta?.h, impl.cta?.h)
  cmpStr('按钮圆角', ref.cta?.radius, impl.cta?.radius)
  // 状态条/跳过入口/卡底到按钮间距是产品明确要求移除或改为自适应布局的有意差异，
  // 不再与交互稿比对；卡台与卡背几何仍然必须逐像素一致。

  console.log('\n=== 质感 ===')
  cmpNum('卡背阴影层数', ref.backShadowLayers, impl.backShadowLayers, 0)

  console.log('\n=== 全局 ===')
  cmpStr('页面底色', ref.surface, impl.surface)
  cmpNum('导航项数', ref.navItems, impl.navItems, 0)

  await browser.close()

  console.log('\n================================')
  console.log(`视觉还原比对：通过 ${pass}，失败 ${fail}`)
  console.log('================================\n')
  process.exit(fail === 0 ? 0 : 1)
}

run().catch((e) => {
  console.error(e)
  process.exit(1)
})
