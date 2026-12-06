/**
 * 品牌图标（看山头像版 Logo）。
 *
 * 与站点图标同源：`public/cast_logo.svg` 由设计交付包 `svg/cast_logo.svg` 原样放入，
 * favicon / apple-touch-icon / PWA 图标也都来自同一个资产包，避免多处图标风格不一致。
 * 图标本身是装饰性的，品牌名始终由紧邻的文字承担，因此 alt 留空。
 */
export function BrandMark({ className = 'h-9 w-9' }: { className?: string }) {
  return (
    <img
      src="/cast_logo.svg"
      alt=""
      aria-hidden="true"
      draggable={false}
      className={`shrink-0 select-none ${className}`}
    />
  )
}
