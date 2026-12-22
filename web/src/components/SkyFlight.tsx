import { useEffect, useRef } from 'react'

const tau = 2 * Math.PI
const colors = ['#5bcefa', '#f5a9b8', '#ffffff', '#f5a9b8', '#5bcefa']
const clamp = (n: number) => Math.max(0, Math.min(1, n))

// Cubic segments in viewport coordinates. The fourth segment crosses behind the form.
const route = [
  [0, -.06, .71],
  [2.4, .04, .69, .08, .03, .23, .13],
  [4, .36, .21, .26, .8, .11, .72],
  [5.6, -.02, .63, .14, .26, .25, .62],
  [8, .46, .7, .56, .75, .69, .39],
  [10, .82, .02, .99, .16, .94, .44],
  [12.2, .9, .69, .69, .89, .69, .58],
  [14, .69, .36, .91, .36, .89, .23],
]

function position(t: number, w: number, h: number) {
  let i = 1
  while (i < route.length - 1 && t > route[i][0]) i++
  const end = route[i]
  const start = route[i - 1]
  const u = clamp((t - start[0]) / (end[0] - start[0]))
  const v = 1 - u
  const axis = (a: number) => v ** 3 * start[start.length - 2 + a] +
    3 * v * v * u * end[1 + a] + 3 * v * u * u * end[3 + a] + u ** 3 * end[5 + a]
  return [w * axis(0), h * axis(1)]
}

function star(ctx: CanvasRenderingContext2D, x: number, y: number, r: number, angle: number, face = false) {
  ctx.save()
  ctx.translate(x, y)
  ctx.rotate(angle)
  ctx.beginPath()
  const points = face ? 10 : 8
  for (let i = 0; i < points; i++) {
    const a = i * tau / points
    const radius = i % 2 ? r * (face ? .58 : .28) : r
    ctx.lineTo(Math.sin(a) * radius, -Math.cos(a) * radius)
  }
  ctx.closePath()
  if (face) {
    ctx.lineJoin = 'round'
    ctx.lineWidth = 7
    ctx.strokeStyle = '#fff'
    ctx.stroke()
    ctx.lineWidth = 4
    ctx.strokeStyle = '#efac53'
    ctx.stroke()
    const glow = ctx.createLinearGradient(0, -r, 0, r)
    glow.addColorStop(0, '#fffbc2')
    glow.addColorStop(1, '#ffc04f')
    ctx.fillStyle = glow
  }
  ctx.fill()
  if (face) {
    ctx.fillStyle = '#734757'
    for (const dx of [-1, 1]) {
      ctx.beginPath()
      ctx.ellipse(dx * 5, 0, 1.6, 2.5, 0, 0, tau)
      ctx.fill()
    }
    ctx.beginPath()
    ctx.arc(0, 2, 2.5, 0, Math.PI)
    ctx.strokeStyle = '#734757'
    ctx.lineWidth = 1.5
    ctx.stroke()
  }
  ctx.restore()
}

// A V-shaped relay opens as the messenger reaches the fourth waypoint.
function relay(ctx: CanvasRenderingContext2D, t: number, w: number, h: number) {
  const scale = clamp((t - 4.25) * 1.6) * clamp((7.1 - t) * 1.6)
  if (!scale) return
  ctx.save()
  ctx.translate(.25 * w, .62 * h)
  ctx.scale(scale, scale)
  ctx.fillStyle = '#ffffffb0'
  ctx.strokeStyle = '#fff'
  ctx.lineWidth = 3
  ctx.beginPath()
  ctx.arc(0, 0, 42, 0, tau)
  ctx.fill()
  ctx.stroke()
  ctx.fillStyle = '#347de6'
  ctx.beginPath()
  ctx.moveTo(-27, -18)
  ctx.lineTo(-11, -18)
  ctx.lineTo(0, 6)
  ctx.lineTo(16, -25)
  ctx.lineTo(30, -25)
  ctx.lineTo(4, 25)
  ctx.lineTo(-5, 25)
  ctx.fill()
  for (let i = 0; i < 5; i++) {
    const a = t * 2 + i * tau / 5
    ctx.strokeStyle = colors[i]
    ctx.lineWidth = 5
    ctx.beginPath()
    ctx.arc(0, 0, 52, a, a + 1)
    ctx.stroke()
  }
  ctx.restore()
}

function wings(ctx: CanvasRenderingContext2D, t: number, x: number, y: number) {
  const growth = clamp((t - 5.6) * 2.5)
  if (!growth) return
  for (const side of [-1, 1]) {
    ctx.save()
    ctx.translate(x, y)
    ctx.scale(side * growth * (.72 + .28 * Math.sin(t * 11)), growth)
    ctx.rotate(.12 * Math.cos(t * 11))
    ctx.lineWidth = 3
    ctx.strokeStyle = 'white'
    ctx.fillStyle = '#ffadc7'
    ctx.beginPath()
    ctx.moveTo(6, 0)
    ctx.bezierCurveTo(53, -14, 48, 47, 24, 29)
    ctx.closePath()
    ctx.fill()
    ctx.stroke()
    ctx.fillStyle = '#68d6ff'
    ctx.beginPath()
    ctx.moveTo(7, 6)
    ctx.bezierCurveTo(26, -39, 75, -56, 55, -13)
    ctx.quadraticCurveTo(49, 6, 7, 6)
    ctx.fill()
    ctx.stroke()
    ctx.fillStyle = 'white'
    ctx.beginPath()
    ctx.ellipse(43, -17, 5, 10, .75, 0, tau)
    ctx.fill()
    ctx.restore()
  }
}

