import { useEffect, useId, useState, type PointerEvent } from 'react'
import { ArrowDown, ArrowRightLeft } from 'lucide-react'
import { Panel } from './GlassPanel'
import type { TranslateMetric } from './HomeMetrics'
import type { DownloadSample } from '../lib/types'

const traceWindow = 300_000

function formatRate(rate: number) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (rate >= 1024 && i < units.length - 1) {
    rate /= 1024
    i++
  }
  return [rate.toFixed(i < 2 ? 0 : i === 2 ? 1 : 2), units[i] + '/s']
}

const endX = 314
const floorY = 46

// Interpolate only between measured points. Horizontal tangents keep each
// segment within its two endpoints, even when the sampling interval varies.
function trace(samples: DownloadSample[]) {
  const latest = samples.at(-1)
  if (!latest) return { points: [], line: '', start: 0 }
  const span = Math.min(traceWindow, Math.max(60_000, latest.at - samples[0].at + samples[0].seconds * 1000))
  const peak = Math.max(1024, ...samples.map(s => s.rate))
  const points = samples.map(s => ({
    x: endX * (1 - (latest.at - s.at) / span),
    y: floorY - 37 * s.rate / peak,
    sample: s,
  }))
  const start = Math.max(0, points[0].x - endX * samples[0].seconds * 1000 / span)
  let line = `M${start} ${points[0].y} H${points[0].x}`
  for (let i = 1; i < points.length; i++) {
    const prev = points[i - 1], next = points[i]
    const mid = (prev.x + next.x) / 2
    line += ` C${mid} ${prev.y} ${mid} ${next.y} ${next.x} ${next.y}`
  }
  return { points, line, start }
}

interface TrafficProps {
  samples?: DownloadSample[]
  total: string
  active: boolean
  t: TranslateMetric
}

export function TrafficCard({ samples, total, active, t }: TrafficProps) {
  const id = useId()
  const [cursor, setCursor] = useState<number | null>(null)
  const [expired, setExpired] = useState(false)
  useEffect(() => {
    setExpired(false)
    if (!samples?.length) return
    const timer = window.setTimeout(() => setExpired(true), 60_000)
    return () => window.clearTimeout(timer)
  }, [samples])
  const { points, line, start } = trace(expired || !active ? [] : samples ?? [])
  const last = points.at(-1)
  const selected = points.find(p => p.sample.at === cursor)
  const current = selected ?? last
  const [amount, unit] = total.split(' ')
  const [speed, speedUnit] = current ? formatRate(current.sample.rate) : []
  const flowing = last && last.sample.rate > 0 && !selected
  const duration = flowing ? Math.max(1.25, 5 - Math.log2(1 + last.sample.rate / 1024) * .25) : 0

  function inspect(e: PointerEvent<SVGSVGElement>) {
    if (!last || e.pointerType === 'touch') return
    const { left, width } = e.currentTarget.getBoundingClientRect()
    const x = (e.clientX - left) * 330 / width
    if (x < start) return setCursor(null)
    const nearest = points.reduce((a, b) => Math.abs(b.x - x) < Math.abs(a.x - x) ? b : a)
    setCursor(nearest.sample.at)
  }

  return (
    <Panel className="metric metric-traffic">
      <div className="metric-heading"><ArrowRightLeft />{t('总流量')}</div>
      <div className="metric-heading down-label">
        <ArrowDown />{selected ? new Date(selected.sample.at).toLocaleTimeString([], { hour12: false }) : t('下行速度')}
      </div>
      <strong className="metric-main" dir="ltr">{amount} <small>{unit}</small></strong>
      <bdi className="down-value" dir="ltr" title={current && t('最近 {n} 秒的平均速度', { n: current.sample.seconds })}>
        {current ? <>{speed} <small>{speedUnit}</small></> : <span className="sampling">{active && !expired ? t('采样中') : '—'}</span>}
      </bdi>
      <svg className="download-trace" viewBox="0 0 330 56" preserveAspectRatio="none"
        onPointerMove={inspect} onPointerLeave={() => setCursor(null)} aria-hidden fill="none">
        <defs>
          <linearGradient id={id} x2="0" y2="1">
            <stop stopColor="currentColor" stopOpacity=".32" />
            <stop offset="1" stopColor="currentColor" stopOpacity="0" />
          </linearGradient>
        </defs>
        <path d="M0 46H330 M0 26H330 M0 6H330" stroke="currentColor" opacity=".19" strokeDasharray="1 4" />
        {current ? <>
          <path d={`${line} V56 H${start} Z`} fill={`url(#${id})`} />
          <path d={line} stroke="currentColor" strokeWidth="2" vectorEffect="non-scaling-stroke"/>
          {flowing && <path className="trace-light" d={line} pathLength="100" strokeWidth="3.5"
            strokeLinecap="round" style={{ animationDuration: `${duration}s` }} />}
          {selected && <path stroke="currentColor" opacity=".55" strokeDasharray="3 2" d={`M${current.x} 0V56`} />}
          <g transform={`translate(${current.x} ${current.y})`}>
            {flowing && <circle className="trace-halo" r="8" fill="currentColor" opacity=".24" />}
            <circle r="4" fill="currentColor" stroke="var(--rim)" strokeWidth="1.6"/>
          </g>
        </> : <path className={active && !expired ? 'trace-wait' : 'trace-empty'} d="M0 46H330" stroke="currentColor" strokeWidth="2" />}
      </svg>
    </Panel>
  )
}
