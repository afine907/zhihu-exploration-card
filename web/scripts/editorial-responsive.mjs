import { chromium } from 'playwright'
import assert from 'node:assert/strict'
import fs from 'node:fs/promises'
import path from 'node:path'
const output = path.resolve(process.argv[2] ?? 'test-artifacts/responsive')
await fs.mkdir(output, { recursive: true })
const browser = await chromium.launch({ headless: true, ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {}) })
try {
  for (const width of [320, 375]) {
    const context = await browser.newContext({ viewport: { width, height: 812 }, baseURL: 'http://127.0.0.1:8788', reducedMotion: 'reduce' })
    await context.request.post('/api/v1/auth/guest', { data: { deviceId: `responsive-${width}-${Date.now()}` } })
    const page = await context.newPage()
    await page.goto('/today')
    await page.locator('.editorial-back-image').waitFor()
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), true, `${width}: 牌堆不能撑宽`)
    await page.getByRole('button', { name: 'Switch to English' }).click()
    await page.getByRole('button', { name: 'Draw a card', exact: true }).click()
    await page.getByRole('button', { name: 'Got it', exact: true }).waitFor()
    const tip = await page.getByRole('dialog', { name: 'Your trail' }).boundingBox()
    assert.ok(tip.x >= 0 && tip.x + tip.width <= width && tip.y >= 0, `${width}: 英文引导不出屏幕`)
    await page.getByRole('button', { name: 'Got it', exact: true }).click()
    await page.locator('.editorial-face-open').click()
    await page.getByRole('button', { name: 'Save to favourites', exact: true }).waitFor()
    assert.match(await page.locator('#story-title').innerText(), /深海之下/)
    const controls = await page.locator('.editorial-toolbar button').evaluateAll((els) => els.map((e) => { const r=e.getBoundingClientRect(); return {x:r.x,right:r.right} }))
    assert.ok(controls.every((r) => r.x >= 0 && r.right <= width), `${width}: 英文操作栏完整可点击`)
    assert.equal(await page.evaluate(() => document.querySelector('[data-testid="reading-overlay"]').scrollWidth <= innerWidth + 1), true)
    await page.screenshot({ path: path.join(output, `mobile-${width}-english-reader.png`) })
    await context.close()
  }
  console.log('320px / 375px: 牌堆无溢出、英文提示完整、阅读正文中文、右上角操作可点击。')
} finally { await browser.close() }
