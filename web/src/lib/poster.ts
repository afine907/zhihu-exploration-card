import type { CardDetail } from '../api/types'
import { illustrationPath } from './editorial'

function loadImage(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error('封面加载失败，请稍后重试'))
    img.src = src
  })
}

function lines(ctx: CanvasRenderingContext2D, text: string, width: number): string[] {
  const result: string[] = []
  let line = ''
  for (const char of text) {
    if (char === '\n' || (line && ctx.measureText(line + char).width > width)) {
      result.push(line)
      line = char === '\n' ? '' : char
    } else line += char
  }
  if (line) result.push(line)
  return result
}

/** 不截取页面：单独排版海报，保证文字清晰且不含按钮和个人信息。 */
export async function createPoster(card: CardDetail): Promise<Blob> {
  await document.fonts?.ready
  const canvas = document.createElement('canvas')
  canvas.width = 1080
  canvas.height = 1920
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('当前浏览器暂不支持生成海报')
  ctx.fillStyle = '#ffffff'
  ctx.fillRect(0, 0, 1080, 1920)
  ctx.fillStyle = '#056de8'
  ctx.font = '500 26px KanshanSans, sans-serif'
  ctx.fillText('知乎 · 看山的知识小刊', 72, 75)
  ctx.textAlign = 'right'
  ctx.fillText(card.cardNoLabel, 1008, 75)
  ctx.textAlign = 'left'
  ctx.strokeStyle = '#c5cbc9'
  ctx.beginPath(); ctx.moveTo(72, 105); ctx.lineTo(1008, 105); ctx.stroke()
  ctx.fillStyle = '#121212'
  ctx.font = '500 74px KanshanSerif, serif'
  const title = lines(ctx, card.editorial?.shortTitle ?? card.title, 936)
  title.forEach((line, i) => ctx.fillText(line, 72, 195 + i * 82))
  const imageTop = 150 + title.length * 82
  const imageHeight = 1320 - imageTop
  const src = illustrationPath(card.editorial?.cover)
  if (src) {
    const img = await loadImage(src)
    // contain 保留完整 9:16 构图，避免裁掉看山与故事线索。
    const scale = Math.min(936 / img.width, imageHeight / img.height)
    const width = img.width * scale, height = img.height * scale
    ctx.drawImage(img, (1080 - width) / 2, imageTop + (imageHeight - height) / 2, width, height)
  }
  ctx.fillStyle = '#056de8'
  ctx.font = '24px KanshanSans, sans-serif'
  ctx.fillText('带走一个新发现', 72, 1380)
  ctx.fillStyle = '#121212'
  ctx.font = '36px KanshanSans, sans-serif'
  const summary = lines(ctx, card.summary, 936)
  summary.forEach((line, i) => ctx.fillText(line, 72, 1440 + i * 55))
  const source = card.sources.items[0]
  ctx.fillStyle = '#5a6665'
  ctx.font = '22px KanshanSans, sans-serif'
  let y = Math.max(1650, 1470 + summary.length * 55)
  for (const line of lines(ctx, `来源：${source?.citation ?? card.sources.summary}`, 936)) {
    ctx.fillText(line, 72, y); y += 32
  }
  if (source?.url) {
    ctx.font = '18px KanshanSans, sans-serif'
    for (const line of lines(ctx, source.url, 936)) { ctx.fillText(line, 72, y + 10); y += 26 }
  }
  ctx.fillStyle = '#5a6665'
  ctx.font = '20px KanshanSans, sans-serif'
  ctx.fillText('情境插画为知识演绎 · 完整解释与适用边界见原卡片', 72, 1860)
  return new Promise((resolve, reject) => canvas.toBlob(
    (blob) => blob ? resolve(blob) : reject(new Error('海报导出失败，请重试')), 'image/png',
  ))
}
