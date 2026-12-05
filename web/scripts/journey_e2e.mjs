/**
 * 用户交互旅程端到端验证。
 *
 * 与 e2e_smoke.sh（接口层）的区别：这里走**真实浏览器 + 真实坐标点击**，
 * 验证用户实际能不能点到、点完页面对不对。
 * 用选择器点击会掩盖命中区缺陷（BUG-6 就是这样漏掉的：
 * `locator(...).click()` 自动滚动并点元素中心，而真人按坐标点会落进死区）。
 *
 * 用法：
 *   cd web && node scripts/journey_e2e.mjs http://127.0.0.1:8801
 */

const BASE = process.argv[2] ?? 'http://127.0.0.1:8801'

import { chromium } from 'playwright'

let pass = 0
let fail = 0
const ok = (m) => { pass++; console.log(`  \x1b[32m✓\x1b[0m ${m}`) }
const bad = (m) => { fail++; console.log(`  \x1b[31m✗\x1b[0m ${m}`) }
const eq = (label, got, want) =>
  got === want ? ok(`${label} = ${got}`) : bad(`${label}: 期望 ${want}，实际 ${got}`)

/** 按真实坐标点击元素中心（不用 locator.click，避免自动滚动掩盖命中问题） */
async function clickAtCenter(page, selector) {
  // 同一组件可能在移动端/桌面端各渲染一份，必须选当前可见的那个
  const handles = await page.$$(selector)
  let el = null
  for (const h of handles) {
    const b = await h.boundingBox()
    if (b && b.width > 0 && b.height > 0) { el = h; break }
  }
  if (!el) return { clicked: false, reason: handles.length ? '所有匹配元素均不可见' : '元素不存在' }
  const b = await el.boundingBox()
  if (!b) return { clicked: false, reason: '元素不可见（无 boundingBox）' }
  const x = Math.round(b.x + b.width / 2)
  const y = Math.round(b.y + b.height / 2)
  const vp = page.viewportSize()
  if (x < 0 || y < 0 || x > vp.width || y > vp.height) {
    return { clicked: false, reason: `中心点 (${x},${y}) 在视口外 ${vp.width}×${vp.height}` }
  }
  await page.mouse.click(x, y)
  return { clicked: true, x, y }
}

/** 扫描底栏，找出点击落空的横坐标（命中区死角） */
async function scanTabBarDeadZones(page) {
  return page.evaluate(() => {
    const nav = document.querySelector('nav[aria-label="主导航"]')
    if (!nav) return { error: 'TabBar 缺失' }
    const r = nav.getBoundingClientRect()
    const y = Math.round(r.top + r.height / 2)
    const dead = []
    const hitMap = {}
    for (let x = 1; x < innerWidth; x += 3) {
      const el = document.elementFromPoint(x, y)
      const link = el ? el.closest('a') : null
      if (!link) dead.push(x)
      else hitMap[link.getAttribute('href')] = (hitMap[link.getAttribute('href')] || 0) + 1
    }
    return {
      viewportW: innerWidth,
      navW: Math.round(r.width),
      hasVScrollbar: document.documentElement.scrollHeight > innerHeight,
      deadZones: dead,
      hitMap,
    }
  })
}

