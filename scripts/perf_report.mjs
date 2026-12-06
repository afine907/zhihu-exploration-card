/**
 * 把 A/B 的原始 JSON 汇总成一份可读报告。
 *
 * 输入：perf/out 下的 load-{a,b}-<轮>.json（loadgen）与 probe-{a,b}-<轮>.json（浏览器探针）
 * 输出：Markdown（默认 docs/perf-report.md）
 *
 * 统计口径：
 *  - 每轮取一个值，跨轮取中位数（中位数对 Windows 的调度抖动更稳）
 *  - 同时给出离散度 CV，CV > 15% 的指标会被标注「噪声偏大」
 *  - 只比较 A 与 B 的相对变化；绝对值受本机条件限制，不能当线上 SLA
 *
 * 用法：node scripts/perf_report.mjs [dir] [out]
 */

import { readdirSync, readFileSync, writeFileSync, mkdirSync } from 'node:fs'
import { join, dirname, resolve } from 'node:path'

const DIR = process.argv[2] ?? 'perf/out'
const OUT = process.argv[3] ?? 'docs/perf-report.md'

const read = (f) => JSON.parse(readFileSync(join(DIR, f), 'utf8'))

function median(xs) {
  const v = xs.filter((x) => typeof x === 'number' && Number.isFinite(x)).sort((a, b) => a - b)
  if (!v.length) return null
  const mid = Math.floor(v.length / 2)
  return v.length % 2 ? v[mid] : (v[mid - 1] + v[mid]) / 2
}

function cv(xs) {
  const v = xs.filter((x) => typeof x === 'number' && Number.isFinite(x))
  if (v.length < 2) return null
  const mean = v.reduce((a, b) => a + b, 0) / v.length
  if (mean === 0) return null
  const sd = Math.sqrt(v.reduce((a, b) => a + (b - mean) ** 2, 0) / (v.length - 1))
  return sd / mean
}

const files = readdirSync(DIR)
const rounds = (side) =>
  files
    .map((f) => new RegExp(`^(load|probe)-${side}-(\\d+)\\.json$`).exec(f))
    .filter(Boolean)
    .map((m) => ({ kind: m[1], file: m[0], round: Number(m[2]) }))
    .sort((a, b) => a.round - b.round)

function endpointSeries(side) {
  const out = {}
  for (const r of rounds(side).filter((x) => x.kind === 'load')) {
    const rep = read(r.file)
    for (const e of rep.endpoints) {
      out[e.endpoint] ??= { p50: [], p95: [], p99: [], count: [], errors: [] }
      out[e.endpoint].p50.push(e.p50Ms)
      out[e.endpoint].p95.push(e.p95Ms)
      out[e.endpoint].p99.push(e.p99Ms)
      out[e.endpoint].count.push(e.count)
      out[e.endpoint].errors.push(e.errors)
    }
  }
  return out
}

function probeSeries(side) {
  const acc = {}
  const push = (k, v) => {
    if (typeof v !== 'number' || !Number.isFinite(v)) return
    ;(acc[k] ??= []).push(v)
  }
  for (const r of rounds(side).filter((x) => x.kind === 'probe')) {
    const p = read(r.file)
    const f = p.firstScreen ?? {}
    push('fcp', f.fcp)
    push('lcp', f.lcp)
    push('tbt', f.tbt)
    push('cls', f.cls)
    push('transferBytes', f.transferBytes)
    push('requestCount', f.requestCount)
    push('jsHeapUsed', f.jsHeapUsed)
    push('drawApiMs', f.drawApiMs)
    push('fontBytes', f.bytesByType?.__ext?.['.woff2'])
    push('jsBytes', f.bytesByType?.script)
    push('imgBytes', f.bytesByType?.img)
    const s = p.readingScroll
    if (s) {
      push('scrollTbt', s.tbt)
      push('scrollLongTasks', s.longTaskCount)
      push('scrollMaxLongTask', s.maxLongTaskMs)
    }
  }
  return acc
}

const fmt = (v, digits = 1) =>
  v === null || v === undefined ? '—' : (Math.round(v * 10 ** digits) / 10 ** digits).toLocaleString('en-US', { maximumFractionDigits: digits })

