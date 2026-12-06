import { useLayoutEffect, useRef } from 'react'
import { createPortal } from 'react-dom'
import type { FxAnchor } from './DrawFx'

const DURATION_MS = 2580
const SPRITE_SIZE = 36
let preparedSprites: ReturnType<typeof createSprites> | undefined
let loadedTextures = false

interface Particle {
  x: number
  y: number
  velocityX: number
  velocityY: number
  resistance: number
  drift: number
  gravity: number
  size: number
  starts: number
  life: number
  twinkle: number
  phase: number
  brightness: number
  turn: number
  silver: boolean
  kind: 'dust' | 'spark' | 'star'
}

function fraction(index: number, channel: number) {
  const value = Math.sin(index * 127.1 + channel * 74.7) * 43758.5453
  return value - Math.floor(value)
}

function makeParticles(anchor: FxAnchor, narrow: boolean): Particle[] {
  return Array.from({ length: narrow ? 108 : 142 }, (_, index) => {
    const angle = index * 2.39996
    const cos = Math.cos(angle)
    const sin = Math.sin(angle)
    const speed = 270 + fraction(index, 1) * (narrow ? 500 : 710)
    const kind = index % 11 === 0 ? 'star' : index % 4 === 0 ? 'spark' : 'dust'
    return {
      x: anchor.x + anchor.w * (.50 + cos * (.38 + fraction(index, 2) * .11)),
      y: anchor.y + anchor.h * (.46 + sin * (.26 + fraction(index, 3) * .14)),
      velocityX: cos * speed,
      velocityY: 26 + fraction(index, 15) * 64 + Math.max(0, sin) * 38,
      resistance: 4.6 + fraction(index, 11) * 4.2,
      drift: (fraction(index, 4) - .5) * 39,
      gravity: 32 + fraction(index, 5) * 97,
      size: kind === 'star' ? 9 + fraction(index, 6) * 5 : kind === 'spark' ? 4.1 + fraction(index, 6) * 2.8 : 2.1 + fraction(index, 6) * 2.1,
      starts: index % 2 === 0 ? 0 : fraction(index, 7) * 48,
      life: 1460 + fraction(index, 8) * 940,
      twinkle: 2.3 + fraction(index, 9) * 3.4,
      phase: fraction(index, 10) * Math.PI * 2,
      brightness: kind === 'star' ? .84 + fraction(index, 12) * .16 : .34 + fraction(index, 12) * .66,
      turn: (fraction(index, 13) - .5) * Math.PI * 2.1,
      silver: fraction(index, 14) > .39,
      kind,
    }
  })
}

/** 预绘不规则的碎光轮廓。蓝银两种色调共用形状。 */
function makeSprite(kind: Particle['kind'], silver: boolean) {
  const sprite = typeof OffscreenCanvas === 'function'
    ? new OffscreenCanvas(SPRITE_SIZE, SPRITE_SIZE)
    : document.createElement('canvas')
  sprite.width = SPRITE_SIZE
  sprite.height = SPRITE_SIZE
  const ctx = sprite.getContext('2d')
  if (!ctx) return sprite
  const centre = SPRITE_SIZE / 2
  ctx.translate(centre, centre)
  ctx.beginPath()
  if (kind === 'star') {
    ctx.moveTo(0, -15)
    ctx.lineTo(2, -2)
    ctx.lineTo(12, -1)
    ctx.lineTo(2, 2)
    ctx.lineTo(-1, 15)
    ctx.lineTo(-2, 2)
    ctx.lineTo(-10, 0)
    ctx.lineTo(-2, -2)
  } else if (kind === 'spark') {
    ctx.moveTo(-8, 4)
    ctx.lineTo(0, -12)
    ctx.lineTo(5, -9)
    ctx.lineTo(7, 1)
    ctx.lineTo(1, 12)
  } else {
    ctx.moveTo(-8, -4)
    ctx.lineTo(1, -9)
    ctx.lineTo(8, -1)
    ctx.lineTo(3, 8)
    ctx.lineTo(-5, 6)
  }
  ctx.closePath()
  ctx.shadowColor = silver ? '#6eb9ff' : '#61aaff'
  ctx.shadowBlur = kind === 'star' ? 6 : 3
  ctx.fillStyle = silver ? '#fbfdff' : '#7eb5f2'
  ctx.strokeStyle = silver ? '#93c6f2' : '#437fc7'
  ctx.lineWidth = kind === 'star' ? 1 : 1.35
  ctx.stroke()
  ctx.fill()
  return sprite
}

function createSprites() {
  const tail = typeof OffscreenCanvas === 'function' ? new OffscreenCanvas(64, 4) : document.createElement('canvas')
  tail.width = 64
  tail.height = 4
  const ctx = tail.getContext('2d')
  if (ctx) {
    const gradient = ctx.createLinearGradient(0, 0, tail.width, 0)
    gradient.addColorStop(0, '#79b9ff00')
    gradient.addColorStop(.8, '#518fe0aa')
    gradient.addColorStop(1, '#f0faff')
    ctx.fillStyle = gradient
    ctx.fillRect(0, 0, tail.width, tail.height)
  }
  return {
    tail,
    dust: [makeSprite('dust', false), makeSprite('dust', true)],
    spark: [makeSprite('spark', false), makeSprite('spark', true)],
    star: [makeSprite('star', false), makeSprite('star', true)],
  }
}