const run = async () => {
  const executablePath =
    process.env.BOX_AGENT_PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH ||
    process.env.BOX_AGENT_BROWSER_EXECUTABLE_PATH ||
    undefined
  const browser = await chromium.launch(executablePath ? { executablePath } : {})
  const ctx = await browser.newContext({ viewport: { width: 375, height: 812 } })
  const page = await ctx.newPage()

  let expectedForbidden = false
  const consoleErrors = []
  page.on('console', (m) => { if (m.type() === 'error') consoleErrors.push(m.text()) })

  console.log('\n【旅程 1】首次进入 → 游客预览')
  await page.goto(BASE, { waitUntil: 'load' })
  await page.waitForURL('**/welcome')
  ok('未登录自动落到 /welcome')
  await page.locator('button:has-text("先看看今日卡")').click()
  await page.waitForURL('**/today')
  await page.waitForTimeout(500)
  ok('游客入口可进入 /today')

  console.log('\n【旅程 2】底栏命中区（真实坐标扫描）')
  const scan = await scanTabBarDeadZones(page)
  console.log(`    视口 ${scan.viewportW}px，底栏 ${scan.navW}px，纵向滚动条=${scan.hasVScrollbar}`)
  scan.deadZones.length === 0
    ? ok('底栏无点击死区')
    : bad(`底栏存在死区，落空横坐标: ${scan.deadZones.join(',')}（共 ${scan.deadZones.length} 处）`)
  eq('底栏宽度等于视口宽度', scan.navW, scan.viewportW)
  eq('四个 tab 均有命中区', Object.keys(scan.hitMap || {}).length, 4)
  eq('今日页首屏无纵向滚动', scan.hasVScrollbar, false)
  const firstScreen = await page.evaluate(() => {
    const cta = [...document.querySelectorAll('button')].find((b) => /抽今日卡/.test(b.textContent || ''))
    const r = cta?.getBoundingClientRect()
    const removed = ['减弱动态', '跳过动画 / Skip', '牌堆待抽', '翻转中态', '今日落定']
      .filter((t) => document.body.innerText.includes(t))
    return { ctaBottom: r ? Math.round(r.bottom) : null, removed }
  })
  firstScreen.ctaBottom !== null && firstScreen.ctaBottom <= 812
    ? ok(`首屏抽卡按钮完整可见（bottom=${firstScreen.ctaBottom}）`)
    : bad(`首屏抽卡按钮不可见：${JSON.stringify(firstScreen)}`)
  firstScreen.removed.length === 0
    ? ok('红框控件（开关/跳过/状态条）已全部移除')
    : bad(`仍存在已移除控件：${firstScreen.removed.join('、')}`)

  console.log('\n【旅程 3】四个 tab 真实坐标点击 + 内容校验')
  const tabs = [
    { href: '/library', name: '卡片库', expectH1: '卡片库', minItems: 1 },
    { href: '/trajectory', name: '我的轨迹', expectH1: '我的轨迹', minItems: 0 },
    { href: '/me', name: '我的', expectH1: '我的', minItems: 0 },
    { href: '/today', name: '今日', expectH1: '今日探索卡', minItems: 0 },
  ]
  for (const t of tabs) {
    const res = await clickAtCenter(page, `nav[aria-label="主导航"] a[href="${t.href}"]`)
    if (!res.clicked) { bad(`${t.name}: 无法点击（${res.reason}）`); continue }
    try {
      await page.waitForURL(`**${t.href}`, { timeout: 4000 })
    } catch {
      bad(`${t.name}: 点击后未跳转到 ${t.href}（当前 ${new URL(page.url()).pathname}）`)
      continue
    }
    await page.waitForTimeout(400)
    const state = await page.evaluate(() => ({
      h1: document.querySelector('h1')?.textContent?.trim() ?? null,
      bodyLen: document.body.innerText.trim().length,
      items: document.querySelectorAll('li').length,
      activeTab: document.querySelector('nav[aria-label="主导航"] a[aria-current="page"]')
        ?.getAttribute('href') ?? null,
    }))
    state.h1 === t.expectH1
      ? ok(`${t.name}: 跳转成功，标题「${state.h1}」`)
      : bad(`${t.name}: 标题期望「${t.expectH1}」，实际「${state.h1}」`)
    state.bodyLen > 50
      ? ok(`${t.name}: 页面有内容（${state.bodyLen} 字符）`)
      : bad(`${t.name}: 页面内容过少（${state.bodyLen} 字符），疑似渲染失败`)
    state.activeTab === t.href
      ? ok(`${t.name}: 底栏激活态正确`)
      : bad(`${t.name}: 底栏激活态为 ${state.activeTab}，应为 ${t.href}`)
    if (t.minItems > 0) {
      state.items >= t.minItems
 ? ok(`${t.name}: 列表渲染 ${state.items} 项`)
        : bad(`${t.name}: 列表项 ${state.items} < 期望 ${t.minItems}`)
    }
  }

  console.log('\n【旅程 4】抽卡 → 卡组 → 阅读 → 投票 → 返回')
  await page.goto(`${BASE}/today`, { waitUntil: 'load' })
  await page.waitForSelector('[data-testid="card-back"]')
  const draw = await clickAtCenter(page, 'button:has-text("抽今日卡")')
  draw.clicked ? ok('抽卡按钮可按坐标点击') : bad(`抽卡按钮不可点：${draw.reason}`)
  await page.waitForSelector('[data-testid="card-face"]', { timeout: 5000 })
  // 抽卡演出固定 1.6s（见 lib/motion.ts 的 DRAW_TIMELINE）；卡组条在落定后才出现，
  // 因此不能按固定时长等待，必须等它真的挂上来。
  await page.waitForSelector('section[aria-label="今日卡组"] button', { timeout: 5000 })
  await page.waitForTimeout(200)
  ok('抽卡后卡面可见（卡背翻转正确）')

  const afterDraw = await page.evaluate(() => ({
    strip: document.querySelectorAll('section[aria-label="今日卡组"] button').length,
    cta: [...document.querySelectorAll('button')].find((b) => /再抽一张/.test(b.textContent || ''))?.textContent?.trim() ?? null,
    noScroll: document.documentElement.scrollHeight <= innerHeight + 1,
  }))
  afterDraw.strip >= 1 ? ok(`卡组条出现 ${afterDraw.strip} 张`) : bad('卡组条未出现')
  afterDraw.cta ? ok(`CTA 变为「${afterDraw.cta}」`) : bad('CTA 未切换为「再抽一张」')
  afterDraw.noScroll ? ok('抽卡后今日页仍无纵向滚动') : bad('抽卡后出现纵向滚动')

  // 从卡组条进阅读页
  const pick = await clickAtCenter(page, 'section[aria-label="今日卡组"] button')
  pick.clicked ? ok('卡组条可按坐标点击') : bad(`卡组条不可点：${pick.reason}`)
  await page.waitForURL('**/today/reading/**', { timeout: 5000 })
  ok('进入阅读页（卡号在路径上）')
  // 正文异步加载：必须等 h1 渲染完再断言，否则量到的是 loading 骨架
  await page.waitForSelector('[data-testid="reading-overlay"] article h1', { timeout: 6000 })
  await page.waitForTimeout(500)

  const reading = await page.evaluate(() => {
    const overlay = document.querySelector('[data-testid="reading-overlay"]')
    const todayBehind = [...document.querySelectorAll('h1')]
      .some((h) => h.textContent?.trim() === '今日探索卡')
    return {
      overlay: Boolean(overlay),
      todayBehind,
      h1: overlay?.querySelector('h1')?.textContent?.trim() ?? null,
      blocks: overlay?.querySelectorAll('article > div > *').length ?? 0,
      pollOptions: [...(overlay?.querySelectorAll('button') ?? [])].filter((b) => /能力/.test(b.textContent || '')).length,
      sources: overlay?.querySelectorAll('section li').length ?? 0,
    }
  })
  reading.overlay ? ok('阅读页以 Overlay 形式打开') : bad('阅读 Overlay 未出现')
  reading.todayBehind ? ok('Overlay 下今日页保持挂载（状态不丢）') : bad('今日页被卸载')
  reading.h1 ? ok(`正文标题：${reading.h1.slice(0, 20)}…`) : bad('正文标题缺失')
  reading.pollOptions === 3 ? ok('内嵌投票 3 个选项') : bad(`投票选项数 ${reading.pollOptions}，应为 3`)
  reading.sources >= 2 ? ok(`溯源 ${reading.sources} 条`) : bad(`溯源条目 ${reading.sources} < 2`)

  // 投票
  const vote = await clickAtCenter(page, 'button:has-text("高于当前能力约 4%")')
  vote.clicked ? ok('投票选项可按坐标点击') : bad(`投票选项不可点：${vote.reason}`)
  await page.waitForTimeout(600)
  const voted = await page.evaluate(() =>
    Boolean([...document.querySelectorAll('button')].find((b) => b.getAttribute('aria-pressed') === 'true')))
  voted ? ok('投票已记录（选项进入选中态）') : bad('投票后未见选中态')

  // 返回
  const back = await clickAtCenter(page, 'button:has-text("收起")')
  back.clicked ? ok('收起按钮可按坐标点击') : bad(`收起按钮不可点：${back.reason}`)
  await page.waitForTimeout(600)
  const backPath = new URL(page.url()).pathname
  backPath === '/today' ? ok('收起返回今日页') : bad(`收起后落在 ${backPath}，应为 /today`)
  await page.waitForTimeout(500)
  const preserved = await page.evaluate(() =>
    document.querySelectorAll('section[aria-label="今日卡组"] button').length)
  preserved >= 1 ? ok(`收起后今日页状态保留（卡组 ${preserved} 张）`) : bad('收起后今日页状态丢失')

  console.log('\n【旅程 5】历史卡入口（卡片库 → 正文）')
  await page.goto(`${BASE}/library`, { waitUntil: 'load' })
  await page.waitForSelector('li a')
  await page.locator('li a[href="/cards/39"]').scrollIntoViewIfNeeded()
  await page.waitForTimeout(300)
  const histClick = await clickAtCenter(page, 'li a[href="/cards/39"]')
  if (histClick.clicked) {
    await page.waitForURL('**/cards/39', { timeout: 5000 })
    await page.waitForSelector('[data-testid="reading-overlay"] article h1', { timeout: 6000 })
    const h1 = await page.evaluate(() =>
      document.querySelector('[data-testid="reading-overlay"] h1')?.textContent?.trim() ?? null)
    h1 ? ok(`历史卡可直接阅读：${h1.slice(0, 20)}…`) : bad('历史卡正文为空')
  } else {
    bad(`历史卡条目不可点：${histClick.reason}`)
  }

  console.log('\n【旅程 6】深链越权防护')
  // 以下请求故意越权，后端返回 403 是被断言的正确行为，不计入应用级错误
  expectedForbidden = true
  await page.goto(`${BASE}/today/reading/44`, { waitUntil: 'load' })
  await page.waitForTimeout(800)
  const locked = await page.evaluate(() => document.body.innerText.includes('这张卡还没抽到'))
  locked ? ok('未抽到的卡深链被拦截，且给出引导（非白屏）') : bad('未抽到的卡深链未拦截')

  console.log('\n【旅程 8】375×667 小屏一屏（进入 + 抽一张）')
  const ctx2 = await browser.newContext({ viewport: { width: 375, height: 667 } })
  const page2 = await ctx2.newPage()
  await page2.goto(BASE, { waitUntil: 'load' })
  await page2.locator('button:has-text("先看看今日卡")').click()
  await page2.waitForURL('**/today')
  await page2.waitForSelector('[data-testid="card-back"]')
  await page2.waitForTimeout(500)
  const smallEntry = await page2.evaluate(() => {
    const cta = [...document.querySelectorAll('button')].find((b) => /抽今日卡/.test(b.textContent || ''))
    const r = cta?.getBoundingClientRect()
    return {
      noScroll: document.documentElement.scrollHeight <= innerHeight + 1,
      ctaBottom: r ? Math.round(r.bottom) : null,
      innerH: innerHeight,
    }
  })
  smallEntry.noScroll ? ok('375×667 进入态无纵向滚动') : bad('375×667 进入态出现滚动')
  smallEntry.ctaBottom !== null && smallEntry.ctaBottom <= smallEntry.innerH
    ? ok(`375×667 抽卡按钮完整可见（bottom=${smallEntry.ctaBottom}）`)
    : bad(`375×667 抽卡按钮不可见：${JSON.stringify(smallEntry)}`)
  await page2.locator('button:has-text("抽今日卡")').click()
  await page2.waitForSelector('[data-testid="card-face"]', { timeout: 5000 })
  // 演出 1.6s 才落定，卡组条落定后才挂上来
  await page2.waitForSelector('section[aria-label="今日卡组"] button', { timeout: 6000 })
  const smallAfter = await page2.evaluate(() => {
    const cta = [...document.querySelectorAll('button')].find((b) => /再抽一张/.test(b.textContent || ''))
    const r = cta?.getBoundingClientRect()
    const face = document.querySelector('[data-testid="card-face"]')
    return {
      noScroll: document.documentElement.scrollHeight <= innerHeight + 1,
      ctaBottom: r ? Math.round(r.bottom) : null,
      innerH: innerHeight,
      cardFits: face ? face.scrollHeight <= face.clientHeight + 1 : false,
    }
  })
  smallAfter.noScroll ? ok('375×667 抽一张后仍无纵向滚动') : bad('375×667 抽一张后出现滚动')
  smallAfter.ctaBottom !== null && smallAfter.ctaBottom <= smallAfter.innerH
    ? ok('375×667 再抽按钮仍完整可见')
    : bad(`375×667 再抽按钮不可见：${JSON.stringify(smallAfter)}`)
  smallAfter.cardFits ? ok('小屏卡面内容未被裁切') : bad('小屏卡面内容溢出')
  await ctx2.close()

  console.log('\n【旅程 7】控制台错误')
  const appErrors = consoleErrors.filter((e) => {
    // 外部字体 CDN 在离线/受限网络下必然失败，与应用逻辑无关
    if (/fonts\.gstatic|fonts\.googleapis/.test(e)) return false
    if (/ERR_CONNECTION_CLOSED|ERR_NAME_NOT_RESOLVED|ERR_INTERNET_DISCONNECTED/.test(e)) return false
    // 旅程 6 故意触发的越权拦截：403 是被断言的正确行为，不是缺陷
    if (/403 \(Forbidden\)/.test(e) && expectedForbidden) return false
    return true
  })
  appErrors.length === 0
    ? ok('无应用级控制台错误')
    : bad(`应用级控制台错误 ${appErrors.length} 条：${appErrors.slice(0, 2).join(' | ')}`)
  const fontErrors = consoleErrors.length - appErrors.length
  if (fontErrors > 0) console.log(`    （另有 ${fontErrors} 条外部字体加载失败，离线环境预期内）`)

  await browser.close()
  console.log('\n================================')
  console.log(`用户旅程验证：通过 ${pass}，失败 ${fail}`)
  console.log('================================\n')
  process.exit(fail === 0 ? 0 : 1)
}

run().catch((e) => { console.error(e); process.exit(1) })
