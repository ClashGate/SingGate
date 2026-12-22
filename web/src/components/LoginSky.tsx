import { SkyFlight } from './SkyFlight'
import './login-sky.css'

const stars = [
  [7, 18, 18], [24, 9, 12], [31, 32, 24], [13, 66, 14],
  [25, 78, 22], [42, 7, 14], [58, 90, 12], [68, 17, 18],
  [75, 42, 14], [87, 29, 26], [95, 56, 15], [72, 79, 22], [91, 77, 12],
]

function Face({ x, y }: { x: number; y: number }) {
  return (
    <g transform={`translate(${x} ${y})`} stroke="none">
      <g fill="#ff9caa" opacity=".76">
        <ellipse cx="-33" cy="9" rx="10" ry="5.5" />
        <ellipse cx="33" cy="9" rx="10" ry="5.5" />
      </g>
      <g className="sky-eyes" fill="#463550">
        {[-23, 23].map(x => (
          <g key={x}>
            <ellipse cx={x} rx="5" ry="7" />
            <circle cx={x - 1} cy="-2.5" r="1.9" fill="white" />
          </g>
        ))}
      </g>
      <path fill="#a96170" d="M-4 3Q0 1 4 3Q4 6 0 7Q-4 6-4 3" />
      <path d="M-8 9Q-5 15 0 8Q5 15 8 9" fill="none" stroke="#664251" strokeWidth="2.4" />
    </g>
  )
}

function Balloon() {
  return (
    <svg className="sky-balloon" viewBox="0 0 320 460" fill="none" strokeLinecap="round" strokeLinejoin="round">
      <defs>
        <linearGradient id="sky-peach" x2=".25" y2="1">
          <stop stopColor="#ffc1b2" /><stop offset=".6" stopColor="#ff829a" /><stop offset="1" stopColor="#d95688" />
        </linearGradient>
        <linearGradient id="sky-cream" x2=".25" y2="1">
          <stop stopColor="#ffffea" /><stop offset="1" stopColor="#ffcfab" />
        </linearGradient>
        <linearGradient id="sky-basket" x2="0" y2="1">
          <stop stopColor="#ffc180" /><stop offset="1" stopColor="#da825a" />
        </linearGradient>
      </defs>
      <g className="sky-sway">
        <path d="M104 217L89 356M216 217L231 356" stroke="#926078" strokeWidth="4" />
        <path d="M116 248C90 220 29 178 29 111C29 -28 291 -28 291 111C291 178 230 220 204 248Z" fill="url(#sky-peach)" stroke="#a75173" strokeWidth="3.5" />
        <path d="M130 247C53 134 83 50 143 8C39 27 49 158 120 247ZM190 247C267 134 237 50 177 8C281 27 271 158 200 247Z" fill="url(#sky-cream)" />
        <path d="M160 7C117 37 114 161 149 248H171C206 161 203 37 160 7" fill="url(#sky-cream)" />
        <path d="M45 124Q158 208 275 124" stroke="#60d5ff" strokeWidth="27" />
        <path d="M45 124Q158 208 275 124" stroke="#ffabc0" strokeWidth="16" />
        <path d="M45 124Q158 208 275 124" stroke="white" strokeWidth="6" />
        <path d="M35 131Q68 206 100 160Q159 228 220 160Q252 206 285 131" stroke="#fff2cd" strokeWidth="3.5" />
        <g fill="#ffe477" stroke="#bb7359" strokeWidth="2">
          <circle cx="100" cy="161" r="7" /><circle cx="220" cy="161" r="7" />
          <path d="M160 89C142 64 111 98 160 128C209 98 178 64 160 89" fill="#ff7895" />
        </g>
        <path d="M54 98Q59 67 85 49" stroke="white" strokeOpacity=".66" strokeWidth="11" />
        <rect x="111" y="236" width="98" height="19" rx="9" fill="#bf5778" stroke="#944566" strokeWidth="3" />
        <g stroke="#815268" strokeWidth="3.5" fill="#ff99ba">
          <g className="sky-rabbit">
            <path d="M128 302C91 242 127 227 146 293M172 294C182 229 224 243 191 306" />
            <path d="M133 294L123 269M184 292L193 270" stroke="#ffdbdf" strokeWidth="9" />
            <path d="M106 344C99 274 214 273 214 344C214 394 106 394 106 344Z" />
            <Face x={160} y={326} />
            <g className="sky-scope">
              <path d="M180 320H216V333H180Z" fill="#514569" />
              <path d="M206 316L251 311V342L206 337Z" fill="#85789b" />
              <path d="M220 316V337M230 315V338" stroke="#ffd49f" />
              <ellipse cx="251" cy="326" rx="9" ry="17" fill="#572940" />
              <ellipse cx="254" cy="326" rx="5" ry="10" fill="#ff3659" stroke="none" />
              <circle cx="255" cy="321" r="2.7" fill="white" stroke="none" />
              <ellipse cx="213" cy="339" rx="13" ry="10" />
            </g>
          </g>
          <path fill="url(#sky-basket)" d="M91 358L106 416Q160 435 214 416L229 358Z" />
          <path d="M106 390Q160 405 214 390M133 374L138 419M187 374L182 419" stroke="#aa6145" opacity=".6" />
          <rect x="81" y="350" width="158" height="24" rx="12" fill="#ffce8b" />
          <ellipse cx="130" cy="354" rx="15" ry="12" />
          <g transform="translate(160 390)">
            <path d="M-21 0Q0 -23 21 0Q0 23 -21 0Z" fill="#fff1db" />
            <circle r="7" fill="#d52c54" strokeWidth="2" />
          </g>
          <g className="sky-wave"><path d="M190 353C170 331 192 305 204 326Q215 347 190 353Z" /></g>
        </g>
      </g>
    </svg>
  )
}

