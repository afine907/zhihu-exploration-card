import { chromium } from 'playwright'
const exe = process.env.BOX_AGENT_PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH
const b = await chromium.launch(exe ? { executablePath: exe } : {})
const ctx = await b.newContext({ viewport: { width: 375, height: 812 } })
const p = await ctx.newPage()
const bad = []
p.on('response', (r) => { if (r.status() >= 400) bad.push({ status: r.status(), url: r.url(), method: r.request().method() }) })
await p.goto('http://127.0.0.1:8803/', { waitUntil: 'load' })
await p.locator('button:has-text("先看看今日卡")').click()
await p.waitForURL('**/today')
await p.waitForTimeout(1200)
await p.locator('button:has-text("抽今日卡")').click()
await p.waitForTimeout(1500)
console.log(JSON.stringify(bad, null, 1))
await b.close()
