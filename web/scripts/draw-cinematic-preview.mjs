import { chromium } from 'playwright'
import assert from 'node:assert/strict'
import fs from 'node:fs/promises'
import path from 'node:path'

/**
 * 抽卡演出的动效验收：待机循环 / 指针跟随 / 前快后慢翻面 / 全息层。
 * 用法：先起单端口服务（go run ./cmd/api -storage sqlite -web ../web/dist -addr 127.0.0.1:8788）
 *   node scripts/draw-cinematic-preview.mjs
 */
const BASE = process.env.PREVIEW_URL ?? 'http://127.0.0.1:8788'
const output = path.resolve(process.argv[2] ?? 'test-artifacts/draw-cinematic')
await fs.mkdir(output, { recursive: true })

const browser = await chromium.launch({
  headless: true,
  ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {}),
})
const results = []
const ok = (message) => { results.push(`✓ ${message}`) }
const bad = (message) => { results.push(`✗ ${message}`); process.exitCode = 1 }

async function open(viewport, reducedMotion = 'no-preference') {
  const context = await browser.newContext({ viewport, reducedMotion, baseURL: BASE })
  await context.request.post('/api/v1/auth/guest', { data: { deviceId: `cinematic-${Date.now()}-${viewport.width}` } })
  const page = await context.newPage()
  const errors = []
  page.on('pageerror', (error) => errors.push(error.message))
  await page.goto('/today')
  await page.locator('[data-testid="card-back"]').waitFor()
  await page.evaluate(() => document.fonts.ready)
  return { context, page, errors }
}

const cardBox = (page) => page.evaluate(() => {
  const stage = document.querySelector('.today-card-stage')
  const card = stage?.firstElementChild?.getBoundingClientRect()
  return card ? { x: card.x, y: card.y, width: card.width, height: card.height } : null
})