export function prepareStardustSprites() {
  if (typeof OffscreenCanvas === 'function') preparedSprites ??= createSprites()
  if (loadedTextures) return
  loadedTextures = true
  for (const kind of ['aura', 'rays']) {
    const texture = new Image()
    texture.src = `/assets/draw/stardust-${kind}.webp`
    void texture.decode?.().catch(() => {})
  }
}

export function StardustCelebration({ anchor, active, onComplete }: { anchor: FxAnchor; active: boolean; onComplete: () => void }) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const prepared = useRef<{
    ctx: CanvasRenderingContext2D
    left: number
    top: number
    width: number
    height: number
    particles: Particle[]
    sprites: ReturnType<typeof createSprites>
  }>()

  // 今日页就位后预热画布。尺寸不变时，首抽与再抽复用已分配的绘制表面。
  useLayoutEffect(() => {
    const surface = canvas.current
    const ctx = surface?.getContext('2d')
    if (!surface || !ctx) return

    const viewportWidth = window.innerWidth
    const left = Math.max(0, Math.floor(anchor.x - 255))
    const top = Math.max(0, Math.floor(anchor.y - 24))
    const width = Math.min(viewportWidth - left, Math.ceil(anchor.x + anchor.w + 255) - left)
    const height = window.innerHeight - top
    if (width <= 0 || height <= 0) return
    const scale = Math.min(window.devicePixelRatio || 1, 1.5)
    Object.assign(surface.style, { left: `${left}px`, top: `${top}px`, width: `${width}px`, height: `${height}px` })
    surface.width = Math.round(width * scale)
    surface.height = Math.round(height * scale)
    ctx.setTransform(scale, 0, 0, scale, -left * scale, -top * scale)
    prepared.current = {
      ctx, left, top, width, height,
      particles: makeParticles(anchor, viewportWidth < 600),
      sprites: preparedSprites ??= createSprites(),
    }
    ctx.drawImage(prepared.current.sprites.dust[0], left, top, 1, 1)
    ctx.clearRect(left, top, width, height)
    return () => { prepared.current = undefined }
  }, [anchor])

  useLayoutEffect(() => {
    if (!active) return
    if (!prepared.current) {
      onComplete()
      return
    }
    const { ctx, left, top, width, height, particles, sprites } = prepared.current
    const start = performance.now()
    let frame = 0

    function render(now: number) {
      const elapsed = now - start
      ctx.clearRect(left, top, width, height)
      for (const particle of particles) {
        const age = elapsed - particle.starts
        if (age < 0 || age >= particle.life) continue

        const time = age / 1000
        const drag = Math.exp(-time * particle.resistance)
        const throwDistance = (1 - drag) / particle.resistance
        const x = particle.x + particle.velocityX * throwDistance + particle.drift * time + Math.sin(time * 2.8 + particle.phase) * time * 9
        const y = particle.y + particle.velocityY * time + particle.gravity * time * time * .42
        const shimmer = .68 + .32 * Math.sin(time * particle.twinkle * Math.PI + particle.phase)
        const fade = Math.min(1, (age + 30) / 40, (particle.life - age) / 460)
        const titleInset = Math.min(x - anchor.x, anchor.x + anchor.w - x, y - anchor.y - anchor.h * .53, anchor.y + anchor.h - y)
        const titleFade = 1 - .58 * Math.min(1, Math.max(0, titleInset / 24))
        const opacity = fade * particle.brightness * titleFade
        const size = particle.size * (.8 + shimmer * .45)

        const heading = particle.phase + particle.turn * time
        ctx.save()
        ctx.translate(x, y)
        // 用预绘渐变短尾，减少爆发时每一帧重复创建画布渐变和路径。
        if (particle.kind !== 'dust' && time < .36) {
          const dx = particle.velocityX * drag * .048
          const dy = (particle.velocityY + particle.gravity * time * .84) * .048
          const length = Math.hypot(dx, dy)
          const thickness = particle.kind === 'star' ? 2.1 : 1.45
          const direction = Math.atan2(dy, dx)
          ctx.globalAlpha = opacity * (1 - time / .36)
          ctx.rotate(direction)
          ctx.drawImage(sprites.tail, -length, -thickness / 2, length, thickness)
          ctx.rotate(heading - direction)
        } else {
          ctx.rotate(heading)
        }

        ctx.globalAlpha = opacity * (.55 + shimmer * .45)
        const diameter = size * (particle.kind === 'star' ? 1.28 : 2.1)
        ctx.drawImage(sprites[particle.kind][particle.silver ? 1 : 0], -diameter / 2, -diameter / 2, diameter, diameter)
        ctx.restore()
      }
      ctx.globalAlpha = 1
      if (elapsed < DURATION_MS) frame = requestAnimationFrame(render)
      else onComplete()
    }

    render(start)
    window.addEventListener('exploration:reading-open', onComplete, { once: true })
    window.addEventListener('resize', onComplete, { once: true })
    return () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('exploration:reading-open', onComplete)
      window.removeEventListener('resize', onComplete)
    }
  }, [active, anchor, onComplete])

  const centre = { left: anchor.x + anchor.w / 2, top: anchor.y + anchor.h / 2 }
  return createPortal(
    <div className="stardust-celebration" data-active={active} data-testid={active ? 'stardust-celebration' : undefined} aria-hidden="true">
      <div className="stardust-aura" style={{ ...centre, width: anchor.w * 2.65, height: anchor.h * 1.6 }} />
      <div className="stardust-rays" style={{ ...centre, width: anchor.h * 2.1, height: anchor.h * 2.1 }} />
      <canvas className={active ? 'stardust-canvas' : 'stardust-canvas-idle'} ref={canvas} />
    </div>,
    document.body,
  )
}
