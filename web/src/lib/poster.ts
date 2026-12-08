import { GRADE_META, type CardDetail } from '../api/types'
import { illustrationPath } from './editorial'
import { getEditorialCoverGrade } from './editorialEvidence'

const WIDTH = 1080
const HEIGHT = 1440
const LEFT = 56
const RIGHT = WIDTH - LEFT
const COLUMN_LEFT = 670
const COVER_LEFT = 66

const INK = '#182225'
const MUTED = '#475456'
const RULE = '#c5cdcc'
const BLUE = '#075aab'

const SERIF = "CastTitleSerif, KanshanSerif, 'Songti SC', SimSun, serif"
const SANS = 'CastPosterSans, KanshanSans, sans-serif'
const DISPLAY = 'KanshanDisplay, Georgia, serif'

// Encodes https://www.zhihu.com/hackathon/project/90281?activity_code=zhihu_hackathon_2026_p3
const EXPERIENCE_QR = '/share-poster/experience-qr.png'
const CAST_ICON = '/icon-512x512.png'

// These display titles are specific to the share poster.
const POSTER_TITLES: Partial<Record<number, string>> = {
  86: '驿灯相接，\n急信越过长路',
  87: '田间的耕牛，\n席上的规矩',
  88: '一根细木棒，\n留住汉驿的日常',
  89: '两滴血相遇，\n一碗水认不出亲人',
  90: '一碗热食，\n几文铜钱',
  91: '沙地之上，\n鸵鸟低头觅食',
  92: '枝叶间，\n变色龙用颜色说话',
  93: '红布翻飞，\n牛看见了什么',
  94: '猫的呼噜，\n不止一种心情',
  95: '回声之外，\n蝙蝠也看见夜色',
}

let posterSans: Promise<void> | undefined

function preparePosterSans(): Promise<void> | undefined {
  if (!document.fonts || typeof FontFace === 'undefined') return
  posterSans ??= new FontFace('CastPosterSans', 'url("/share-poster/CastPosterSans.woff2") format("woff2")', {
    weight: '500',
  }).load().then((face) => {
    document.fonts.add(face)
  }).catch(() => {
    posterSans = undefined
  })
  return posterSans
}

function loadImage(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error('封面加载失败，请稍后重试'))
    img.src = src
  })
}

