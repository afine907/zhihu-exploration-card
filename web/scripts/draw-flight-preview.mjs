import { chromium } from 'playwright'
import assert from 'node:assert/strict'
import fs from 'node:fs/promises'
import path from 'node:path'
const output = path.resolve(process.argv[2] ?? 'test-artifacts/card-flight')
await fs.mkdir(output, { recursive: true })
const browser = await chromium.launch({ headless: true, ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {}) })
const checks = []
async function setup(name, viewport, reducedMotion = 'no-preference', record = false, preDraw = true) {
  const context = await browser.newContext({ viewport, baseURL: 'http://127.0.0.1:8788', reducedMotion, ...(record ? { recordVideo: { dir: 'test-artifacts/video', size: viewport } } : {}) })
  await context.request.post('/api/v1/auth/guest', { data: { deviceId: `flight-${name}-${Date.now()}` } })
  if (preDraw) await context.request.post('/api/v1/today/draw', { data: { client: 'h5' }, headers: { 'Idempotency-Key': `flight-${name}-initial` } })
  const page = await context.newPage()
  await page.addInitScript(() => localStorage.setItem('exploration.hide-trail-hint', '1'))
  await page.goto('/today')
  await page.locator(preDraw ? '[data-testid="card-face"]' : '[data-testid="card-back"]').waitFor()
  await page.evaluate(() => document.fonts.ready)
  if (preDraw) await page.waitForFunction(() => document.querySelector('[data-testid="card-face"] img')?.naturalWidth > 0)
  return { context, page }
}
async function watchFlight(page) {
  await page.evaluate(() => {
    window.__flightFrames = []
    window.__landingColors = []
    const started = performance.now()
    function sample() {
      const landing = [...document.querySelectorAll('[data-trajectory-link]')].find((e) => e.getBoundingClientRect().width > 0)
      if (landing) window.__landingColors.push(getComputedStyle(landing).color)
      const flight = document.querySelector('[data-testid="card-flight"]')
      if (flight) {
        const rect = flight.getBoundingClientRect()
        const link = [...document.querySelectorAll('[data-trajectory-link]')].find((e) => e.getBoundingClientRect().width > 0)
        const target = link.querySelector('svg').getBoundingClientRect()
        window.__flightFrames.push({ card: Number(flight.dataset.cardNo), width: rect.width, x: rect.x + rect.width / 2, y: rect.y + rect.height / 2, tx: target.x + target.width / 2, ty: target.y + target.height / 2, color: getComputedStyle(link).color })
      }
      if (performance.now() - started < 1900) requestAnimationFrame(sample)
    }
    requestAnimationFrame(sample)
  })
}
function verifyFrames(frames, oldCard, name) {
  assert.ok(frames.length >= 8, `${name}: 存在持续滑动过程`)
  assert.ok(frames.every((f) => f.card === oldCard), `${name}: 飞出的是原卡`)
  const start = frames[0], last = frames.at(-1)
  assert.ok(last.width < start.width * .16, `${name}: 逐渐缩成缩略图`)
  assert.ok(Math.hypot(last.x - last.tx, last.y - last.ty) < 8, `${name}: 落到轨迹图标中心`)
  assert.ok(frames.some((f) => f.width > start.width * .08 && f.width < start.width * .45), `${name}: 快速缩成缩略卡`)
  assert.ok(new Set(frames.map((f) => `${Math.round(f.x)},${Math.round(f.y)}`)).size >= 4, `${name}: 缩略后有连续滑动过程`)
}
try {
  for (const [name, viewport] of [['desktop', { width: 1440, height: 1024 }], ['mobile', { width: 390, height: 844 }]]) {
    const { context, page } = await setup(name, viewport, 'no-preference', true)
    const errors = []
    page.on('pageerror', (e) => errors.push(e.message))
    let requests = 0
    page.on('request', (req) => { if (req.method() === 'POST' && req.url().endsWith('/today/draw')) requests++ })
    await page.waitForTimeout(800)
    await watchFlight(page)
    await page.getByRole('button', { name: /再抽一张/ }).evaluate((button) => { button.click(); button.click() })
    await page.getByTestId('card-flight').waitFor()
    await page.waitForTimeout(380)
    await page.screenshot({ path: path.join(output, `${name}-卡片收进轨迹.png`) })
    await page.waitForFunction(() => [...document.querySelectorAll('button')].some((e) => e.textContent?.includes('剩 18') && !e.disabled))
    verifyFrames(await page.evaluate(() => window.__flightFrames), 101, name)
    assert.ok(new Set(await page.evaluate(() => window.__landingColors)).size > 1, '抵达后轨迹变色回应')
    assert.equal(requests, 1, '连点只抽一次')
    assert.equal(await page.getByTestId('card-flight').count(), 0)
    await page.waitForTimeout(650)
    await watchFlight(page)
    await page.getByRole('button', { name: /再抽一张/ }).click()
    await page.getByTestId('card-flight').waitFor()
    await page.waitForFunction(() => [...document.querySelectorAll('button')].some((e) => e.textContent?.includes('剩 17') && !e.disabled))
    verifyFrames(await page.evaluate(() => window.__flightFrames), 102, `${name} 连抽`)
    assert.ok(new Set(await page.evaluate(() => window.__landingColors)).size > 1, '连抽抵达后轨迹变色回应')
    assert.equal(requests, 2)
    await page.waitForTimeout(900)
    await page.locator('[data-trajectory-link]:visible').click()
    await page.locator('.trajectory-card').first().waitFor()
    assert.equal(await page.locator('.trajectory-card').count(), 3, '三次抽卡只有三条轨迹')
    assert.deepEqual(errors, [])
    const video = page.video()
    await context.close()
    await video.saveAs(path.join(output, `${name}-再抽卡收进轨迹.webm`))
    checks.push(`${name}: 原卡逐步缩小、落点对齐、连点只发一张、连抽正常、轨迹无重复。`)
  }
  const interrupted = await setup('interrupt', { width: 1440, height: 1024 })
  await interrupted.page.getByRole('button', { name: /再抽一张/ }).click()
  await interrupted.page.getByTestId('card-flight').waitFor()
  await interrupted.page.setViewportSize({ width: 390, height: 844 })
  await interrupted.page.waitForFunction(() => !document.querySelector('[data-testid="card-flight"]'))
  await interrupted.page.waitForFunction(() => [...document.querySelectorAll('button')].some((e) => e.textContent?.includes('剩 18') && !e.disabled))
  await interrupted.page.getByRole('button', { name: /再抽一张/ }).click()
  await interrupted.page.getByTestId('card-flight').waitFor()
  await interrupted.page.waitForFunction(() => document.querySelector('[data-testid="card-face"] .editorial-face-meta')?.textContent.includes('103'))
  await interrupted.page.evaluate(() => document.querySelector('[data-testid="card-face"] .editorial-face-open').click())
  await interrupted.page.locator('#story-title').waitFor()
  assert.equal(await interrupted.page.getByTestId('card-flight').count(), 0, '打开阅读后取消飞行副本')
  await interrupted.context.close()
  const failed = await setup('failure', { width: 390, height: 844 })
  const keys = []
  failed.page.on('request', (req) => { if (req.method() === 'POST' && req.url().endsWith('/today/draw')) keys.push(req.headers()['idempotency-key']) })
  await failed.page.route('**/api/v1/today/draw', async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 180))
    await route.fulfill({ status: 503, contentType: 'application/json', body: JSON.stringify({ code: 50000, message: '测试暂时断网' }) })
  })
  await failed.page.getByRole('button', { name: /再抽一张/ }).click()
  await failed.page.getByRole('button', { name: '重试抽卡', exact: true }).waitFor()
  assert.equal(await failed.page.getByTestId('card-flight').count(), 0, '失败后取消飞行副本')
  assert.match(await failed.page.getByTestId('card-face').innerText(), /NO. 101/)
  await failed.page.unroute('**/api/v1/today/draw')
  await failed.page.getByRole('button', { name: '重试抽卡', exact: true }).click()
  await failed.page.waitForFunction(() => [...document.querySelectorAll('button')].some((e) => e.textContent?.includes('剩 18') && !e.disabled))
  assert.equal(keys[0], keys[1], '失败重试复用幂等键')
  await failed.context.close()
  const reduced = await setup('reduced', { width: 320, height: 812 }, 'reduce', false, false)
  await reduced.page.getByRole('button', { name: '抽今日卡', exact: true }).click()
  await reduced.page.getByRole('button', { name: /再抽一张/ }).waitFor()
  assert.equal(await reduced.page.getByTestId('card-flight').count(), 0, '首次没有旧卡飞出')
  await reduced.page.getByRole('button', { name: /再抽一张/ }).click()
  await reduced.page.waitForFunction(() => [...document.querySelectorAll('button')].some((e) => e.textContent?.includes('剩 18') && !e.disabled))
  assert.equal(await reduced.page.getByTestId('card-flight').count(), 0, '减弱动态时正常抽卡并静止')
  assert.equal(await reduced.page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), true)
  await reduced.context.close()
  checks.push('窗口切换取消残影、阅读打开取消副本、失败恢复原卡、重试幂等、首次无飞出、小屏减弱动态均正常。')
  await fs.writeFile(path.join(output, '验收结果.json'), JSON.stringify({ passed: true, checks }, null, 2))
  await fs.writeFile(path.join(output, '再抽卡动效预览.html'), `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>再抽卡 · 收进我的轨迹</title><style>body{margin:0;background:#f3f7fc;color:#17365a;font-family:system-ui,sans-serif;padding:28px}main{max-width:1440px;margin:auto}h1{font-size:24px}p{font-size:14px;color:#718096}video{display:block;width:100%;background:white;border-radius:16px;box-shadow:0 10px 40px #17365a18;margin:18px 0 36px}.phone{max-width:390px;margin:auto}</style><main><h1>再抽卡 · 原卡缩略后滑入我的轨迹</h1><p>以下为真实页面录屏：包含一次普通抽卡、一次连抽，最后核对轨迹中的卡片。</p><h2>Web 桌面端</h2><video controls autoplay muted loop playsinline src="desktop-再抽卡收进轨迹.webm"></video><h2>手机端</h2><video controls muted loop playsinline class="phone" src="mobile-再抽卡收进轨迹.webm"></video></main></html>`)
  console.log(checks.join('\n'))
} finally { await browser.close() }
