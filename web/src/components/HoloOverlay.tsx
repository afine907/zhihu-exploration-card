/**
 * 全息层：深色底衬之上叠四层混合模式，复刻实体闪卡的彩虹衍射。
 *
 * 三条硬约束：
 *  1. 只在翻面**结束**后挂载 —— 卡容器此时已从 preserve-3d 切到 2D，
 *     mix-blend-mode 才不会强制离屏回读（见 styles.css 的 .card-3d.is-revealed）。
 *  2. 四层封顶。混合模式每多一层就多一次合成，中端安卓到第 5 层开始掉帧。
 *  3. 高光位置来自祖先元素上的 --px/--py（TodayPage 用 rAF 直接写 style），
 *     组件本身没有任何 state，鼠标移动不会触发 React 重渲染。
 */
export function HoloOverlay() {
  return (
    <div className="holo" aria-hidden="true" data-testid="holo-overlay">
      <span className="holo__foil" />
      <span className="holo__spec" />
      <span className="holo__glare" />
      <span className="holo__noise" />
    </div>
  )
}
