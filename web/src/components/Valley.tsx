import { useEffect, useRef } from 'react'

const towers = [
  [540, 801, .34], [430, 748, .52], [283, 704, .77], [105, 649, 1.19],
  [1177, 770, .35], [1290, 700, .49], [1408, 648, .71], [1556, 628, .95],
]
const stripes = ['#5bcefa', '#f5a9b8', '#fff']

// Keep the flag colors outside the night sky's luminosity blend.
function Flags() {
  return (
    <svg className="sky-flags" viewBox="0 0 1600 950" preserveAspectRatio="none">
      {towers.map(([x, y, scale]) => (
        <g key={x} transform={`translate(${x} ${y - 129 * scale}) scale(${scale})`}>
          <g className="sky-windows">
            {[-27, 0, 12, 24].map(x => <rect key={x} x={x - 3} y={78} width="6" height="15" rx="3" />)}
          </g>
          {stripes.map((fill, i) => (
            <path key={fill} fill={fill} d={`M0 ${8 * i}c15 -8 25 8 42 0V24c-17 8-27-8-42 0Z`} />
          ))}
        </g>
      ))}
    </svg>
  )
}

// A single painted background. Keep the same brush strokes across resizes and
// leave the two travellers on their own moving layers.
function paint(c: CanvasRenderingContext2D) {
  let seed = 2718
  const rand = () => (seed = seed * 16807 % 2147483647) / 2147483647
  const pick = (colors: string[]) => colors[Math.floor(rand() * colors.length)]
  const gradient = (top: number, bottom: number, ...colors: string[]) => {
    const g = c.createLinearGradient(0, top, 0, bottom)
    colors.forEach((color, i) => g.addColorStop(i / (colors.length - 1), color))
    return g
  }
  type Paint = string | CanvasGradient
  function dab(fill: Paint, x: number, y: number, rx: number, ry = rx, angle = 0) {
    c.beginPath()
    c.ellipse(x, y, rx, ry, angle, 0, 2 * Math.PI)
    c.fillStyle = fill
    c.fill()
  }
  function shape(fill: Paint, ...xy: number[]) {
    c.beginPath()
    for (let i = 0; i < xy.length; i += 2) c.lineTo(xy[i], xy[i + 1])
    c.fillStyle = fill
    c.fill()
  }

  c.fillStyle = gradient(0, 700, '#238dd5', '#59bff2', '#a4def6', '#feefd0')
  c.fillRect(0, 0, 1600, 950)
  const light = c.createRadialGradient(1120, 270, 0, 1120, 270, 640)
  light.addColorStop(0, '#fffbd6aa')
  light.addColorStop(1, '#fffad600')
  c.fillStyle = light
  c.fillRect(0, 0, 1600, 800)
  for (let i = 0; i < 70; ++i) {
    const x = rand() * 1600, y = rand() * 570
    dab('#fffef327', x, y, 10 + rand() * 125, .4 + rand() * 2, -.16 + y * .00026)
  }

  // Cumulus groups, rim-lit from above, with short translucent strokes underneath.
  function cloud(x: number, y: number, size: number, flip = 1) {
    c.save()
    c.translate(x, y)
    c.scale(size * flip, size)
    const puffs = [[-175, -54, 87], [-102, -94, 108], [-20, -165, 100],
      [55, -120, 78], [124, -69, 63], [191, -54, 36], [220, -27, 34], [272, -21, 18]]
    const shade = gradient(-240, 20, '#fffeed', '#fffcf0', '#e1f4ff', '#a6d6f1')
    for (const [px, py, r] of puffs) {
      dab(shade, px, py, r)
      for (let i = 0; i < 45; i++) {
        const a = Math.PI + rand() * Math.PI
        const u = px + Math.cos(a) * r, v = py + Math.sin(a) * r
        const s = r * (.015 + rand() ** 3 * .28)
        dab(shade, u, v, s * 1.3, s)
        dab('#fffef5', u, v - s * .83, s, s * .36)
      }
    }
    for (const [px, py, r] of puffs) {
      for (let i = 0; i < 40; i++) {
        const s = r * rand() ** 2 * .49
        const u = px + (rand() - .5) * r * 2, v = py + rand() * r * .96
        dab(pick(['#9dc9ec29', '#82bcdf20', '#fffbe93d']), u, v, s, s * .76)
      }
    }
    for (let i = 0; i < 120; i++) {
      dab(pick(['#fffef28a', '#b7def683']), rand() * 610 - 265, rand() * 49 - 20,
        rand() * 96, rand() ** 3 * 10, -.04)
    }
    c.restore()
  }
  cloud(-5, 346, 1.21)
  cloud(1606, 340, 1.04, -1)
  cloud(964, 237, .27)
  cloud(475, 320, .28, -1)
  cloud(1260, 565, 1.19, -1)
  cloud(1540, 524, .95)
  cloud(280, 532, .82)
  cloud(-48, 512, 1.32)
  cloud(759, 551, .69)
  for (let i = 0; i < 22; i++) {
    const x = 1360 + rand() * 330
    shape('#fffbb511', x, 0, x + rand() * 82, 0, x - 670, 742, x - 920, 790)
  }

  // Each ridge is sampled again to add broken brush edges and foliage.
  function ridge(heights: number[], color: Paint, texture: string[], size: number) {
    const step = 1600 / (heights.length - 1)
    function edge(x: number) {
      const i = Math.min(Math.floor(x / step), heights.length - 2)
      return heights[i] + (heights[i + 1] - heights[i]) * (x / step - i)
        + 6 * Math.sin(x / 21) + 3 * Math.sin(x / 8) + 1.4 * Math.sin(x / 3)
    }
    const line = []
    for (let x = 0; x <= 1600; x += 2) line.push(x, edge(x) - rand() * 4)
    shape(color, ...line, 1600, 960, 0, 960)
    for (let i = 0; i < 1600; i++) {
      const x = rand() * 1600, y = edge(x) + rand() ** 3 * size * 10
      const r = rand() * size
      dab(pick(texture), x, y, r * 1.6, r * .83, -.53)
    }
  }
  ridge([450, 502, 465, 482, 535, 522, 580, 520, 470, 525, 505, 470, 438],
    gradient(446, 646, '#85b8d4', '#d7e6d7'), ['#ffffff24', '#477bb721'], 6)
  ridge([487, 564, 514, 573, 550, 610, 581, 556, 576, 532, 569, 480, 540],
    gradient(510, 680, '#4c93ba', '#9ed2dc'), ['#abd3da55', '#346c9a36'], 8)
  ridge([548, 618, 569, 620, 640, 631, 666, 612, 589, 572, 599, 523],
    gradient(576, 708, '#418aa0', '#83c2b7'), ['#a6ded143', '#275d8c33'], 9)

  c.fillStyle = gradient(665, 950, '#fffed8', '#8dd9e9', '#2685ad')
  c.fillRect(0, 665, 1600, 310)
  for (let i = 0; i < 770; i++) {
    dab(pick(['#ffffff96', '#2384bd49', '#fffac774']), rand() * 1600, 666 + rand() * 284, rand() * 32, rand() * 1.7)
  }
  ridge([558, 602, 646, 690, 725, 803, 866, 809, 721, 642, 605, 583, 543],
    gradient(584, 766, '#246a78', '#67b2a0'), ['#144f7152', '#a3d27163'], 13)
  function tower(x: number, y: number, scale: number) {
    c.save()
    c.translate(x, y)
    c.scale(scale, scale)
    shape('#425663', -44, 61, -34, -25, 35, -23, 44, 55)
    shape('#949985', -8, 56, -6, -23, 35, -23, 44, 55)
    shape('#ebc98c', -39, -25, 40, -25, 40, -19, -39, -19)
    shape('#59646b', -33, -63, 34, -63, 34, -25, -33, -25)
    shape('#edcea2', -7, -63, 34, -63, 34, -25, -7, -25)
    for (const u of [-27, -17, 0, 12, 24]) {
      dab('#303948', u, -46, 3.6, 6)
      c.fillStyle = '#303948'
      c.fillRect(u - 3.6, -46, 7.2, 11)
    }
    for (const u of [-24, 4, 23]) c.fillRect(u, -6, 5, 10)
    const roof = new Path2D('M-49 -73Q-26 -67 -17 -87H16Q25 -70 49 -73L40 -62L-7 -57L-41 -61Z')
    c.fillStyle = '#263e51'
    c.fill(roof)
    shape('#637a81', -7, -61, 7, -84, 16, -86, 38, -70, 48, -73, 39, -65)
    shape('#f8d090', -45, -74, -20, -82, -17, -89, 19, -89, 25, -80, 15, -85, -16, -85, -21, -79)
    c.fillStyle = '#4f4853'
    c.fillRect(-2, -129, 2.8, 42)
    c.restore()
  }

  // The wall recedes into the mist. Depth controls both masonry and tower size.
  function wall(points: number[][]) {
    for (let i = 1; i < points.length; i++) {
      const [x, y, s] = points[i - 1], [u, v, t] = points[i]
      shape('#495e66', x, y, u, v, u, v + 64 * t, x, y + 64 * s)
      shape('#c6ac85', x, y, u, v, u, v + 10 * t, x, y + 10 * s)
      const n = Math.ceil(Math.hypot(u - x, v - y) / ((s + t) * 9))
      for (let j = 0; j < n; j++) {
        const a = x + (u - x) * j / n, b = y + (v - y) * j / n, k = s + (t - s) * j / n
        c.fillStyle = '#52616a'
        c.fillRect(a, b - 6 * k, 10 * k, 10 * k)
        c.fillStyle = '#f4d190'
        c.fillRect(a, b - 6 * k, 10 * k, 2 * k)
        c.fillStyle = '#86908a77'
        c.fillRect(a, b + (12 + rand() * 30) * k, 9 * k, 3 * k)
      }
    }
  }
  ridge([639, 681, 698, 735, 759, 808, 888, 979, 986, 862, 792, 789, 752, 694, 640, 687, 624],
    gradient(640, 845, '#79af58', '#2b7968', '#1f5961'), ['#28696099', '#d6e97454', '#466e5599'], 15)
  shape('#4c8856', 415, 754, 540, 805, 636, 810, 686, 854, 710, 938, 456, 887)
  shape('#428362', 1055, 820, 1097, 778, 1145, 770, 1173, 821, 1100, 890)
  wall([[0, 629, 1.25], [146, 654, 1], [228, 697, .82], [312, 706, .7],
    [376, 754, .58], [432, 748, .48], [475, 763, .42], [544, 803, .32], [644, 811, .19]])
  wall([[1097, 777, .22], [1168, 771, .33], [1295, 698, .48], [1332, 705, .52],
    [1410, 649, .66], [1480, 666, .77], [1600, 609, 1]])

  for (const [x, y, scale] of towers) tower(x, y, scale)

  // Ground the near wall in shrubs and let the last watchtowers disappear into haze.
  for (let i = 0; i < 1800; i++) {
    const left = rand() < .5
    const x = left ? rand() * 665 : 1070 + rand() * 530
    const y = left ? 696 + x * .21 : 796 - (x - 1070) * .22
    const r = 3 + rand() * 11
    dab(pick(['#34755e', '#448250', '#589a52', '#8fb44d']), x, y + rand() * 45, r * 1.2, r * .69, -.52)
  }
  const mist = c.createRadialGradient(813, 724, 130, 813, 724, 760)
  mist.addColorStop(0, '#caebf9af')
  mist.addColorStop(.72, '#abdfe92d')
  mist.addColorStop(1, '#66cdec00')
  c.fillStyle = mist
  c.fillRect(0, 0, 1600, 950)

  const bank = (x: number) => 922 - 225 * ((x - 800) / 800) ** 2 + 17 * Math.sin(x / 66)
  for (let i = 0; i < 2150; i++) {
    const x = rand() * 1600, y = bank(x) + rand() * 120, r = 3 + rand() * 26
    const color = pick(['#134955', '#1a6153', '#32755b', '#286653'])
    dab(color, x, y, r * 1.3, r)
    for (let j = 0; j < 7; j++)
      dab(pick(['#bbd95188', '#76b64199', '#cade6366']), x + (rand() - .4) * r * 2, y - r * rand(), rand() * r * .49, rand() * r * .25, -.54)
  }
  // Windblown grass and wildflowers frame the lower edge.
  for (let i = 0; i < 2400; i++) {
    const x = rand() * 1600, y = bank(x) + 20 + rand() * 232
    const h = 5 + rand() ** 2 * 88, u = x + h * (rand() - .25)
    shape(pick(['#144f48', '#548736', '#a9c844', '#e1db62', '#76aa32']), x - 3, y, u, y - h, x + 4, y)
    if (rand() > .12) continue
    const r = 2 + rand() ** 2 * 10
    const color = pick(['#fffbe4', '#fffbe4', '#ffca32', '#ff7960'])
    for (let j = 0; j < 6; j++) {
      const a = j * Math.PI / 3
      dab(color, u + Math.cos(a) * r * .57, y - h + Math.sin(a) * r * .45, r * .57, r * .29, a)
    }
    dab('#ed9528', u, y - h, r * .36, r * .28)
  }

  const grain = document.createElement('canvas')
  grain.width = grain.height = 160
  const brush = grain.getContext('2d')!
  const patch = brush.createImageData(160, 160)
  for (let i = 0; i < patch.data.length; i += 4) {
    patch.data.fill(rand() * 255, i, i + 3)
    patch.data[i + 3] = 15
  }
  brush.putImageData(patch, 0, 0)
  c.fillStyle = c.createPattern(grain, 'repeat')!
  c.fillRect(0, 0, 1600, 950)
}

export function Valley() {
  const ref = useRef<HTMLCanvasElement>(null)
  useEffect(() => {
    const c = ref.current?.getContext('2d')
    if (!c) return
    c.setTransform(1.5, 0, 0, 1.5, 0, 0)
    paint(c)
  }, [])
  return (
    <>
      <canvas ref={ref} className="sky-valley" width="2400" height="1425" />
      <Flags />
    </>
  )
}
