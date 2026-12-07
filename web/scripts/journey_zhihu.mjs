/**
 * 知乎登录后的浏览器旅程（真实数据，只读）。
 *
 * 与 journey_e2e.mjs 的区别：那份跑的是游客旅程；这里用一条**已登录会话**的
 * ec_sess Cookie 注入浏览器，验证用户真正看到的页面：
 *   /me/profile 资料卡 → 关注的人 → 「加载更多关注」翻页 → 创作列表。
 *
 * 用法：
 *   cd web && node scripts/journey_zhihu.mjs <BASE> <sessionId>
 *
 * 只读：不点登出、不抽卡、不写任何数据；翻页按钮点的是 GET 接口。
 */

import fs from 'node:fs'
import path from 'node:path'
import { chromium } from 'playwright'

const BASE = process.argv[2] ?? 'http://127.0.0.1:8805'
const SID = process.argv[3]
if (!SID) {
  console.error('缺少 sessionId（第二个参数）')
  process.exit(2)
}

let pass = 0
let fail = 0
const ok = (m) => { pass++; console.log(`  \x1b[32m✓\x1b[0m ${m}`) }
const bad = (m) => { fail++; console.log(`  \x1b[31m✗\x1b[0m ${m}`) }

const u = new URL(BASE)

// 本机可能只装了「另一版」Playwright 的 Chromium（版本号与本包要求不一致），
// 或只有系统 Edge；按 默认 → Edge → 已装 chromium 依次尝试，避免为了跑一次旅程去下载浏览器。
async function launchBrowser() {
  const attempts = [
    () => chromium.launch(),
    () => chromium.launch({ channel: 'msedge' }),
    () => chromium.launch({ executablePath: findInstalledChromium() }),
  ]
  let lastErr
  for (const attempt of attempts) {
    try {
      return await attempt()
    } catch (e) {
      lastErr = e
      if (!/Executable doesn't exist|is not found/i.test(e.message)) throw e
    }
  }
  throw lastErr
}

function findInstalledChromium() {
  const base = `${process.env.LOCALAPPDATA}\\ms-playwright`
  if (!fs.existsSync(base)) return undefined
  const dirs = fs.readdirSync(base).filter((d) => d.startsWith('chromium-')).sort().reverse()
  for (const d of dirs) {
    for (const rel of ['chrome-win64\\chrome.exe', 'chrome-win\\chrome.exe']) {
      const p = path.join(base, d, rel)
      if (fs.existsSync(p)) return p
    }
  }
  return undefined
}

const browser = await launchBrowser()
const ctx = await browser.newContext({ viewport: { width: 390, height: 844 } })
await ctx.addCookies([{
  name: 'ec_sess',
  value: SID,
  domain: u.hostname,
  path: '/',
  httpOnly: true,
  secure: u.protocol === 'https:',
  sameSite: 'Lax',
}])
const page = await ctx.newPage()

try {
  await page.goto(`${BASE}/me/profile`, { waitUntil: 'networkidle', timeout: 45000 })

  // 1) 已登录：不应出现「使用知乎账号登录」的游客 CTA
  const cta = await page.getByText('使用知乎账号登录', { exact: false }).count()
  cta === 0 ? ok('已登录态：没有出现知乎登录 CTA') : bad(`仍显示登录 CTA（${cta} 处）`)

  // 2) 资料卡：昵称与 UID 至少有一项
  const bodyText = await page.locator('body').innerText()
  const hasUid = /UID|知乎 ID|zhihu\.com\/people/i.test(bodyText)
  hasUid ? ok('资料卡渲染了知乎身份信息') : bad('资料卡没有知乎身份信息')

  // 3) 关注的人：首屏有列表项
  const followSection = page.locator('section[aria-label="关注的人"]')
  const followItems = followSection.locator('li')
  const before = await followItems.count()
  before > 0 ? ok(`关注列表首屏 ${before} 条`) : bad('关注列表为空')

  // 4) 加载更多关注：点一次，条数应增加（上游有下一页时）
  const moreBtn = page.getByRole('button', { name: /加载更多关注/ })
  if (await moreBtn.count()) {
    const firstBefore = (await followItems.first().innerText()).slice(0, 12)
    await moreBtn.click()
    await page.waitForTimeout(1500)
    const after = await followItems.count()
    after > before ? ok(`加载更多关注：${before} → ${after} 条`) : bad(`加载更多关注后条数未增加（${before} → ${after}）`)
    const firstAfter = (await followItems.first().innerText()).slice(0, 12)
    firstBefore === firstAfter ? ok('翻页不重置列表（首条仍是原来那位）') : bad('翻页后首条变了，列表可能被覆盖')
  } else {
    ok('关注列表没有下一页（无「加载更多关注」按钮），跳过翻页')
  }

  // 5) 创作区块存在
  const contentSection = page.locator('section[aria-label="创作"]')
  ;(await contentSection.count()) > 0 ? ok('创作区块已渲染') : bad('创作区块缺失')

  // 6) 首页右上角头像入口可点进用户页
  await page.goto(`${BASE}/today`, { waitUntil: 'networkidle', timeout: 45000 })
  const avatarLink = page.locator('a[href="/me/profile"]').first()
  if (await avatarLink.count()) {
    await avatarLink.click()
    await page.waitForURL(/\/me\/profile/, { timeout: 15000 })
    ok('点击右上角头像进入 /me/profile')
  } else {
    bad('首页找不到指向 /me/profile 的头像入口')
  }
} catch (e) {
  bad(`浏览器旅程异常：${e.message}`)
} finally {
  await browser.close()
}

console.log(`\n  通过 ${pass}，失败 ${fail}`)
process.exit(fail === 0 ? 0 : 1)
