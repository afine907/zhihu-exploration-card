import { useMemo } from 'react'

/**
 * 抽卡揭晓的「冲击层」：蓄力暗角 → 闪白 + 卡体抖动 + 冲击波圆环 + 粒子爆开。
 *
 * 为什么独立成一个 fixed 图层，而不是往卡里塞元素：
 *  1. 卡容器是 `preserve-3d` 上下文，再叠滤镜/混合模式会破坏 3D 导致卡背消失；
 *  2. 粒子必须能飞出卡片边界；
 *  3. fixed 层不参与布局，不会影响「手机端一屏」的高度约束（不会产生滚动）。
 *
 * 为什么用 CSS 关键帧而不是 Motion：这一层是一次性、无状态、要跑满 60fps 的
 * 纯装饰。实测 Motion 的 keyframes 数组在这些挂载即播放的元素上会被直接跳到末帧
 * （闪白/冲击波/粒子全都 opacity 恒为 0），而 CSS 动画由合成器驱动，行为确定、
 * 不占主线程。卡体抖动与暗角仍由父层的 Motion 负责。
 *
 * 所有层 `pointer-events: none`；系统「减弱动态」时整层不渲染。
 */

export type DrawFxStage = 'idle' | 'charge' | 'impact'

/** 卡台在视口中的位置，冲击波与粒子从它的中心发散 */
export interface FxAnchor {
  x: number
  y: number
  w: number
  h: number
}

interface Props {
  stage: DrawFxStage
  /** 每次抽卡 +1，用于重挂载一次性动画 */
  burstId: number
  anchor: FxAnchor | null
  reduced: boolean
  /** 新版礼花由独立彩带层呈现，保留原组件作为暗角而不叠加霓虹粒子。 */
  ribbons?: boolean
}

const PARTICLES = 22

export function DrawFx({ stage, burstId, anchor, reduced, ribbons = false }: Props) {
  if (reduced) return null

  return (
    <>
      {/* 光晕单独一层、z-index 在卡片之下：光是从卡片背后溢出来的，
          压在上面会变成糊在卡面上的色块 */}
      <div aria-hidden="true" className="pointer-events-none fixed inset-0 z-0 overflow-hidden">
        {!ribbons && stage === 'impact' && anchor && <Halo key={burstId} anchor={anchor} />}
      </div>

      <div
        aria-hidden="true"
        data-testid="draw-fx"
        data-stage={stage}
        className="draw-fx pointer-events-none fixed inset-0 z-30 overflow-hidden"
      >
        {/* 蓄力暗角：把注意力收到卡台上，落定后散去 */}
        <div className="fx-vignette" />
        {!ribbons && stage === 'impact' && anchor && <Burst key={burstId} anchor={anchor} />}
      </div>
    </>
  )
}

function Halo({ anchor }: { anchor: FxAnchor }) {
  return (
    <div
      className="fx-halo"
      style={{
        left: anchor.x + anchor.w / 2,
        top: anchor.y + anchor.h / 2,
        width: Math.round(anchor.w * 1.35),
        height: Math.round(anchor.h * 1.35),
      }}
    />
  )
}

function Burst({ anchor }: { anchor: FxAnchor }) {
  const cx = anchor.x + anchor.w / 2
  const cy = anchor.y + anchor.h / 2

  // 随机只算一次：burst 每次抽卡重挂载，重渲染时不会跳位
  const sparks = useMemo(() => {
    const base = Math.min(anchor.w, anchor.h)
    return Array.from({ length: PARTICLES }, (_, i) => {
      const angle = (i / PARTICLES) * Math.PI * 2 + (Math.random() - 0.5) * 0.6
      const dist = base * (0.52 + Math.random() * 0.66)
      return {
        dx: Math.round(Math.cos(angle) * dist),
        dy: Math.round(Math.sin(angle) * dist),
        size: Math.round((5 + Math.random() * 4) * 10) / 10,
        duration: Math.round((660 + Math.random() * 300) / 10) * 10,
        cyan: i % 3 !== 0,
      }
    })
  }, [anchor.w, anchor.h])

  return (
    <>
      {/* 全屏闪白：90–120ms 的极短冲击，超过 150ms 就会显得迟钝 */}
      <div className="fx-flash" />

      {/* 冲击波：一圈沿卡形向外扩散的青色光环，从卡片边缘起跳 */}
      <div
        className="fx-wave"
        style={{ left: cx, top: cy, width: anchor.w, height: anchor.h }}
      />

      {/* 粒子：从卡心向外飞散，青白混色 */}
      {sparks.map((s, i) => (
        <i
          key={i}
          className="fx-spark"
          style={{
            left: cx,
            top: cy,
            width: s.size,
            height: s.size,
            background: s.cyan ? '#22e0ff' : '#ffffff',
            boxShadow: s.cyan
              ? '0 0 14px 2px rgba(34, 224, 255, 0.95)'
              : '0 0 14px 2px rgba(255, 255, 255, 0.95)',
            ['--dx' as string]: `${s.dx}px`,
            ['--dy' as string]: `${s.dy}px`,
            ['--dur' as string]: `${s.duration}ms`,
          }}
        />
      ))}
    </>
  )
}