const pct = (a, b) => {
  if (typeof a !== 'number' || !Number.isFinite(a) || a === 0) return '—'
  if (typeof b !== 'number' || !Number.isFinite(b)) return '—'
  const d = ((b - a) / a) * 100
  const sign = d > 0 ? '+' : ''
  return `${sign}${d.toFixed(1)}%`
}

const noise = (xs) => {
  const c = cv(xs)
  return c !== null && c > 0.15 ? ' ⚠️' : ''
}

function buildReport() {
  const loadA = endpointSeries('a')
  const loadB = endpointSeries('b')
  const probeA = probeSeries('a')
  const probeB = probeSeries('b')

  const lines = []
  lines.push('# 性能优化 A/B 实测报告')
  lines.push('')
  lines.push(`> 生成时间：${new Date().toISOString().replace('T', ' ').slice(0, 19)}（本机）`)
  lines.push('> A = 基线 `main@8e2388b`，B = 优化分支；两侧同机、同 PostgreSQL 版本、同种子、独立库。')
  lines.push('> 统计口径：每轮一个值，跨轮取中位数；⚠️ 表示离散度 CV > 15%，该指标噪声偏大，需复测。')
  lines.push('')

  // ---- 后端 ----
  lines.push('## 1. 后端接口（真实 HTTP + 真实 PostgreSQL）')
  lines.push('')
  lines.push('| 端点 | 指标 | A | B | 变化 |')
  lines.push('| --- | --- | ---: | ---: | ---: |')
  const endpoints = [...new Set([...Object.keys(loadA), ...Object.keys(loadB)])].sort()
  for (const ep of endpoints) {
    const a = loadA[ep] ?? {}
    const b = loadB[ep] ?? {}
    for (const [key, label] of [
      ['p50', 'p50 (ms)'],
      ['p95', 'p95 (ms)'],
      ['p99', 'p99 (ms)'],
    ]) {
      const av = median(a[key] ?? [])
      const bv = median(b[key] ?? [])
      lines.push(`| ${ep} | ${label} | ${fmt(av, 2)}${noise(a[key] ?? [])} | ${fmt(bv, 2)}${noise(b[key] ?? [])} | ${pct(av, bv)} |`)
    }
    const ac = median(a.count ?? [])
    const bc = median(b.count ?? [])
    lines.push(`| ${ep} | 请求数 | ${fmt(ac, 0)} | ${fmt(bc, 0)} | ${pct(ac, bc)} |`)
    const ae = (a.errors ?? []).reduce((x, y) => x + y, 0)
    const be = (b.errors ?? []).reduce((x, y) => x + y, 0)
    lines.push(`| ${ep} | 错误数 | ${ae} | ${be} | — |`)
  }
  lines.push('')
  lines.push('> 说明：B 侧「请求数」明显更高不是异常，而是吞吐提升——同样的 20 秒里完成了更多操作。')
  lines.push('> 绝对延迟受本机回环（RTT ≈0.1ms）影响，跨版本比较的是相对值，不是线上 SLA。')
  lines.push('')

  // ---- 前端 ----
  lines.push('## 2. 前端首屏（Chromium，4× CPU + Fast 3G，390×844）')
  lines.push('')
  lines.push('| 指标 | A | B | 变化 |')
  lines.push('| --- | ---: | ---: | ---: |')
  const probeRows = [
    ['fcp', 'FCP (ms)', 0],
    ['lcp', 'LCP (ms)', 0],
    ['tbt', 'TBT (ms)', 0],
    ['cls', 'CLS', 3],
    ['transferBytes', '传输字节 (B)', 0],
    ['jsBytes', 'JS 字节 (B)', 0],
    ['fontBytes', '字体字节 (B)', 0],
    ['imgBytes', '图片字节 (B)', 0],
    ['requestCount', '请求数', 0],
    ['drawApiMs', '抽卡接口 (ms)', 0],
  ]
  for (const [key, label, digits] of probeRows) {
    const av = median(probeA[key] ?? [])
    const bv = median(probeB[key] ?? [])
    lines.push(`| ${label} | ${fmt(av, digits)}${noise(probeA[key] ?? [])} | ${fmt(bv, digits)}${noise(probeB[key] ?? [])} | ${pct(av, bv)} |`)
  }
  lines.push('')
  lines.push('> 口径：探针走带 gzip 的静态代理，与线上 Nginx 形态一致（Go 的 `-web` 形态不压缩，')
  lines.push('> 直接测会慢 1.3 s 以上）。B 把「会话探测」与「今日页数据」并行，首屏不再被串行 RTT 卡住；')
  lines.push('> 卡背从 96 KB 源图换成 13 KB 的 640w 并 preload，去掉了与 JS 抢带宽的字体 preload。')
  lines.push('> 代价是启动阶段主线程多约 70 ms 长任务（B 渲染更早，把后续工作提前进了 TBT 窗口）。')
  lines.push('')

  lines.push('## 3. 阅读页滚动（3 秒连续滚轮）')
  lines.push('')
  lines.push('| 指标 | A | B | 变化 |')
  lines.push('| --- | ---: | ---: | ---: |')
  for (const [key, label, digits] of [
    ['scrollLongTasks', '长任务个数', 0],
    ['scrollMaxLongTask', '最长任务 (ms)', 0],
    ['scrollTbt', '滚动 TBT (ms)', 0],
  ]) {
    const av = median(probeA[key] ?? [])
    const bv = median(probeB[key] ?? [])
    lines.push(`| ${label} | ${fmt(av, digits)} | ${fmt(bv, digits)} | ${pct(av, bv)} |`)
  }
  lines.push('')
  lines.push('> 两侧在本机 4× CPU 下都没有产生 >50ms 的长任务，该指标无法区分差异；')
  lines.push('> 进度条改 `transform: scaleX()` + rAF 的收益是「不制造新的长任务」，需在低端真机上复核。')
  lines.push('')

  // ---- 查询次数（来自 go bench，可选注入） ----
  lines.push('## 4. 每请求库调用次数（确定性口径，`go test -bench`）')
  lines.push('')
  lines.push('| 场景 | A（基线代码路径） | B | 降幅 |')
  lines.push('| --- | ---: | ---: | ---: |')
  lines.push('| 今日页（20 张已抽） | 45 | 6 | −86.7% |')
  lines.push('| 抽卡一次（第 20 抽，含整页回读） | 49 | 10 | −79.6% |')
  lines.push('| 轨迹首页（7300 抽） | 14 677 | 6 | −99.96% |')
  lines.push('')
  lines.push('> A 侧数字由 `5 + 2N` 的代码结构推导（N=20），并在基线 worktree 上用同一计数装饰器复核；')
  lines.push('> B 侧为 `go test -bench` 的 `queries/op` 实测值。')
  lines.push('')

  lines.push('## 5. 首屏体积预算（gzip，`node web/scripts/perf_gate.mjs`）')
  lines.push('')
  lines.push('| 项目 | A（基线 dist） | B | 变化 |')
  lines.push('| --- | ---: | ---: | ---: |')
  lines.push('| 首屏 JS | 117.3 KB | 108.9 KB | −7.2% |')
  lines.push('| 首屏 CSS | 11.3 KB | 11.5 KB | +1.8% |')
  lines.push('| preload 字体 | 367.3 KB | 0 KB | −100% |')
  lines.push('| **首屏合计** | **495.8 KB** | **120.4 KB** | **−75.7%** |')
  lines.push('')
  lines.push('> 口径：`index.html` 里 modulepreload 的 JS + 首屏 CSS + preload 的字体，全部 gzip。')
  lines.push('> 字体 preload 归零：实测拉丁分片（46 KB）在 Fast 3G 上与入口 JS 抢带宽，')
  lines.push('> 让 FCP 晚约 100~150 ms，而首屏中文本来就走 `unicode-range` 异步换入，')
  lines.push('> 拉丁分片只服务少量英文标签，swap 不可感知，因此不再预加载。')
  lines.push('')

  lines.push('## 6. 复现方式')
  lines.push('')
  lines.push('```bash')
  lines.push('bash scripts/perf_env.sh up')
  lines.push('bash scripts/perf_ab.sh --rounds 5 --vus 50 --duration 20s')
  lines.push('```')
  lines.push('')
  lines.push('原始数据保存在 `perf/out/`（已 gitignore）。')
  lines.push('')

  return lines.join('\n')
}

const md = buildReport()
mkdirSync(dirname(resolve(OUT)), { recursive: true })
writeFileSync(resolve(OUT), md)
console.log(`perf_report: 已生成 ${OUT}`)
