/**
 * 待机时的「自动发牌」：三张卡背按 1.3s 间隔轮流从牌堆里探出来、上浮、缩回。
 *
 * 用三条错峰负延迟的无限 CSS 动画实现，没有定时器、没有 state：
 * 牌堆静止时也在动，但一帧都不经过 React。三张卡共用同一张卡背图（已缓存），
 * 不新增请求；卡背本来就只有 NO.???，不会泄露任何未抽到的卡。
 */
export function IdleFeed() {
  return (
    <div className="idle-feed" aria-hidden="true" data-testid="idle-feed">
      {[0, 1, 2].map((i) => (
        <span
          key={i}
          className="idle-feed__card"
          style={{
            ['--i' as string]: i,
            ['--dx' as string]: `${[-16, 14, -8][i]}px`,
            ['--rot' as string]: `${[-7, 6, -3][i]}deg`,
          }}
        />
      ))}
    </div>
  )
}
