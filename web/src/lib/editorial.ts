/** 内容图片保持同源，既能离线导出海报，也避免外链污染 canvas。 */
export function illustrationPath(value: unknown): string | undefined {
  return typeof value === 'string' && /^\/illustrations\/(?:\d{2}\/(?:cover|story-[123])|card-back)\.webp$/.test(value)
    ? value : undefined
}

export function sourceUrl(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined
  try {
    const url = new URL(value)
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.href : undefined
  } catch { return undefined }
}

/**
 * 卡面 cover 的响应式地址统一从 lib/cover.ts 导出。
 *
 * 阅读页与卡面共用同一套 480w/960w/1600w 描述符；两个文件各写一份实现时，
 * 一旦描述符漂移，同一张卡会在不同页面被浏览器选出不同档位。
 */
export { coverSrcSet, coverSizes } from './cover'
