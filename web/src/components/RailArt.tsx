import { memo } from 'react'

// Decorative linework only. No sampled data or per-frame React updates.
export const RailArt = memo(function RailArt({ motif }: { motif: 'record' | 'wave' | 'layers' }) {
  return (
    <svg aria-hidden="true" className={`sg-art sg-art-${motif}`} viewBox="0 0 180 120"
      fill="none" stroke="currentColor" strokeWidth="1.1" focusable="false">
      <g>
        {Array.from({ length: 13 }, (_, i) => {
          if (motif === 'record') {
            return <circle key={i} cx="148" cy="93" r={16 + i * 4} strokeWidth={i % 4 === 0 ? 2 : 1} />
          }
          if (motif === 'wave') {
            return <path key={i} d={`M-8 ${80 + i * 3} C60 ${132 - i * 7} 92 ${8 + i * 8} 134 ${54 + i * 3} S192 64 218 12`} />
          }
          return <path key={i} d={`M40 ${65 + i * 5} l86 -49 q6 -3 12 0 l70 40`} />
        })}
        {motif === 'record' && <path strokeWidth="4" strokeLinecap="round" d="M98 93a50 50 0 0 1 50-50" />}
      </g>
    </svg>
  )
})
