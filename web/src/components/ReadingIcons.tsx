export function StarIcon({ filled = false }: { filled?: boolean }) {
  return <svg viewBox="0 0 24 24" width="24" height="24" fill={filled ? 'currentColor' : 'none'} stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m12 3 2.8 5.67 6.25.91-4.52 4.4 1.07 6.22L12 17.26 6.4 20.2l1.07-6.22-4.52-4.4 6.25-.91L12 3Z" /></svg>
}

export function ShareIcon() {
  return <svg viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M12 15V3m-4 4 4-4 4 4M7 10H5a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-9a1 1 0 0 0-1-1h-2" /></svg>
}

/** 圆角三角形：矢量平面叠在半透明磨砂层上，没有方形按钮底。 */
export function GlassArrowIcon({ left = false }: { left?: boolean }) {
  return <span className={`comic-glass-arrow ${left ? 'comic-glass-arrow-left' : ''}`} aria-hidden="true">
    <span className="comic-glass-surface" />
    <svg viewBox="0 0 36 36" width="36" height="36" fill="none"><path d="M8 3Q4 1 4 6V30Q4 35 8 33L29 21Q33 18 29 15L8 3Z" fill="rgba(255,255,255,.2)" /></svg>
  </span>
}