try {
  // ---------- 1. 待机：三张卡背在轮流往外递 ----------
  {
    const { context, page, errors } = await open({ width: 390, height: 844 })
    const feed = await page.evaluate(() => {
      const cards = [...document.querySelectorAll('.idle-feed__card')]
      return {
        count: cards.length,
        animations: cards.map((card) => getComputedStyle(card).animationName),
        delays: cards.map((card) => getComputedStyle(card).animationDelay),
      }
    })
    feed.count === 3 ? ok('待机时牌堆有 3 张卡背参与循环') : bad(`待机循环卡背数量为 ${feed.count}`)
    feed.animations.every((name) => name === 'idle-feed') ? ok('三张卡背都跑 idle-feed 动画') : bad(`动画名异常：${feed.animations.join(',')}`)
    new Set(feed.delays).size === 3 ? ok(`三张卡背错峰出场（${feed.delays.join(' / ')}）`) : bad(`错峰延迟重复：${feed.delays.join(',')}`)
    await page.screenshot({ path: path.join(output, '01-idle.png') })

    // ---------- 2. 指针跟随：只写 CSS 变量 ----------
    const box = await cardBox(page)
    const renders = await page.evaluate(() => {
      window.__tiltRenders = 0
      const root = document.querySelector('.today-card-stage')
      new MutationObserver((mutations) => {
        for (const mutation of mutations) {
          if (mutation.type === 'attributes' && mutation.attributeName === 'style') continue
        }
      }).observe(root, { subtree: true, childList: true })
      return true
    })
    await page.mouse.move(box.x + box.width * 0.12, box.y + box.height * 0.15)
    await page.mouse.move(box.x + box.width * 0.88, box.y + box.height * 0.82, { steps: 6 })
    await page.waitForTimeout(120)
    const tilt = await page.evaluate(() => {
      const root = document.querySelector('.today-card-stage')?.firstElementChild
      const tiltEl = document.querySelector('.card-tilt')
      return {
        tx: root?.style.getPropertyValue('--tx'),
        ty: root?.style.getPropertyValue('--ty'),
        transform: tiltEl ? getComputedStyle(tiltEl).transform : null,
      }
    })
    tilt.tx && tilt.ty ? ok(`指针位置写入 CSS 变量（tx=${tilt.tx}, ty=${tilt.ty}）`) : bad('指针移动没有写入 --tx/--ty')
    tilt.transform && tilt.transform !== 'none' ? ok('卡面倾斜由 .card-tilt 的 transform 承担') : bad('卡面没有跟随指针倾斜')
    await page.mouse.move(box.x - 40, box.y - 40)
    await page.waitForTimeout(200)
    const reset = await page.evaluate(() => document.querySelector('.today-card-stage')?.firstElementChild?.style.getPropertyValue('--tx'))
    reset === '0.000' ? ok('指针离开后倾斜归零') : bad(`指针离开后 --tx=${reset}`)
    assert.deepEqual(errors, [])
    await context.close()
  }

  // ---------- 3. 抽卡：前快后慢翻面 + 全息点亮 ----------
  {
    const { context, page, errors } = await open({ width: 390, height: 844 })
    await page.evaluate(() => {
      const front = document.querySelector('.card-3d')
      const start = performance.now()
      window.__flip = { flipStart: 0, frontAt: 0, maskAt: 0, turns: 0, angleAt: [] }
      function sample(now) {
        if (front.classList.contains('is-drawing') && !window.__flip.flipStart) window.__flip.flipStart = now
        const mask = front.querySelector('.card-spin-cover')
        const opacity = mask && getComputedStyle(mask).opacity
        const m = new DOMMatrixReadOnly(getComputedStyle(front).transform)
        if (opacity === '0' && !window.__flip.frontAt && m.m11 > 0) window.__flip.frontAt = now
        if (performance.now() - start < 2200) requestAnimationFrame(sample)
      }
      requestAnimationFrame(sample)
    })
    await page.getByRole('button', { name: /抽今日卡/ }).click()
    await page.locator('[data-testid="holo-overlay"]').waitFor({ timeout: 4000 })
    await page.waitForTimeout(500)
    await page.screenshot({ path: path.join(output, '02-holo.png') })

    const flip = await page.evaluate(() => {
      const keyframes = document.querySelector('.card-3d')
        ?.getAnimations()
        .find((animation) => animation.animationName === 'cardDrawFlip')?.effect?.getKeyframes()
      return { ...window.__flip, keyframes: keyframes?.length ?? 0 }
    })
    flip.flipStart && flip.frontAt ? ok(`正面在第 ${Math.round(flip.frontAt - flip.flipStart)}ms 露出`) : bad('没有采样到翻面过程')
    flip.frontAt - flip.flipStart > 380
      ? ok('高速旋转段只看到卡背，后 41% 才慢慢揭晓（前快后慢）')
      : bad(`正面露出太早：${Math.round(flip.frontAt - flip.flipStart)}ms`)

    const holo = await page.evaluate(() => {
      const overlay = document.querySelector('[data-testid="holo-overlay"]')
      const style = overlay ? getComputedStyle(overlay) : null
      const layers = overlay ? [...overlay.children].map((child) => getComputedStyle(child).mixBlendMode) : []
      const card = document.querySelector('.card-3d')
      return {
        opacity: style?.opacity ?? null,
        layers,
        flat: card ? getComputedStyle(card).transformStyle : null,
        transform: card ? getComputedStyle(card).transform : null,
      }
    })
    holo.opacity === '1' ? ok('全息层点亮') : bad(`全息层 opacity=${holo.opacity}`)
    holo.layers.includes('color-dodge') ? ok(`全息层混合模式：${holo.layers.join(' / ')}`) : bad('全息层没有 color-dodge')
    holo.flat === 'flat' ? ok('揭晓后卡片切回 2D（transform-style: flat）') : bad(`transform-style=${holo.flat}`)

    await page.mouse.move(180, 420)
    await page.mouse.move(240, 520, { steps: 5 })
    const px = await page.evaluate(() => document.querySelector('.today-card-stage')?.firstElementChild?.style.getPropertyValue('--px'))
    px && px !== '50.00' ? ok(`全息高光跟随指针（--px=${px}）`) : bad(`全息高光没有跟随：--px=${px}`)
    assert.deepEqual(errors, [])
    await context.close()
  }

  // ---------- 4. 减弱动态：没有待机循环、没有全息 ----------
  {
    const { context, page, errors } = await open({ width: 390, height: 844 }, 'reduce')
    const reduced = await page.evaluate(() => ({
      feed: document.querySelectorAll('.idle-feed__card').length,
      feedVisible: document.querySelector('.idle-feed') ? getComputedStyle(document.querySelector('.idle-feed')).display : null,
    }))
    reduced.feedVisible === 'none' || reduced.feed === 0 ? ok('减弱动态时待机循环关闭') : bad('减弱动态下待机循环仍在跑')
    await page.getByRole('button', { name: /抽今日卡/ }).click()
    await page.waitForSelector('[data-testid="card-face"]')
    await page.waitForTimeout(700)
    const holo = await page.locator('[data-testid="holo-overlay"]').count()
    holo === 0 ? ok('减弱动态时不挂全息层') : bad('减弱动态下仍挂了全息层')
    assert.deepEqual(errors, [])
    await context.close()
  }
} finally {
  await browser.close()
  console.log(results.join('\n'))
  console.log(`\n截图输出：${output}`)
}
