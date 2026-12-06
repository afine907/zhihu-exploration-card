/**
 * 阅读页封面图的多分辨率地址。
 *
 * 构建期会为每张封面生成 480w / 960w / 1600w 三个尺寸；只在
 * `/illustrations/<两位序号>/cover.webp` 这种封面路径上启用 srcset，
 * 其他内容图（故事插图、卡背等）原样返回 undefined，交给浏览器用 src。
 */

const COVER_RE = /^\/illustrations\/(\d{2})\/cover\.webp$/
export const CARD_FACE_COVER_SIZES = '(max-width: 1023px) 264px, 420px'

export function coverSrcSet(src: string | undefined): string | undefined {
  if (!src) return undefined
  const match = COVER_RE.exec(src)
  if (!match) return undefined
  const dir = `/illustrations/${match[1]}`
  return `${dir}/cover-480.webp 480w, ${dir}/cover-960.webp 960w, ${dir}/cover.webp 1600w`
}

/** 阅读页正文最大宽 720px；移动端封面铺满一列。 */
export function coverSizes(): string {
  return '(max-width: 1024px) 100vw, 720px'
}
