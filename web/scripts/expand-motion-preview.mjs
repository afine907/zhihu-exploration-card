import { chromium } from 'playwright'
import assert from 'node:assert/strict'
import fs from 'node:fs/promises'
import path from 'node:path'
const output = path.resolve(process.argv[2] ?? 'test-artifacts/motion')
await fs.mkdir(output, { recursive: true })
const browser = await chromium.launch({ headless: true, ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {}) })
async function drawnContext(options) {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, baseURL: 'http://127.0.0.1:8788', ...options })
  await context.request.post('/api/v1/auth/guest', { data: { deviceId: `motion-${Date.now()}-${options.reducedMotion}` } })
  assert.equal((await context.request.post('/api/v1/today/draw', { data: { client: 'h5' }, headers: { 'Idempotency-Key': `motion-${Date.now()}` } })).status(), 200)
  const page = await context.newPage()
  await page.goto('/today')
  await page.locator('[data-expand-indicator]').waitFor()
  await page.evaluate(() => document.fonts.ready)
  await page.waitForFunction(() => document.querySelector('.editorial-face-image img')?.naturalWidth > 0)
  return { context, page }
}
const y = (element) => { const transform = getComputedStyle(element).transform; return transform === 'none' ? 0 : new DOMMatrixReadOnly(transform).m42 }
try {
  const { context, page } = await drawnContext({ reducedMotion: 'no-preference', recordVideo: { dir: 'test-artifacts/video', size: { width: 390, height: 844 } } })
  const indicator = page.locator('[data-expand-indicator]')
  const samples = []
  for (let i = 0; i < 8; i++) { samples.push(await indicator.evaluate(y)); await page.waitForTimeout(450) }
  assert.ok(Math.max(...samples) - Math.min(...samples) > 4, '刷新后仍持续向下缓慢运动')
  await page.waitForTimeout(1400)
  await page.locator('.editorial-face-open-hint').click()
  await page.locator('#story-title').waitFor()
  await page.waitForTimeout(700)
  assert.ok(Math.abs(await indicator.evaluate(y)) < .1, '打开阅读后停止提示运动')
  await page.waitForTimeout(1300)
  await page.getByRole('button', { name: '收起返回今日探索卡' }).click()
  await page.locator('[data-testid="reading-overlay"]').waitFor({ state: 'detached' })
  const returned = await indicator.evaluate(y)
  await page.waitForTimeout(900)
  assert.notEqual(await indicator.evaluate(y), returned, '返回卡面后恢复提示')
  const video = page.video()
  await context.close()
  await video.saveAs(path.join(output, '展开阅读_实际动效.webm'))

  const reduced = await drawnContext({ reducedMotion: 'reduce' })
  const still = reduced.page.locator('[data-expand-indicator]')
  await reduced.page.waitForTimeout(200)
  const before = await still.evaluate(y)
  await reduced.page.waitForTimeout(800)
  assert.equal(await still.evaluate(y), before, '系统减弱动态时保留静态提示')
  await reduced.context.close()
  await fs.writeFile(path.join(output, '动效预览.html'), `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>展开阅读 · 实际动效</title><style>body{margin:0;background:#f4f7fb;color:#17365a;font-family:system-ui,sans-serif;text-align:center;padding:28px}h1{font-size:22px}p{font-size:13px;color:#718096}video{width:min(390px,100%);border-radius:16px;box-shadow:0 12px 48px #17365a22}</style><h1>展开阅读 · 实际页面录屏</h1><p>居中圆点与箭头缓慢下移 → 点击展开 → 返回后恢复</p><video controls autoplay loop muted playsinline src="展开阅读_实际动效.webm"></video></html>`)
  console.log('动效已录制：正常循环、打开暂停、返回恢复、系统减弱动态时静止，全部通过。')
} finally { await browser.close() }
