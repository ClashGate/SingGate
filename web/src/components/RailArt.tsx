import { memo } from 'react'
import { useThemeMode } from '../lib/theme-context'

type Metric = 'status' | 'version'

export type VersionPhase = 'idle' | 'checking' | 'available' | 'installing' | 'reconnecting' | 'success' | 'partial' | 'failed' | 'timeout'
export const RailArt = memo(function RailArt({ metric, phase }: { metric: Metric; phase?: VersionPhase }) {
  const theme = useThemeMode()
  return (
    <svg data-phase={phase} aria-hidden="true" className={`sg-art sg-art-${metric}`} viewBox="0 0 180 120"
      fill="none" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" focusable="false">
      {phase === 'success' ? <path d="M96 58l20 20 42-44" strokeWidth="7" /> :
        phase === 'failed' || phase === 'partial' || phase === 'timeout' ?
          <path d="M128 32v34m0 17v1" strokeWidth="8" /> :
        theme === 'liquid' ? <Liquid metric={metric} /> :
        theme === 'dark' ? <Neon metric={metric} /> : <Sleeve metric={metric} />}
    </svg>
  )
})

function Sleeve({ metric }: { metric: Metric }) {
  switch (metric) {
    case 'status':
      return <g className="vinyl">
        {Array.from({ length: 12 }, (_, i) => <circle key={i} cx="148" cy="93" r={16 + i * 4} />)}
        <path strokeWidth="5" d="M98 93a50 50 0 0 1 50-50" />
      </g>
    case 'version':
      return <g className="pages">
        {[0, 1, 2].map(i => <path key={i} style={{ animationDelay: `${i * .25}s` }}
          d={`M78 ${45 + 16 * i} l55 -28 55 28 -55 28Z`} fill="currentColor" fillOpacity=".22" />)}
      </g>
  }
}

function Neon({ metric }: { metric: Metric }) {
  switch (metric) {
    case 'status':
      return <g>
        {[18, 34, 50].map(r => <circle key={r} cx="126" cy="70" r={r} opacity=".55" />)}
        <path className="sweep" d="M126 70L126 20A50 50 0 0 0 83 45Z" fill="currentColor" fillOpacity=".36" />
        <circle cx="126" cy="70" r="4" fill="currentColor" />
      </g>
    case 'version':
      return <g className="steps">
        {[0, 1, 2, 3, 4].map(i => <path key={i} style={{ animationDelay: `${i * .22}s` }}
          d={`M102 ${89 - i * 14} l30 -15 30 15`} strokeWidth="4" />)}
      </g>
  }
}

function Liquid({ metric }: { metric: Metric }) {
  switch (metric) {
    case 'status':
      return <g className="bubbles">
        {[[110,84,27],[155,47,15],[87,33,9]].map(([cx,cy,r],i) =>
          <g key={i} style={{ animationDelay: `-${i * 1.4}s` }}>
            <circle cx={cx} cy={cy} r={r} fill="white" fillOpacity=".55" />
            <path stroke="white" strokeWidth="4" d={`M${cx-r*.7} ${cy}a${r*.7} ${r*.7} 0 0 1 ${r*.7} ${-r*.7}`} />
          </g>)}
      </g>
    case 'version':
      return <g className="prism">
        {[0,1,2].map(i => <rect key={i} x="96" y="25" width="62" height="68" rx="14"
          style={{ rotate: `${i * 12 - 12}deg` }} fill="white" fillOpacity=".36" />)}
      </g>
  }
}
