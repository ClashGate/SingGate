import { memo, useId } from 'react'
import { useThemeMode } from '../lib/theme-context'

export type VersionPhase = 'idle' | 'checking' | 'available' | 'installing' | 'reconnecting' | 'success' | 'partial' | 'failed' | 'timeout'
export type Health = 'ok' | 'warn' | 'bad'

// The orbit and its satellites stay inside the same frame in all themes.
export const StatusArt = memo(function StatusArt({ health }: { health: Health }) {
  const id = useId()
  const theme = useThemeMode()
  const running = health === 'ok'
  return (
    <svg className="metric-art core-art" viewBox="-68 -68 136 136" aria-hidden fill="none">
      <defs>
        <radialGradient id={id} cx=".32" cy=".17" r=".88">
          <stop stopColor="var(--shine)" />
          <stop offset=".52" stopColor="var(--pigment)" />
          <stop offset="1" stopColor="var(--depth)" />
        </radialGradient>
        <linearGradient id={id+'-rim'} x2=".2" y2="1">
          <stop stopColor="white" stopOpacity=".94" />
          <stop offset=".56" stopColor="white" stopOpacity=".07" />
          <stop offset="1" stopColor="var(--shine)" stopOpacity=".68" />
        </linearGradient>
      </defs>
      {theme === 'liquid' ? <g className="core-bubbles" stroke="white" strokeWidth="1.5" fill={`url(#${id})`}>
        <circle cx="-44" cy="26" r="9" />
        <circle cx="43" cy="-33" r="12" />
        <circle cx="49" cy="10" r="5" />
      </g> : <>
        <circle r="48" stroke="currentColor" opacity=".18"/>
        <circle r="56" stroke="currentColor" strokeDasharray="1 4.5" opacity=".48" strokeWidth="3"/>
      </>}
      {theme === 'dark' ? <>
        <g className="core-scan">
          <path d="M0 0V-55A55 55 0 0 0-55 0Z" fill={`url(#${id})`} opacity=".23"/>
          <path d="M0 0V-55" stroke="var(--shine)" strokeWidth="2"/>
        </g>
        <circle r="39" stroke="currentColor" strokeOpacity=".6"/>
        <circle r="33" fill={`url(#${id})`} opacity=".22"/>
      </> : <>
        <circle className="core-halo" r="42" fill="currentColor" opacity=".13"/>
        <g className="core-gem">
          <circle r="36" fill={`url(#${id})`} />
          <circle r="35" stroke={`url(#${id}-rim)`} strokeWidth="2" />
          <ellipse cy="-16" rx="26" ry="16" fill={`url(#${id}-rim)`} opacity=".46" />
          <path d="M-20 20Q0 38 20 20" stroke="var(--shine)" opacity=".5" strokeWidth="2"/>
        </g>
      </>}
      {theme !== 'liquid' && <g className="core-orbit">
        <path d="M-48 0A48 48 0 0 1 0-48" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round"/>
        <circle cy="-48" r="5" fill="var(--pigment)" stroke="var(--rim)" strokeWidth="2"/>
        <circle cy="48" r="3.5" fill="currentColor"/>
      </g>}
      <g stroke={theme === 'dark' ? 'var(--shine)' : 'white'} strokeWidth="4" strokeLinecap="round" strokeLinejoin="round">
        {running ? <>
          <path d="M-23 1h10l6-13 9 26 7-19 4 6h10" />
          <path className="core-beat" d="M-23 1h10l6-13 9 26 7-19 4 6h10" pathLength="100" strokeDasharray="15 85" />
        </> : <path d="M0 -14V4 M0 14v.5" strokeWidth="6" />}
      </g>
    </svg>
  )
})

// Center the stack in local coordinates. Leave room for the lift, stroke and shadow
// inside the viewBox, including when this is rendered in a scrollable dialog.
export const VersionArt = memo(function VersionArt({ phase }: { phase: VersionPhase }) {
  const id = useId()
  const theme = useThemeMode()
  const ready = phase === 'success'
  const issue = ['partial', 'timeout', 'failed'].includes(phase)
  const active = phase === 'installing' || phase === 'checking' || phase === 'available'
  const top = 'M-45 -4L-7 -23Q0 -26 7 -23L45 -4Q52 0 45 4L7 23Q0 26 -7 23L-45 4Q-52 0 -45 -4Z'
  return (
    <svg data-phase={phase} className="metric-art version-art" viewBox="-68 -68 136 136" aria-hidden fill="none" strokeLinejoin="round">
      <defs>
        <linearGradient id={id} x1=".22" y1="0" x2=".74" y2="1">
          <stop stopColor="var(--shine)" />
          <stop offset=".65" stopColor="var(--pigment)" />
          <stop offset="1" stopColor="var(--depth)" />
        </linearGradient>
        <linearGradient id={id+'-edge'}>
          <stop stopColor="var(--pigment)" />
          <stop offset=".48" stopColor="var(--depth)" />
          <stop offset=".53" stopColor="var(--pigment)" />
          <stop offset="1" stopColor="var(--shine)" />
        </linearGradient>
      </defs>
      <g className="stack-glints" stroke="currentColor" strokeLinecap="round" strokeWidth="2">
        <path d="M-48 -42v9m-4.5 -4.5h9 M47 33v6m-3 -3h6"/>
        <circle cx="38" cy="-45" r="1.5"/>
      </g>
      {[1, 0, -1].map(layer => (
        <g key={layer} transform={`translate(0 ${layer * 18 - 2})`}>
          <g className="stack-layer" data-layer={layer}>
            <path d="M-48.5 0v7q0 2 3.5 4L-7 30Q0 33 7 30L45 11q3.5 -2 3.5 -4V0Z"
              fill={`url(#${id}-edge)`} stroke="var(--depth)" strokeWidth=".65"/>
            <path d={top} fill={theme === 'dark' ? '#28244e' : `url(#${id})`} stroke="var(--rim)" strokeWidth="1.7" />
            {theme === 'dark' && <path d={top} stroke="var(--shine)" strokeOpacity=".48" transform="scale(.84)" />}
            {theme === 'dark' && <path className="stack-signal" d={top} pathLength="100" stroke="white"
              strokeDasharray="6 94" strokeWidth="2" style={{ animationDelay: `${layer * .45}s` }} />}
            {layer === -1 && <g className="stack-mark" stroke="var(--rim)" strokeWidth="4" strokeLinecap="round">
              {ready ? <path d="M-13 0l9 7L13 -7" /> : issue ? <path d="M0 -8V2M0 9v.2"/> :
                active ? <path d="M-11 0L0 -7 11 0M0 -6V9" /> :
                  <><ellipse rx="14" ry="7" strokeWidth="3" /><ellipse rx="5" ry="2.5" fill="var(--rim)" stroke="none" /></>}
            </g>}
          </g>
        </g>
      ))}
    </svg>
  )
})
