import { memo, useId } from 'react'
import { useThemeMode } from '../lib/theme-context'

export type DownloadSample = { at: number; rate: number; seconds: number }
export const traceWindow = 300_000

// Right-align samples by time, including early refreshes after panel actions.
// The endpoint is the same interval average as the number printed beside it.
export const TrafficTrace = memo(function TrafficTrace({ samples }: { samples: DownloadSample[] }) {
  const theme = useThemeMode()
  const id = useId()
  const latest = samples.at(-1)
  if (!latest) return null
  const peak = Math.max(1024, ...samples.map(s => s.rate))
  const span = Math.max(60_000, latest.at - samples[0].at)
  const points = samples.map(s => ({
    x: 170 - (latest.at - s.at) * 164 / span,
    y: 26 - 20 * s.rate / peak,
  }))
  const last = points[points.length - 1]
  // Show the measured interval even when only one poll has completed.
  if (points.length === 1) points.unshift({ x: 170 - 164 * latest.seconds * 1000 / span, y: last.y })
  const line = 'M' + points.map(p => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' L')
  const flowing = latest.rate > 0
  const duration = Math.max(1.25, 5 - Math.log2(1 + latest.rate / 1024) * .25)
  return (
    <svg className="sg-trace" aria-hidden="true" viewBox="0 0 180 32" preserveAspectRatio="none" fill="none">
      <defs>
        <linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
          <stop stopColor="currentColor" stopOpacity=".36" />
          <stop offset="1" stopColor="currentColor" stopOpacity="0" />
        </linearGradient>
      </defs>
      <path d="M6 26H170" stroke="currentColor" opacity=".28" strokeDasharray="2 5" />
      <path d={`${line} V31 H${points[0].x} Z`} fill={`url(#${id})`} />
      <path d={line} stroke="currentColor" strokeWidth="2" vectorEffect="non-scaling-stroke" strokeLinejoin="round" />
      {flowing && theme !== 'liquid' &&
        <path className="sg-flow" d={line} pathLength="100" stroke={theme === 'dark' ? 'white' : 'currentColor'}
          strokeWidth="3" strokeLinecap="round" strokeLinejoin="round"
          strokeDasharray={theme === 'dark' ? '1 24' : '14 86'} style={{ animationDuration: `${duration}s` }} />}
      <g transform={`translate(170 ${last.y})`}>
        {flowing && <circle className="sg-sample-ring" r="7" stroke="currentColor" style={{ animationDuration: `${duration}s` }} />}
        <circle r="3.5" fill="currentColor" />
      </g>
    </svg>
  )
})
