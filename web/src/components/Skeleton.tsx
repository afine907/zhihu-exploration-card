/**
 * 今日页加载骨架，同时用作路由懒加载的 Suspense fallback。
 *
 * 结构与尺寸和今日页真实内容一一对应（标题 / 副标题 / 卡台 / 主按钮），
 * 加载完成后直接落位，CLS=0。
 */
export function Skeleton({ withCardArt = false }: { withCardArt?: boolean }) {
  return (
    <div className="today-viewport mx-auto flex w-full max-w-[375px] flex-col items-center justify-center px-space-24 py-space-16">
      <div className="h-6 w-28 animate-pulse rounded-md bg-outline" />
      <div className="mt-space-12 h-4 w-40 animate-pulse rounded-md bg-outline" />
      {/* 锁定卡台尺寸，CLS=0 */}
      <div className={`mt-space-32 h-[330px] w-[240px] max-h-[45vh] overflow-hidden rounded-lg bg-outline${withCardArt ? '' : ' animate-pulse'}`}>
        {withCardArt && <img className="h-full w-full object-cover" src="/illustrations/card-back-640.webp" alt="" {...{ fetchpriority: 'high' }} />}
      </div>
      <div className="mt-space-32 h-12 w-full max-w-[325px] animate-pulse rounded-md bg-outline" />
    </div>
  )
}