function draw(ctx: CanvasRenderingContext2D, t: number, w: number, h: number) {
  ctx.clearRect(0, 0, w, h)
  if (t > 16.4) return
  relay(ctx, t, w, h)
  const [x, y] = position(t, w, h)
  // Sample the same flight at earlier times so ribbons stay attached at any frame rate.
  const tail = Array.from({ length: 42 }, (_, i) => position(t - i * .021, w, h))
  ctx.lineCap = 'round'
  for (let i = tail.length - 2; i >= 0; i--) {
    const [a, b] = tail[i]
    const [c, d] = tail[i + 1]
    const normal = Math.atan2(d - b, c - a) + Math.PI / 2
    const scale = (1 - i / tail.length) * clamp((14.7 - t) * 1.5)
    ctx.globalAlpha = .85 * scale
    ctx.lineWidth = 4 * scale + .2
    colors.forEach((color, j) => {
      const offset = (j - 2) * 3.6 * scale
      const dx = Math.cos(normal) * offset
      const dy = Math.sin(normal) * offset
      ctx.strokeStyle = color
      ctx.beginPath()
      ctx.moveTo(a + dx, b + dy)
      ctx.lineTo(c + dx, d + dy)
      ctx.stroke()
    })
    if (i % 3 === 0) {
      ctx.fillStyle = '#fff'
      star(ctx, a + Math.sin(i * 9) * i, b + Math.cos(i * 3) * i, 2 + i % 5, t * 3 + i)
    }
  }
  if (t < 14) {
    ctx.globalAlpha = 1
    wings(ctx, t, x, y)
    ctx.shadowColor = '#ffea97'
    ctx.shadowBlur = 18
    star(ctx, x, y, 18, .32 * Math.sin(t * 5), true)
    ctx.shadowBlur = 0
  } else {
    const age = t - 14
    for (let i = 0; i < 62; i++) {
      const angle = i * 2.4
      const reach = (40 + (i * 73 % 124)) * (1 - Math.exp(-age * 2.6))
      ctx.globalAlpha = clamp(1 - age / (1.4 + i % 6 * .2))
      ctx.fillStyle = i % 2 ? '#fff' : colors[i % colors.length]
      star(ctx, x + Math.cos(angle) * reach, y + Math.sin(angle) * reach + 48 * age ** 2, 3 + i % 8, angle + age * 3)
    }
  }
  ctx.globalAlpha = 1
}

export function SkyFlight({ typing }: { typing: boolean }) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const slow = useRef(typing)
  useEffect(() => { slow.current = typing }, [typing])

  useEffect(() => {
    const el = canvas.current!
    const ctx = el.getContext('2d')
    const login = el.closest<HTMLElement>('.sg-login')
    const logo = login?.querySelector<SVGSVGElement>('.sky-music-box svg')
    const note = login?.querySelector<HTMLElement>('.sky-note')
    const plane = el.parentElement?.querySelector<SVGSVGElement>('.sky-plane')
    if (!ctx || !plane) return
    const motion = matchMedia('(prefers-reduced-motion: reduce), (max-width: 960px)')
    let frame = 0, previous = 0, time = 1, speed = 1
    let w = 0, h = 0
    const resize = () => {
      w = el.clientWidth
      h = el.clientHeight
      const ratio = Math.min(devicePixelRatio, 2)
      el.width = w * ratio
      el.height = h * ratio
      ctx.setTransform(ratio, 0, 0, ratio, 0, 0)
    }
    const tick = (now: number) => {
      frame = requestAnimationFrame(tick)
      const dt = Math.min(.05, (now - previous) / 1000)
      if (dt < 1 / 60 - .001) return
      previous = now
      speed += ((slow.current ? .35 : 1) - speed) * dt * 4
      time = (time + dt * speed) % 18
      draw(ctx, time, w, h)
      if (time >= 14 && time < 16.4 && logo && note) {
        // Resolve the real target only during delivery, including short windows and error states.
        const box = logo.getBoundingClientRect()
        const progress = clamp((time - 14) / 1.55)
        const x = w * .89 + (box.x + box.width / 2 - w * .89) * progress
        const y = h * .23 + (box.y + box.height / 2 - h * .23) * progress - 65 * Math.sin(progress * Math.PI)
        note.style.transform = `translate3d(${x}px, ${y}px, 0) translate(-50%, -50%) scale(${1 - progress ** 8})`
        note.hidden = progress === 1
        if (progress === 1 && !logo.classList.contains('sky-arrival')) logo.classList.add('sky-arrival')
      } else {
        if (note && !note.hidden) note.hidden = true
        logo?.classList.remove('sky-arrival')
      }
      // Bank into the turn, trail the star and settle back after the burst.
      const chase = clamp((time - 7) / 2) * clamp((16.5 - time) / 2.5)
      const [x, y] = position(time - .75, w, h)
      const dx = (x - w * .82) * .17 * chase
      const dy = (y - h * .4) * .32 * chase + Math.sin(time * 1.8) * 11
      plane.style.transform = `translate(${dx}px, ${dy}px) rotate(${chase * Math.cos(time * 1.65) * 7}deg)`
    }
    const start = () => {
      cancelAnimationFrame(frame)
      plane.style.transform = ''
      if (note) note.hidden = true
      logo?.classList.remove('sky-arrival')
      resize()
      if (!motion.matches && !document.hidden) frame = requestAnimationFrame(tick)
    }
    start()
    window.addEventListener('resize', resize)
    motion.addEventListener('change', start)
    document.addEventListener('visibilitychange', start)
    return () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('resize', resize)
      motion.removeEventListener('change', start)
      document.removeEventListener('visibilitychange', start)
    }
  }, [])
  return <canvas className="sky-flight" ref={canvas} />
}
