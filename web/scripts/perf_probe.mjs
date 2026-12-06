/**
 * 前端性能探针：用 Playwright + CDP 在固定设备/网络条件下采集首屏与交互指标。
 *
 * 为什么不用 Lighthouse：Lighthouse 的分数模型会随版本漂移，A/B 只需要同一套
 * 采集口径下的相对改善。这里直接读 Performance API 与 CDP：
 *   - CPU 4× 节流 + Fast 3G（150ms RTT / 1.6Mbps）模拟中低端手机
 *   - FCP / LCP / TBT（长任务）/ CLS 全部取浏览器原始条目，不做加权打分
 *   - 资源按类型统计传输字节，用来解释「省下来的到底是多少 KB」
 *
 * 用法：
 *   cd web && node scripts/perf_probe.mjs <baseURL> <out.json> [label]
 *
 * 输出是一份 JSON，包含 firstScreen / readingScroll 两组指标，供 scripts/perf_ab.sh 汇总。
 */

import { chromium } from 'playwright'
import { writeFileSync, mkdirSync } from 'node:fs'
import { dirname, resolve } from 'node:path'

const BASE = (process.argv[2] ?? 'http://127.0.0.1:8791').replace(/\/$/, '')
const OUT = process.argv[3] ?? 'perf/out/probe.json'
const LABEL = process.argv[4] ?? 'run'

/** 初始化脚本：在页面早期装好观察者，避免错过首次绘制与首批长任务 */
const initScript = () => {
  const perf = {
    lcp: 0,
    lcpElement: '',
    cls: 0,
    longTasks: [],
    shifts: [],
  }
  window.__perf = perf
  try {
    new PerformanceObserver((list) => {
      for (const e of list.getEntries()) {
        perf.lcp = e.startTime
        perf.lcpElement = e.element ? (e.element.tagName || '') + (e.element.className ? '.' + String(e.element.className).split(' ')[0] : '') : ''
      }
    }).observe({ type: 'largest-contentful-paint', buffered: true })
  } catch { /* 老浏览器忽略 */ }
  try {
    new PerformanceObserver((list) => {
      for (const e of list.getEntries()) {
        if (!e.hadRecentInput) perf.cls += e.value
      }
    }).observe({ type: 'layout-shift', buffered: true })
  } catch { /* ignore */ }
  try {
    new PerformanceObserver((list) => {
      for (const e of list.getEntries()) {
        perf.longTasks.push({ start: e.startTime, duration: e.duration })
      }
    }).observe({ type: 'longtask', buffered: true })
  } catch { /* ignore */ }
}

const json = (v) => JSON.parse(JSON.stringify(v))

async function firstScreen(page, base) {
  // 1) 落地页 → 访客登录（与真实用户同一条路径：点「先看看今日卡」）
  // 注意：Fast 3G + 4× CPU 下首屏要几秒才渲染出按钮，等待必须给足。
  // 也不能「先等任一按钮再计数」：基线实现会在会话探测后整页重挂载，
  // 计数瞬间 DOM 处于空档，会误判为「已登录」而卡死。直接等访客按钮本身。
  await page.goto(base + '/', { waitUntil: 'domcontentloaded', timeout: 120000 })
  const guest = page.locator('button:has-text("先看看今日卡")').first()
  try {
    await guest.waitFor({ state: 'visible', timeout: 60000 })
    await guest.click()
  } catch {
    /* 已登录场景没有访客按钮，直接继续 */
  }
  await page.waitForSelector('button:has-text("抽今日卡"), button:has-text("再抽一张")', { timeout: 90000 })

  // 等首屏网络静下来再取数（不依赖 Lighthouse 的 TTI 估算）。
  // 2s 的稳定窗口：卡面/卡背图片是懒加载的，太早取数会让两侧落在
  // 「图已解出来」和「图还没请求」两个不同状态上，可比性会被破坏。
  await page.waitForLoadState('networkidle').catch(() => {})
  await page.waitForTimeout(2000)

  const metrics = await page.evaluate(() => {
    const nav = performance.getEntriesByType('navigation')[0] || {}
    const res = performance.getEntriesByType('resource')
    const byType = {}
    let total = 0
    for (const r of res) {
      const bytes = r.transferSize || 0
      total += bytes
      const type = r.initiatorType || 'other'
      byType[type] = (byType[type] || 0) + bytes
      const name = r.name.split('?')[0]
      const ext = name.slice(name.lastIndexOf('.'))
      const byExt = (byType.__ext ||= {})
      byExt[ext] = (byExt[ext] || 0) + bytes
    }
    const paints = {}
    for (const p of performance.getEntriesByType('paint')) paints[p.name] = p.startTime
    const perf = window.__perf || { longTasks: [], cls: 0, lcp: 0 }
    const blocking = perf.longTasks.reduce((sum, t) => sum + Math.max(0, t.duration - 50), 0)
    return {
      fcp: paints['first-contentful-paint'] ?? null,
      lcp: perf.lcp || null,
      lcpElement: perf.lcpElement || null,
      cls: perf.cls,
      tbt: blocking,
      longTaskCount: perf.longTasks.length,
      ttfb: nav.responseStart ?? null,
      domContentLoaded: nav.domContentLoadedEventEnd ?? null,
      loadEvent: nav.loadEventEnd ?? null,
      requestCount: res.length,
      transferBytes: total,
      bytesByType: byType,
      jsHeapUsed: performance.memory ? performance.memory.usedJSHeapSize : null,
      resourceCount: res.length,
    }
  })

  // 2) 抽卡交互：只量接口耗时（演出固定 1.6s，不属性能问题）
  let drawApiMs = null
  try {
    const cta = page.locator('button:has-text("抽今日卡"), button:has-text("再抽一张")').first()
    const left = await cta.count()
    if (left) {
      const started = Date.now()
      const [resp] = await Promise.all([
        page.waitForResponse((r) => r.url().includes('/api/v1/today/draw'), { timeout: 20000 }),
        cta.click(),
      ])
      drawApiMs = Date.now() - started
      if (!resp.ok()) drawApiMs = null
      await page.waitForTimeout(2200) // 等抽卡演出走完，再进阅读页
    }
  } catch { /* 池空/无按钮时跳过 */ }

  return metrics
}