function PaperPlane() {
  return (
    <svg className="sky-plane" viewBox="0 0 380 300" stroke="#594d79" strokeWidth="3.5" strokeLinejoin="round" strokeLinecap="round" fill="none">
      <g className="sky-glide">
        <path className="sky-tail" d="M243 178Q319 171 311 123C302 95 335 90 335 126Q333 191 255 203Z" fill="#283556" />
        <path d="M26 196L265 111L248 192Z" fill="#edfaff" />
        <path d="M143 141L139 77Q140 64 173 88Q200 77 222 87Q253 55 254 76L253 128Q271 145 256 192H145Q129 169 143 141Z" fill="#19233d" />
        <path d="M148 104L149 83L166 97M230 95L245 81L244 105" fill="#69d5ea" stroke="none" />
        <path d="M179 94Q200 88 220 94" stroke="#394b73" strokeWidth="5" />
        <g transform="translate(200 129)" stroke="none">
          <g className="sky-eyes" fill="#efffff">
            <ellipse cx="-23" rx="9" ry="13" />
            <ellipse cx="23" rx="9" ry="13" />
          </g>
          <path d="M-9 11Q-4 18 0 10Q5 18 9 11" stroke="#a8edff" strokeWidth="3" />
          <path d="M-45 12H-35M35 12H45" stroke="#f5a9b8" strokeWidth="5" />
        </g>
        {/* The radio operator and lightning badge nod to Clash. */}
        <path d="M137 124C110 26 288 18 260 122" stroke="#3d4775" strokeWidth="12" />
        <path d="M134 103C126 30 271 28 263 103" stroke="#93e7ff" strokeWidth="4" />
        {[134, 264].map(x => (
          <g key={x} transform={`translate(${x} 122)`}>
            <rect x="-12" y="-21" width="24" height="40" rx="10" fill="#444a7e" />
            <path d="M1 -14L-8 2H-1L-4 13L8 -4H2L6 -14" stroke="none" fill="#80efff" />
          </g>
        ))}
        <path d="M135 139L119 135M136 147L121 151M262 137L277 131M263 146L281 149" strokeWidth="2.6" />
        {/* Blue folded wing and white paper dart for Shadowsocks. */}
        <path d="M26 196L350 143L284 245Z" fill="#53baff" />
        <path d="M26 196L350 143L302 187Z" fill="#fff" stroke="none" />
        <path d="M258 204L310 178L290 219L281 206L298 188L276 203Z" fill="white" stroke="none" />
        <path d="M26 196L284 245L203 222L180 270L172 221Z" fill="#93b6fb" />
        <path d="M26 196L295 186L180 270L174 222Z" fill="#bceaff" />
        <path d="M174 222L295 186" stroke="#a8c3f3" />
        <path d="M346 184L410 174M328 210L370 204" stroke="#fff" strokeWidth="5" opacity=".8" />
        <g fill="#34446b" stroke="#152038">
          <g className="sky-arms" strokeWidth="27" strokeLinecap="round">
            <path d="M166 171L177 129M233 161L223 129" />
            <path d="M166 171L177 129M233 161L223 129" stroke="#34446b" strokeWidth="20" />
          </g>
          <ellipse className="sky-paw-left" cx="169" cy="172" rx="14" ry="11" />
          <ellipse className="sky-paw-right" cx="231" cy="162" rx="14" ry="11" />
        </g>
      </g>
    </svg>
  )
}

export function LoginSky({ typing }: { typing: boolean }) {
  return (
    <div className="login-sky" aria-hidden="true" data-typing={typing}>
      <div className="sky-rainbow" />
      <div className="sky-cloud sky-cloud-far" />
      <div className="sky-cloud sky-cloud-near" />
      {stars.map(([x, y, size], i) => (
        <svg key={x} className="sky-star" viewBox="0 0 24 24" width={size} height={size}
          style={{ left: x + '%', top: y + '%', animationDelay: -i * 0.67 + 's' }}>
          <path d="M12 0Q14 10 24 12Q14 14 12 24Q10 14 0 12Q10 10 12 0" />
        </svg>
      ))}
      {[[6, 36, 42], [28, 66, 62], [29, 16, 24], [71, 36, 32], [90, 66, 70], [11, 72, 20]].map(([x, y, size], i) => (
        <div className="sky-bubble" key={x}
          style={{ left: x + '%', top: y + '%', width: size, animationDelay: -i * 3.7 + 's' }} />
      ))}
      <Balloon />
      <PaperPlane />
      <SkyFlight typing={typing} />
      <div className="sky-bank" />
    </div>
  )
}