function wrap(ctx: CanvasRenderingContext2D, text: string, width: number): string[] {
  const result: string[] = []
  // Keep Latin words together and bind closing punctuation to the preceding glyph.
  const words = /(?:[A-Za-z0-9]+(?:['’-][A-Za-z0-9]+)*|[（《「『【“‘]\S|.)[，。！？；：、）》」』】”’!?.,;:]*/gu
  for (const paragraph of text.split(/\r?\n/)) {
    let line = ''
    for (const token of paragraph.match(words) ?? []) {
      if (!line && !token.trim()) continue
      if (line && ctx.measureText(line + token).width > width) {
        result.push(line.trimEnd())
        line = ''
      }
      if (ctx.measureText(token).width <= width) {
        line += line ? token : token.trimStart()
        continue
      }
      // Very long URLs can be split when a token cannot fit on an empty line.
      for (const glyph of token) {
        if (line && ctx.measureText(line + glyph).width > width) {
          result.push(line)
          line = ''
        }
        line += glyph
      }
    }
    if (line.trim()) result.push(line.trimEnd())
  }
  return result
}

type TextStyle = {
  family: string
  size: number
  minSize?: number
  leading: number
  color?: string
  alignInk?: boolean
}

function drawText(
  ctx: CanvasRenderingContext2D, text: string,
  x: number, y: number, width: number, height: number, style: TextStyle,
): number {
  let size = style.size
  const min = style.minSize ?? size
  let rows: string[]
  let step: number
  while (true) {
    ctx.font = '500 ' + size + 'px ' + style.family
    rows = wrap(ctx, text, width)
    step = Math.ceil(size * style.leading)
    if (rows.length * step <= height || size <= min) break
    size = Math.max(min, size - 2)
  }
  const limit = Math.floor(height / step)
  if (rows.length > limit && limit > 0) {
    rows = rows.slice(0, limit)
    const last = Array.from(rows[limit - 1].replace(/[，。；：、,.]+$/u, ''))
    while (last.length && ctx.measureText(last.join('') + '…').width > width) last.pop()
    rows[limit - 1] = last.join('') + '…'
  }
  ctx.fillStyle = style.color ?? INK
  rows.slice(0, limit).forEach((row, i) => {
    const left = style.alignInk ? x + ctx.measureText(row).actualBoundingBoxLeft : x
    ctx.fillText(row, left, y + step * i)
  })
  return y + Math.min(rows.length, limit) * step
}

function label(ctx: CanvasRenderingContext2D, text: string, x: number, y: number, size: number, color = MUTED) {
  ctx.font = '500 ' + size + 'px ' + SANS
  ctx.fillStyle = color
  ctx.fillText(text, x, y)
}

function rule(ctx: CanvasRenderingContext2D, y: number, from = LEFT, color = RULE, weight = 1) {
  ctx.fillStyle = color
  ctx.fillRect(from, y, RIGHT - from, weight)
}

function drawMasthead(ctx: CanvasRenderingContext2D, card: CardDetail) {
  rule(ctx, 54, LEFT, INK, 2)
  label(ctx, '看山的知识小刊', LEFT, 76, 26, INK)
  const grade = getEditorialCoverGrade(card.editorial?.issue, card.grade)
  const color = GRADE_META[grade].color
  ctx.textAlign = 'right'
  label(ctx, card.discipline, RIGHT, 79, 22)
  const swatch = RIGHT - ctx.measureText(card.discipline).width - 27
  if (grade === 'fiction') {
    ctx.strokeStyle = color
    ctx.lineWidth = 2
    ctx.strokeRect(swatch + 1, 84, 12, 12)
  } else {
    ctx.fillStyle = color
    ctx.fillRect(swatch, 83, 14, 14)
  }
  label(ctx, card.cardNoLabel + '   /', swatch - 16, 79, 22)
  ctx.textAlign = 'left'
  rule(ctx, 120)
}

function drawArticle(
  ctx: CanvasRenderingContext2D, card: CardDetail, cover: HTMLImageElement | null, top: number,
) {
  const textLeft = cover ? COLUMN_LEFT : LEFT
  const width = RIGHT - textLeft
  const hook = (card.editorial?.hook ?? '').trim()
  const summary = card.summary.trim()
  const extra = hook && hook !== summary
  const bodyStyle = { family: SERIF, size: cover ? 33 : 42, minSize: 24, leading: 1.39 }
  const hookTop = top + 20
  const source = card.sources.items[0]

  if (cover) {
    const scale = Math.min(586 / cover.naturalWidth, (1354 - top) / cover.naturalHeight)
    const w = Math.round(cover.naturalWidth * scale)
    const h = Math.round(cover.naturalHeight * scale)
    ctx.drawImage(cover, COVER_LEFT, top, w, h)
    label(ctx, '看山情境插画', COVER_LEFT, top + h + 13, 20)
  }

  let summaryTop = hookTop
  if (extra) {
    label(ctx, '关于这张卡', textLeft, hookTop, 22, BLUE)
    const end = drawText(ctx, hook, textLeft, hookTop + 40, width, cover ? 162 : 180, bodyStyle)
    const divider = end + 18
    rule(ctx, divider, textLeft)
    summaryTop = divider + 22
  }
  label(ctx, '带走一个发现', textLeft, summaryTop, 22, BLUE)
  const summaryY = summaryTop + 40
  const summaryEnd = drawText(ctx, summary, textLeft, summaryY, width, Math.min(178, 875 - summaryY), bodyStyle)
  const sourceRule = summaryEnd + 18
  rule(ctx, sourceRule, textLeft)
  label(ctx, '来源', textLeft, sourceRule + 21, 20)
  const sourceEnd = drawText(ctx, source?.citation ?? card.sources.summary, textLeft, sourceRule + 56, width, 85, {
    family: SANS, size: 20, minSize: 16, leading: 1.4, color: MUTED,
  })
  if (source?.url) {
    drawText(ctx, source.url, textLeft, sourceEnd + 7, width, 60, {
      family: SANS, size: 16, minSize: 14, leading: 1.36, color: MUTED,
    })
  }
}

function drawFooter(ctx: CanvasRenderingContext2D, icon: HTMLImageElement, qr: HTMLImageElement) {
  const center = (COLUMN_LEFT + RIGHT) / 2
  const iconSize = 71
  const gap = 12
  const brandY = 1059
  ctx.font = '400 41px ' + DISPLAY
  const castWidth = ctx.measureText('Cast').width
  ctx.font = '500 31px ' + SERIF
  const cnWidth = ctx.measureText('卡思').width
  const start = center - (iconSize + gap + castWidth + gap + cnWidth) / 2
  const wordmarkX = start + iconSize + gap
  ctx.drawImage(icon, start, brandY, iconSize, iconSize)
  ctx.fillStyle = INK
  ctx.font = '400 41px ' + DISPLAY
  ctx.fillText('Cast', wordmarkX, brandY + 11)
  ctx.font = '500 31px ' + SERIF
  ctx.fillText('卡思', wordmarkX + castWidth + gap, brandY + 15)
  ctx.save()
  ctx.imageSmoothingEnabled = false
  ctx.drawImage(qr, Math.round(center - qr.naturalWidth / 2), 1135)
  ctx.restore()
  ctx.textAlign = 'center'
  label(ctx, '扫码即可卡思一下', center, 1330, 24)
  ctx.textAlign = 'left'
  rule(ctx, 1403)
}

/** Compose an editorial image without capturing the page or any user details. */
export async function createPoster(card: CardDetail): Promise<Blob> {
  const title = POSTER_TITLES[card.cardNo] ?? card.editorial?.shortTitle ?? card.title
  const src = illustrationPath(card.editorial?.cover)
  const [cover, icon, qr] = await Promise.all([
    src ? loadImage(src) : Promise.resolve(null),
    loadImage(CAST_ICON),
    loadImage(EXPERIENCE_QR),
    preparePosterSans(),
    document.fonts?.load('500 82px CastTitleSerif', title + (card.editorial?.hook ?? '') + card.summary + '卡思').catch(() => []),
    document.fonts?.load('400 52px ' + DISPLAY, 'Cast'),
  ])

  const canvas = document.createElement('canvas')
  canvas.width = WIDTH
  canvas.height = HEIGHT
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('当前浏览器暂不支持生成海报')

  ctx.textBaseline = 'top'
  ctx.fillStyle = '#ffffff'
  ctx.fillRect(0, 0, WIDTH, HEIGHT)
  drawMasthead(ctx, card)
  const titleLeft = cover ? COVER_LEFT : LEFT
  ctx.save()
  ctx.letterSpacing = '3px'
  const titleEnd = drawText(ctx, title, titleLeft, 140, RIGHT - titleLeft, 170, {
    family: SERIF, size: 82, minSize: 43, leading: 1.02, alignInk: true,
  })
  ctx.restore()
  const divider = Math.max(255, titleEnd + 14)
  rule(ctx, divider)
  drawArticle(ctx, card, cover, divider + 23)
  drawFooter(ctx, icon, qr)

  return new Promise((resolve, reject) => canvas.toBlob(
    (blob) => blob ? resolve(blob) : reject(new Error('海报导出失败，请重试')), 'image/png',
  ))
}
