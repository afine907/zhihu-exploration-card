/**
 * 静态资源 + API 反向代理，用于性能探针的「生产口径」测量。
 *
 * 为什么需要它：线上是 Nginx 托管 SPA 并对 js/css/json 做 gzip，
 * 而 Go 的 `-web` 单镜像形态默认不压缩。直接怼 Go 端口测出来的
 * FCP/LCP 是「未压缩传输」的数字，比线上慢 1.5s 以上，A/B 也会因为
 * 两侧都慢而掩盖压缩带来的真实差异。
 *
 * 这个代理做三件事，与 deploy/nginx.conf 对齐：
 *   1. 静态文件 gzip（>1KB 的文本类型，含 woff2 不压——已是压缩格式）
 *   2. SPA 回退到 index.html，/assets/ 与 /illustrations/ 不存在时 404
 *   3. /api/ 与 /readyz 反代到 Go 服务
 *
 * 用法：node scripts/perf_static_proxy.mjs <distDir> <apiBase> <port>
 */

import { createServer, request as httpRequest } from 'node:http'
import { createReadStream, statSync, existsSync } from 'node:fs'
import { gzipSync } from 'node:zlib'
import { extname, join, normalize, resolve } from 'node:path'

const DIST = resolve(process.argv[2])
const API = process.argv[3] ?? 'http://127.0.0.1:8787'
const PORT = Number(process.argv[4] ?? 8891)

const apiUrl = new URL(API)

const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'application/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.webp': 'image/webp',
  '.png': 'image/png',
  '.ico': 'image/x-icon',
  '.woff2': 'font/woff2',
  '.webmanifest': 'application/manifest+json',
}

/** 只压缩文本类；woff2/webp 本身已压缩，再压只会变慢。 */
const COMPRESSIBLE = new Set(['.html', '.js', '.css', '.json', '.svg', '.webmanifest'])

const acceptsGzip = (req) => /\bgzip\b/.test(req.headers['accept-encoding'] ?? '')

function sendFile(req, res, file, status = 200) {
  const ext = extname(file)
  const type = MIME[ext] ?? 'application/octet-stream'
  const body = createReadStream(file)

  // .woff2 之外的小文件不压（与 nginx gzip_min_length 1k 对齐）
  const size = statSync(file).size
  if (acceptsGzip(req) && COMPRESSIBLE.has(ext) && size >= 1024) {
    const raw = []
    body.on('data', (c) => raw.push(c))
    body.on('end', () => {
      const zipped = gzipSync(Buffer.concat(raw), { level: 6 })
      res.writeHead(status, {
        'Content-Type': type,
        'Content-Encoding': 'gzip',
        'Content-Length': zipped.length,
        Vary: 'Accept-Encoding',
      })
      res.end(req.method === 'HEAD' ? undefined : zipped)
    })
    body.on('error', () => res.destroy())
    return
  }

  res.writeHead(status, {
    'Content-Type': type,
    'Content-Length': size,
    Vary: 'Accept-Encoding',
  })
  if (req.method === 'HEAD') {
    body.destroy()
    res.end()
    return
  }
  body.pipe(res)
}

function proxyApi(req, res) {
  const target = new URL(req.url, API)
  const upstream = httpRequest(
    {
      hostname: apiUrl.hostname,
      port: apiUrl.port,
      path: target.pathname + target.search,
      method: req.method,
      headers: { ...req.headers, host: apiUrl.host },
    },
    (up) => {
      res.writeHead(up.statusCode ?? 502, up.headers)
      up.pipe(res)
    },
  )
  upstream.on('error', () => {
    res.writeHead(502, { 'Content-Type': 'application/json' })
    res.end('{"code":50200,"message":"upstream unavailable"}')
  })
  req.pipe(upstream)
}

const server = createServer((req, res) => {
  const url = new URL(req.url, 'http://localhost')
  if (url.pathname.startsWith('/api/') || url.pathname === '/readyz' || url.pathname === '/healthz') {
    proxyApi(req, res)
    return
  }

  // 防目录穿越
  const rel = normalize(decodeURIComponent(url.pathname)).replace(/^(\.\.[/\\])+/, '')
  let file = join(DIST, rel)
  if (rel === '/' || rel === '\\' || rel === '') file = join(DIST, 'index.html')

  if (existsSync(file) && statSync(file).isFile()) {
    sendFile(req, res, file)
    return
  }

  // 带 hash 的资源与插图：缺失就 404，不能回退成 HTML
  if (url.pathname.startsWith('/assets/') || url.pathname.startsWith('/illustrations/') || url.pathname.startsWith('/fonts/')) {
    res.writeHead(404, { 'Content-Type': 'text/plain' })
    res.end('not found')
    return
  }

  // SPA 回退
  const html = join(DIST, 'index.html')
  if (existsSync(html)) {
    sendFile(req, res, html)
    return
  }
  res.writeHead(404)
  res.end('not found')
})

server.listen(PORT, '127.0.0.1', () => {
  console.log(`perf proxy: http://127.0.0.1:${PORT}  dist=${DIST}  api=${API}`)
})