async function readingScroll(page, base) {
  // 从接口拿一张已抽到的卡（避免依赖 DOM 里的卡号解析）
  const cardNo = await page.evaluate(async () => {
    const r = await fetch('/api/v1/today', { headers: { Accept: 'application/json' } })
    if (!r.ok) return null
    const j = await r.json()
    const list = j?.data?.drawnCards || []
    return list.length ? list[list.length - 1].cardNo : null
  })
  if (!cardNo) return null

  await page.goto(`${base}/today/reading/${cardNo}`, { waitUntil: 'domcontentloaded', timeout: 60000 })
  await page.waitForTimeout(1200)
  await page.evaluate(() => { if (window.__perf) window.__perf.longTasks = [] })

  // 3 秒连续滚动：真人用滚轮，能触发同样的滚动监听与合成路径
  const started = Date.now()
  for (let i = 0; i < 30; i++) {
    await page.mouse.wheel(0, 320)
    await page.waitForTimeout(100)
  }
  const elapsed = Date.now() - started

  return page.evaluate((ms) => {
    const perf = window.__perf || { longTasks: [], cls: 0 }
    const blocking = perf.longTasks.reduce((sum, t) => sum + Math.max(0, t.duration - 50), 0)
    return {
      scrollMs: ms,
      longTaskCount: perf.longTasks.length,
      maxLongTaskMs: perf.longTasks.reduce((m, t) => Math.max(m, t.duration), 0),
      tbt: blocking,
      cls: perf.cls,
    }
  }, elapsed)
}

async function main() {
  // 本机缓存的 chromium 版本与 playwright 1.49 期望的不一致，
  // 优先用系统安装的 Chrome（渠道 chrome），失败再回退到自带 chromium。
  const browser = await chromium
    .launch({ channel: process.env.PERF_BROWSER_CHANNEL || 'chrome' })
    .catch(() => chromium.launch())
  const context = await browser.newContext({
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    isMobile: true,
    hasTouch: true,
    userAgent:
      'Mozilla/5.0 (Linux; Android 12; Pixel 5) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Mobile Safari/537.36',
  })
  await context.addInitScript(initScript)

  const page = await context.newPage()
  const cdp = await context.newCDPSession(page)
  await cdp.send('Network.enable')
  await cdp.send('Network.emulateNetworkConditions', {
    offline: false,
    latency: 150,
    downloadThroughput: (1.6 * 1024 * 1024) / 8,
    uploadThroughput: (750 * 1024) / 8,
  })
  await cdp.send('Emulation.setCPUThrottlingRate', { rate: 4 })

  let first = null
  let scroll = null
  try {
    first = await firstScreen(page, BASE)
  } catch (err) {
    console.error('perf_probe: 首屏采集失败:', err.message)
  }
  try {
    scroll = await readingScroll(page, BASE)
  } catch (err) {
    console.error('perf_probe: 滚动采集失败:', err.message)
  }

  const out = {
    label: LABEL,
    base: BASE,
    capturedAt: new Date().toISOString(),
    profile: { cpuThrottle: 4, network: 'Fast3G', viewport: '390x844@2x' },
    firstScreen: first,
    readingScroll: scroll,
  }

  await browser.close()
  mkdirSync(dirname(resolve(OUT)), { recursive: true })
  writeFileSync(resolve(OUT), JSON.stringify(json(out), null, 2))
  console.log(
    `perf_probe[${LABEL}]: lcp=${first?.lcp?.toFixed?.(0) ?? '-'}ms tbt=${first?.tbt?.toFixed?.(0) ?? '-'}ms ` +
      `bytes=${first?.transferBytes ?? '-'} → ${OUT}`,
  )
}

main().catch((err) => {
  console.error('perf_probe failed:', err)
  process.exit(1)
})
