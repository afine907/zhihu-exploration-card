import { chromium } from 'playwright'
import fs from 'node:fs/promises'
import path from 'node:path'
import assert from 'node:assert/strict'

const output = path.resolve(process.argv[2])
await fs.mkdir(output, { recursive: true })
const browser = await chromium.launch({ headless: true, ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {}) })
try {
  for (const [name, viewport] of [['桌面', { width: 1440, height: 1024 }], ['手机', { width: 390, height: 844 }]]) {
    const context = await browser.newContext({ viewport, baseURL: 'http://127.0.0.1:8788' })
    await context.request.post('/api/v1/auth/guest', { data: { deviceId: `card-preview-${name}-${Date.now()}` } })
    const page = await context.newPage()
    await page.goto('/today')
    await page.locator('.editorial-back-image').waitFor()
    await page.evaluate(() => document.fonts.ready)
    await page.waitForFunction(() => document.querySelector('.editorial-back-image')?.naturalWidth > 0)
    await page.waitForTimeout(400)
    if (name === '桌面') {
      const geometry = await page.evaluate(() => {
        const stage = document.querySelector('.today-card-stage > div').getBoundingClientRect()
        const title = document.querySelector('.today-editorial-title').getBoundingClientRect()
        const controls = document.querySelector('.app-user-control-group').getBoundingClientRect()
        const button = document.querySelector('.draw-glass-button').getBoundingClientRect()
        const rail = document.querySelector('.side-rail-nav').closest('aside').getBoundingClientRect()
        const nav = [...document.querySelectorAll('.side-rail-nav a')].map((e) => ({ height: e.getBoundingClientRect().height, label: e.querySelector('.rail-nav-label').getBoundingClientRect().width, icon: e.querySelector('svg').getBoundingClientRect().width }))
        const deckBottom = Math.max(stage.bottom, ...[...document.querySelectorAll('.deck-layer-left,.deck-layer-right')].map((e) => e.getBoundingClientRect().bottom))
        const note = document.querySelector('.today-draw-note').getBoundingClientRect()
        return { cardWidth: stage.width, topGap: stage.y - title.bottom, bottomGap: innerHeight - note.bottom, cardButtonGap: button.top - deckBottom, center: stage.x + stage.width / 2, contentCenter: (innerWidth + rail.width) / 2, buttonCenter: button.x + button.width / 2, buttonCenterY: button.y + button.height / 2, buttonHeight: button.height, buttonFont: getComputedStyle(document.querySelector('.draw-glass-button')).fontSize, buttonWidth: button.width, titleCenter: title.y + title.height / 2, controlCenter: controls.y + controls.height / 2, nav }
      })
      assert.ok(geometry.cardWidth >= 410, '桌面主卡放大')
      assert.ok(geometry.cardButtonGap >= 28, '牌堆上移，与按钮之间留出明显空隙')
      assert.ok(Math.abs(geometry.buttonCenterY - 845) < 3, '加高后按钮中心位置保持不变')
      assert.equal(geometry.buttonHeight, 64)
      assert.equal(geometry.buttonFont, '18px')
      assert.equal(await page.getByText('访客读者', { exact: true }).count(), 0)
      assert.ok(Math.abs(geometry.center - geometry.contentCenter) < 2 && Math.abs(geometry.buttonCenter - geometry.contentCenter) < 2, '卡面和按钮位于内容区中间')
      assert.ok(geometry.buttonWidth <= 325, '按钮保持原尺寸')
      assert.ok(Math.abs(geometry.titleCenter - geometry.controlCenter) < 3, '账号与语言控件和标题对齐')
      assert.ok(geometry.nav.every((e) => e.height >= 72 && e.icon >= 32), '导航加高并放大图标')
      assert.ok(Math.abs(geometry.nav[0].label - geometry.nav[1].label) < 1, '两个导航文字区域等宽，文字统一靠右')
      assert.equal(await page.locator('.side-rail-nav .rail-nav-label').first().innerText(), '今日')
      assert.equal(await page.getByRole('heading', { name: '抽卡提示', exact: true }).count(), 0)
    }
    await page.screenshot({ path: path.join(output, `${name}_01_翻卡前.png`) })
    await page.locator('[data-testid="card-back"]').click()
    await page.getByRole('button', { name: /再抽一张/ }).waitFor()
    await page.waitForFunction(() => {
      const button = [...document.querySelectorAll('button')].find((e) => e.textContent?.includes('再抽一张'))
      return button && !button.disabled && document.querySelector('.editorial-face-image img')?.naturalWidth > 0
    })
    await page.evaluate(() => document.fonts.ready)
    await page.waitForTimeout(1200) // 等翻面之后的 spring / 冲击余波落定，截图使用静止状态。
    await page.getByRole('dialog', { name: '轨迹提示' }).waitFor()
    await page.screenshot({ path: path.join(output, `${name}_03_轨迹提示.png`) })
    await page.getByRole('button', { name: '我知道了' }).click()
    const face = page.locator('.editorial-face')
    const balance = await face.evaluate((element) => {
      const r = element.getBoundingClientRect(), label = element.querySelector('.editorial-face-meta > span').getBoundingClientRect(), square = element.querySelector('.grade-dot svg rect').getBoundingClientRect()
      return Math.abs(label.left - r.left - (r.right - square.right))
    })
    assert.ok(balance < 2, '色块与卡号的左右边距对齐')
    assert.equal(await face.locator('[data-expand-indicator] circle').count(), 3)
    const alignment = await face.evaluate((element) => {
      const graphic = element.querySelector('[data-expand-indicator]').getBoundingClientRect(), label = element.querySelector('.editorial-face-open-hint > span').getBoundingClientRect()
      return { difference: Math.abs(graphic.x + graphic.width / 2 - label.x - label.width / 2), labelBelow: label.top > graphic.bottom - 6 }
    })
    assert.ok(alignment.difference < 1 && alignment.labelBelow, '展开文字居中位于箭头下方')
    assert.equal(await face.locator('.editorial-face-open-hint').evaluate((element) => getComputedStyle(element).borderTopWidth), '0px')
    assert.equal(await page.locator('.today-draw-note > span').count(), 2)
    assert.equal(await page.locator('.today-draw-note').evaluate((element) => getComputedStyle(element).opacity), '0.6')
    await page.waitForFunction(() => Number(getComputedStyle(document.querySelector('[data-expand-indicator]')).opacity) > .75)
    await page.screenshot({ path: path.join(output, `${name}_02_翻卡后.png`) })
    await page.locator('.editorial-face').screenshot({ path: path.join(output, `${name}_卡面细节.png`) })
    if (name === '桌面') {
      for (const [width, height] of [[1280, 768], [1440, 900], [1920, 1080]]) {
        await page.setViewportSize({ width, height })
        await page.waitForTimeout(100)
        const space = await page.evaluate(() => {
          const title = document.querySelector('.today-editorial-title').getBoundingClientRect()
          const card = document.querySelector('.today-card-stage > div').getBoundingClientRect()
          const note = document.querySelector('.today-draw-note').getBoundingClientRect()
          const button = document.querySelector('.draw-glass-button').getBoundingClientRect()
          return { top: card.y - title.bottom, bottom: innerHeight - note.bottom, cardButtonGap: button.top - card.bottom }
        })
        assert.ok(space.top >= 25 && space.bottom >= 20 && space.cardButtonGap >= 40, `${width}×${height}: 主卡与按钮有足够空隙且说明完整可见`)
      }
    }
    await context.close()
  }
  const html = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>翻卡前后 · 当前实现预览</title><style>
    *{box-sizing:border-box}body{margin:0;background:#f5f7fa;color:#18232e;font-family:'Microsoft YaHei','PingFang SC',sans-serif}main{max-width:1440px;margin:auto;padding:36px}header{display:flex;align-items:baseline;justify-content:space-between;margin-bottom:24px}h1{font-size:28px;margin:0}header p{font-size:14px;color:#8590a6;margin:0}.grid{display:grid;grid-template-columns:1fr 1fr;gap:24px}figure{margin:0;background:white;border:1px solid #e1e6ee;border-radius:10px;overflow:hidden}figcaption{padding:16px 20px;border-bottom:1px solid #e1e6ee;font-size:16px;font-weight:600}img{display:block;width:100%;height:auto}.phones{display:grid;grid-template-columns:390px 390px;justify-content:center;gap:36px;margin-top:48px}.note{font-size:13px;line-height:1.8;color:#8590a6;margin-top:24px}@media(max-width:800px){main{padding:20px}.grid,.phones{grid-template-columns:minmax(0,1fr)}header{display:block}header p{margin-top:12px}}
    </style><main><header><h1>翻卡前后 · 当前实现</h1><p>同一张「深海鱼」 · 真实运行截图</p></header><div class="grid"><figure><figcaption>01　翻卡前：统一看山卡背</figcaption><img src="桌面_01_翻卡前.png" alt="桌面翻卡前"></figure><figure><figcaption>02　翻卡后：封面与概括标题</figcaption><img src="桌面_02_翻卡后.png" alt="桌面翻卡后"></figure></div><div class="phones"><figure><figcaption>手机 · 翻卡前</figcaption><img src="手机_01_翻卡前.png" alt="手机翻卡前"></figure><figure><figcaption>手机 · 翻卡后</figcaption><img src="手机_02_翻卡后.png" alt="手机翻卡后"></figure></div><p class="note">截图来自本机当前实现，尚未合入主分支。翻开后轻触卡面进入详情；详情中的收藏与分享在右上角，漫画在手机端横滑，文末有延伸题和评论区。</p></main></html>`
  await fs.writeFile(path.join(output, '翻卡前后对照.html'), html)
  const board = await browser.newPage({ viewport: { width: 1440, height: 1024 }, deviceScaleFactor: 1 })
  await board.goto('file:///' + path.join(output, '翻卡前后对照.html').replaceAll('\\', '/'))
  await board.waitForFunction(() => [...document.images].every((img) => img.complete && img.naturalWidth))
  await board.screenshot({ path: path.join(output, '翻卡前后_桌面对照.png'), clip: { x: 0, y: 0, width: 1440, height: 668 } })
  await board.close()
  console.log('Saved desktop/mobile before and after previews, plus comparison page.')
} finally { await browser.close() }
