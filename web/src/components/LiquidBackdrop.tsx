import { useLayoutEffect, useRef } from 'react'

// Pure-code macOS 26/27 Liquid Glass procedural wallpaper rendered once onto a
// static <canvas> (no PNG asset, zero animation loop). dom-snapshot.ts natively
// samples HTMLCanvasElement via ctx.drawImage for WebGL2 bezel refraction.
function paintMacOSLiquidWallpaper(canvas: HTMLCanvasElement) {
  const vw = Math.max(window.innerWidth || 1440, 320)
  const vh = Math.max(window.innerHeight || 900, 320)
  const dpr = Math.min(window.devicePixelRatio || 1, 1.5)
  const scale = Math.min(dpr, 1920 / vw, 1200 / vh)
  const w = Math.max(1, Math.round(vw * scale))
  const h = Math.max(1, Math.round(vh * scale))
  if (canvas.width !== w || canvas.height !== h) {
    canvas.width = w
    canvas.height = h
  }
  const ctx = canvas.getContext('2d', { alpha: false })
  if (!ctx) return

  // 1. Airy daylight sky-to-pearl base gradient (keeps dark UI ink ultra crisp)
  const base = ctx.createLinearGradient(0, 0, w * 0.92, h)
  base.addColorStop(0.0, '#cfe6ff')
  base.addColorStop(0.32, '#e6f2ff')
  base.addColorStop(0.64, '#d9e9ff')
  base.addColorStop(1.0, '#c6dcff')
  ctx.fillStyle = base
  ctx.fillRect(0, 0, w, h)

  // 2. Large atmospheric color blooms (glacier cyan, sunlit pearl, iris violet, deep azure)
  const blooms: Array<[number, number, number, Array<[number, string]>]> = [
    [0.08, 0.14, 0.62, [[0, 'rgba(130, 204, 255, 0.62)'], [0.55, 'rgba(176, 224, 255, 0.24)'], [1, 'rgba(176, 224, 255, 0)']]],
    [0.92, 0.08, 0.56, [[0, 'rgba(255, 232, 214, 0.68)'], [0.48, 'rgba(252, 214, 228, 0.30)'], [1, 'rgba(252, 214, 228, 0)']]],
    [0.14, 0.96, 0.68, [[0, 'rgba(24, 102, 242, 0.78)'], [0.46, 'rgba(66, 144, 255, 0.42)'], [1, 'rgba(66, 144, 255, 0)']]],
    [0.78, 0.76, 0.60, [[0, 'rgba(146, 134, 255, 0.44)'], [0.52, 'rgba(196, 152, 248, 0.24)'], [1, 'rgba(196, 152, 248, 0)']]],
    [0.95, 0.92, 0.54, [[0, 'rgba(255, 192, 216, 0.56)'], [0.55, 'rgba(220, 178, 252, 0.24)'], [1, 'rgba(220, 178, 252, 0)']]],
    [0.52, 0.44, 0.52, [[0, 'rgba(255, 255, 255, 0.52)'], [0.65, 'rgba(240, 248, 255, 0.16)'], [1, 'rgba(240, 248, 255, 0)']]],
  ]
  const diag = Math.hypot(w, h)
  for (const [cx, cy, r, stops] of blooms) {
    const g = ctx.createRadialGradient(w * cx, h * cy, 0, w * cx, h * cy, diag * r)
    for (const [pos, color] of stops) g.addColorStop(pos, color)
    ctx.fillStyle = g
    ctx.fillRect(0, 0, w, h)
  }

  // 3. Subtle upper frosted veil arc for gentle top-area refraction curvature
  ctx.save()
  ctx.beginPath()
  ctx.moveTo(-w * 0.05, h * 0.42)
  ctx.bezierCurveTo(w * 0.28, h * 0.22, w * 0.64, h * 0.28, w * 1.05, h * 0.04)
  ctx.lineTo(w * 1.05, -h * 0.05)
  ctx.lineTo(-w * 0.05, -h * 0.05)
  ctx.closePath()
  const veil = ctx.createLinearGradient(0, 0, w * 0.65, h * 0.45)
  veil.addColorStop(0, 'rgba(255, 255, 255, 0.36)')
  veil.addColorStop(0.6, 'rgba(235, 246, 255, 0.14)')
  veil.addColorStop(1, 'rgba(255, 255, 255, 0)')
  ctx.fillStyle = veil
  ctx.fill()
  ctx.restore()

  // 4. Sculpted back liquid-glass fold (deep azure -> periwinkle -> rose mist)
  ctx.save()
  ctx.beginPath()
  ctx.moveTo(-w * 0.06, h * 0.86)
  ctx.bezierCurveTo(w * 0.24, h * 0.58, w * 0.58, h * 0.72, w * 1.06, h * 0.22)
  ctx.lineTo(w * 1.06, h * 1.06)
  ctx.lineTo(-w * 0.06, h * 1.06)
  ctx.closePath()
  const fold1 = ctx.createLinearGradient(w * 0.04, h * 0.92, w * 0.98, h * 0.26)
  fold1.addColorStop(0.0, 'rgba(26, 108, 246, 0.62)')
  fold1.addColorStop(0.36, 'rgba(92, 152, 255, 0.44)')
  fold1.addColorStop(0.68, 'rgba(156, 148, 255, 0.38)')
  fold1.addColorStop(1.0, 'rgba(248, 198, 224, 0.42)')
  ctx.fillStyle = fold1
  ctx.fill()

  // Specular light rim along the fold1 crest
  ctx.beginPath()
  ctx.moveTo(-w * 0.06, h * 0.86)
  ctx.bezierCurveTo(w * 0.24, h * 0.58, w * 0.58, h * 0.72, w * 1.06, h * 0.22)
  const rim1 = ctx.createLinearGradient(0, h * 0.86, w, h * 0.22)
  rim1.addColorStop(0, 'rgba(180, 228, 255, 0.2)')
  rim1.addColorStop(0.35, 'rgba(255, 255, 255, 0.72)')
  rim1.addColorStop(0.72, 'rgba(255, 240, 250, 0.84)')
  rim1.addColorStop(1, 'rgba(255, 232, 212, 0.35)')
  ctx.strokeStyle = rim1
  ctx.lineWidth = Math.max(2, h * 0.0055)
  ctx.stroke()
  ctx.lineWidth = Math.max(8, h * 0.022)
  ctx.globalAlpha = 0.26
  ctx.stroke()
  ctx.restore()

  // 5. Middle iridescent prism glass wave
  ctx.save()
  ctx.beginPath()
  ctx.moveTo(-w * 0.06, h * 0.74)
  ctx.bezierCurveTo(w * 0.22, h * 0.64, w * 0.54, h * 0.84, w * 1.06, h * 0.40)
  ctx.lineTo(w * 1.06, h * 1.06)
  ctx.lineTo(-w * 0.06, h * 1.06)
  ctx.closePath()
  const fold2 = ctx.createLinearGradient(w * 0.08, h * 0.68, w * 0.96, h * 0.88)
  fold2.addColorStop(0.0, 'rgba(34, 126, 252, 0.56)')
  fold2.addColorStop(0.32, 'rgba(104, 184, 255, 0.34)')
  fold2.addColorStop(0.64, 'rgba(176, 152, 255, 0.36)')
  fold2.addColorStop(1.0, 'rgba(255, 198, 222, 0.46)')
  ctx.fillStyle = fold2
  ctx.fill()

  ctx.beginPath()
  ctx.moveTo(-w * 0.06, h * 0.74)
  ctx.bezierCurveTo(w * 0.22, h * 0.64, w * 0.54, h * 0.84, w * 1.06, h * 0.40)
  const rim2 = ctx.createLinearGradient(0, h * 0.74, w, h * 0.40)
  rim2.addColorStop(0, 'rgba(176, 232, 255, 0.45)')
  rim2.addColorStop(0.42, 'rgba(255, 255, 255, 0.82)')
  rim2.addColorStop(0.76, 'rgba(246, 224, 255, 0.78)')
  rim2.addColorStop(1, 'rgba(255, 236, 226, 0.4)')
  ctx.strokeStyle = rim2
  ctx.lineWidth = Math.max(1.8, h * 0.004)
  ctx.stroke()
  ctx.lineWidth = Math.max(10, h * 0.026)
  ctx.globalAlpha = 0.20
  ctx.stroke()
  ctx.restore()

  // 6. Foreground crystalline aqua-cobalt bottom wave
  ctx.save()
  ctx.beginPath()
  ctx.moveTo(-w * 0.04, h * 0.96)
  ctx.bezierCurveTo(w * 0.26, h * 0.78, w * 0.68, h * 0.90, w * 1.06, h * 0.64)
  ctx.lineTo(w * 1.06, h * 1.06)
  ctx.lineTo(-w * 0.04, h * 1.06)
  ctx.closePath()
  const fold3 = ctx.createLinearGradient(w * 0.12, h * 0.82, w * 0.92, h)
  fold3.addColorStop(0.0, 'rgba(18, 92, 232, 0.64)')
  fold3.addColorStop(0.45, 'rgba(92, 162, 255, 0.42)')
  fold3.addColorStop(0.78, 'rgba(182, 164, 255, 0.36)')
  fold3.addColorStop(1.0, 'rgba(252, 188, 214, 0.46)')
  ctx.fillStyle = fold3
  ctx.fill()

  ctx.beginPath()
  ctx.moveTo(-w * 0.04, h * 0.96)
  ctx.bezierCurveTo(w * 0.26, h * 0.78, w * 0.68, h * 0.90, w * 1.06, h * 0.64)
  ctx.strokeStyle = 'rgba(255, 255, 255, 0.56)'
  ctx.lineWidth = Math.max(1.5, h * 0.003)
  ctx.stroke()
  ctx.restore()
}

export function LiquidBackdrop() {
  const canvasRef = useRef<HTMLCanvasElement>(null)

  useLayoutEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    paintMacOSLiquidWallpaper(canvas)
    let timer = 0
    const onResize = () => {
      window.clearTimeout(timer)
      timer = window.setTimeout(() => {
        if (canvasRef.current) paintMacOSLiquidWallpaper(canvasRef.current)
      }, 160)
    }
    window.addEventListener('resize', onResize, { passive: true })
    return () => {
      window.clearTimeout(timer)
      window.removeEventListener('resize', onResize)
    }
  }, [])

  return (
    <div className="glass-backdrop" aria-hidden="true">
      <canvas ref={canvasRef} className="size-full block" />
    </div>
  )
}
