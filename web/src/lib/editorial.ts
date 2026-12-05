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
