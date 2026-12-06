/**
 * 体积预算门禁：构建产物超过预算就直接失败，防止某次改动悄悄把首包堆大。
 *
 * 为什么盯「首屏 JS + 字体」而不是总体积：路由懒加载之后，阅读页/海报等 chunk
 * 只在需要时下载，把它们算进预算会让门禁失去意义。
 *
 * 注意：本脚本用 gzip 后的字节数，与线上 Nginx 的 gzip 口径一致；
 * 本地开发看到的未压缩体积不能直接对比。
 *
 * 用法：
 *   cd web && npm run build && node scripts/perf_gate.mjs
 */

import { readFileSync, readdirSync, statSync } from 'node:fs'
import { gzipSync } from 'node:zlib'
import { join, resolve } from 'node:path'

const DIST = resolve(process.argv[2] ?? 'dist')
const ROOT = resolve(DIST, '..')

/** 预算（gzip bytes）。改预算要同时改 docs/perf-report.md 里的结论。 */
const BUDGET = {
  // 首屏入口 + 首屏必需的 vendor（当前实测 ~111.6 KB）
  entryJsGzip: 130 * 1024,
  // 首屏 CSS（当前实测 ~11.8 KB）
  entryCssGzip: 24 * 1024,
  // index.html 里 preload 的字体总量（当前实测 ~45.9 KB）
  preloadFontBytes: 150 * 1024,
  // 首屏静态资源合计（入口 JS + CSS + 预加载字体）
  totalFirstScreenGzip: 170 * 1024,
}

const kb = (n) => `${(n / 1024).toFixed(1)} KB`
const gz = (file) => gzipSync(readFileSync(file), { level: 9 }).length

function assetSizes() {
  const dir = join(DIST, 'assets')
  const out = { js: [], css: [] }
  for (const name of readdirSync(dir)) {
    const file = join(dir, name)
    if (!statSync(file).isFile()) continue
    if (name.endsWith('.js')) out.js.push({ name, gzip: gz(file) })
    if (name.endsWith('.css')) out.css.push({ name, gzip: gz(file) })
  }
  return out
}

/** index.html 的 modulepreload 决定「哪些 js 算首屏」。 */
function preloadedScripts() {
  const html = readFileSync(join(DIST, 'index.html'), 'utf8')
  const links = [...html.matchAll(/<link[^>]+rel="modulepreload"[^>]*href="([^"]+)"/g)].map((m) => m[1])
  const entry = [...html.matchAll(/<script[^>]+src="([^"]+)"/g)].map((m) => m[1])
  return new Set([...links, ...entry].map((p) => p.replace(/^\//, '')))
}

function preloadedFonts() {
  const html = readFileSync(join(DIST, 'index.html'), 'utf8')
  const hrefs = [...html.matchAll(/<link[^>]+rel="preload"[^>]+href="([^"]+)"/g)].map((m) => m[1])
  let total = 0
  const files = []
  for (const href of hrefs) {
    if (!/\.(woff2?|ttf|otf)$/.test(href)) continue
    const file = join(DIST, href.replace(/^\//, ''))
    try {
      const size = statSync(file).size
      total += size
      files.push({ href, size })
    } catch {
      /* 预加载了不存在的文件时忽略，由构建/部署检查兜底 */
    }
  }
  return { total, files }
}

const fails = []
const rows = []

function check(label, actual, budget) {
  const ok = actual <= budget
  rows.push(`| ${label} | ${kb(actual)} | ${kb(budget)} | ${ok ? '✅' : '❌'} |`)
  if (!ok) fails.push(`${label}: ${kb(actual)} > 预算 ${kb(budget)}`)
}

const { js, css } = assetSizes()
const firstPaint = preloadedScripts()
const entryJs = js.filter((f) => firstPaint.has(`assets/${f.name}`))
const entryJsGzip = entryJs.reduce((s, f) => s + f.gzip, 0)
const entryCssGzip = css.reduce((s, f) => s + f.gzip, 0)
const fonts = preloadedFonts()

check('首屏 JS（gzip）', entryJsGzip, BUDGET.entryJsGzip)
check('首屏 CSS（gzip）', entryCssGzip, BUDGET.entryCssGzip)
check('preload 字体', fonts.total, BUDGET.preloadFontBytes)
check('首屏合计（gzip）', entryJsGzip + entryCssGzip + fonts.total, BUDGET.totalFirstScreenGzip)

console.log('| 项目 | 实测 | 预算 | 结果 |')
console.log('| --- | ---: | ---: | :---: |')
for (const row of rows) console.log(row)
console.log('')
console.log(`首屏 JS：${entryJs.map((f) => `${f.name} ${kb(f.gzip)}`).join(' + ') || '（无）'}`)
console.log(`preload 字体：${fonts.files.map((f) => `${f.href} ${kb(f.size)}`).join(' + ') || '（无）'}`)

if (fails.length) {
  console.error('\n体积预算未通过：')
  for (const f of fails) console.error(` - ${f}`)
  process.exit(1)
}
console.log('\n体积预算全部通过')
