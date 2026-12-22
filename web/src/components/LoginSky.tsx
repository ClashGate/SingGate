import { Valley } from './Valley'
import { SkyFlight } from './SkyFlight'
import './login-sky.css'

function Balloon() {
  return (
    <svg className="sky-balloon" viewBox="0 0 360 548" fill="none" stroke="#693d39" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round">
      <defs>
        <radialGradient id="silk" cx=".67" cy=".25" r=".76">
          <stop stopColor="#ff9b68" /><stop offset=".5" stopColor="#f5583c" /><stop offset=".84" stopColor="#c43531" /><stop offset="1" stopColor="#812a37" />
        </radialGradient>
        <linearGradient id="linen" x2=".3" y2="1">
          <stop stopColor="#fff5bf" /><stop offset=".48" stopColor="#fff8d6" /><stop offset=".81" stopColor="#e99a64" /><stop offset="1" stopColor="#b66647" />
        </linearGradient>
        <linearGradient id="wicker" x2="1" y2=".25">
          <stop stopColor="#9c5033" /><stop offset=".65" stopColor="#ee9d4f" /><stop offset="1" stopColor="#ffcf76" />
        </linearGradient>
        <pattern id="weave" width="18" height="12" patternUnits="userSpaceOnUse">
          <path d="M0 0H18M0 6H18M5 0V6M14 6V12" stroke="#643122" opacity=".46" strokeWidth="2"/>
        </pattern>
        <path id="brass-star" d="M0-45L11-14L44-14L17 6L27 38L0 19L-27 38L-17 6L-44-14L-11-14Z" />
      </defs>
      <g className="sky-sway">
        <path d="M93 224L80 453M267 224L280 453M132 279L112 450M229 279L250 450" />
        <path d="M103 438L41 185M257 438L319 185" strokeWidth="2.5" />
        <path fill="url(#silk)" d="M130 278C84 233 23 202 23 138C23 57 89 10 180 10S337 57 337 138C337 202 276 233 230 278Z"/>
        {[0, 1].map(side => (
          <g key={side} transform={side ? 'translate(360) scale(-1 1)' : undefined}>
            <path d="M146 277C64 181 81 32 166 11C59 20 4 156 132 277Z" fill="url(#linen)" stroke="#a94435" strokeWidth="1.8" />
            <path d="M40 196C24 98 34 72 90 30Q34 53 23 133Q23 167 40 196Z" fill="url(#linen)" strokeWidth="1.6" />
            <path d="M165 13C130 57 123 165 158 276" opacity=".26" strokeWidth="2" />
            <path d="M28 139Q54 196 86 182Q122 235 180 210" stroke="#782d24" strokeWidth="6" />
            <path d="M28 137Q54 194 86 180Q122 233 180 208" stroke="#ffdf90" strokeWidth="3.4" />
            <path d="M45 170Q45 238 91 206Q114 266 180 234" strokeWidth="2.6" />
            <path d="M83 187L75 212L94 210L88 187Z" fill="#e59538" strokeWidth="2" />
            <circle cx="86" cy="181" r="7" fill="#ffdf90" />
            <path d="M31 184L10 217L35 205L51 219L46 189Z" fill="#e25635" strokeWidth="2" />
          </g>
        ))}
        <path d="M139 17Q180 29 221 17Q180 4 139 17Z" fill="#ae3a2d" strokeWidth="2"/>
        <path d="M259 45Q295 78 292 116M239 41L247 47" stroke="#fffcd7" strokeWidth="10" opacity=".74"/>
        <g transform="translate(180 121)">
          <use href="#brass-star" y="4" fill="#a3472e" stroke="#a3472e" strokeWidth="6" />
          <use href="#brass-star" fill="#ffdc6d" stroke="#fff2aa" strokeWidth="3"/>
          <path d="M0 0V-43L11-14L43-14ZM0 0L26 37L0 19L-26 37ZM0 0L-17 6L-43-14Z" fill="#ffb739" stroke="none" />
        </g>
        <path d="M180 212L172 238L188 238Z" fill="#eda845" />
        <circle cx="180" cy="210" r="7" fill="#ffedaa" />
        <rect x="120" y="266" width="120" height="19" rx="7" fill="#99392f"/>
        <path d="M128 271H232" stroke="#ffac5f"/>
        <path fill="#773f2c" d="M81 435Q180 415 279 435L260 472H100Z" />
        <g className="sky-rabbit" fill="#fff9e9" stroke="#563938" strokeWidth="3.8">
          <path d="M133 339C85 298 72 231 107 242C129 247 151 295 156 323M195 325C197 231 243 207 237 269Q235 298 220 337"/>
          <path d="M138 321C122 309 94 252 109 258Q122 266 138 321M207 316C210 274 227 233 225 270Q222 299 207 316" fill="#ffaca1" stroke="none"/>
          <path fill="#7c9959" d="M117 448Q113 388 180 385Q247 388 244 448Z"/>
          <path d="M138 403Q105 431 25 391L42 414L18 428Q92 456 157 420L218 428L230 399Z" fill="#d9412e"/>
          <path d="M40 408Q77 428 126 411" fill="none" stroke="#ff8751" />
          <path d="M106 366C103 280 247 284 250 364C277 432 103 437 102 385Q102 373 106 366Z" />
          <path d="M106 374Q117 412 191 409Q231 408 246 393C218 435 88 423 106 374Z" fill="#f9d5ba" stroke="none"/>
          <path fill="#849d64" d="M118 328Q125 298 145 297L181 282L218 296Q242 297 244 329Q182 309 118 328Z"/>
          <path fill="#506243" d="M125 327Q179 305 241 327Q230 346 195 334Q171 324 125 327Z"/>
          <use href="#brass-star" transform="translate(185 305) scale(.25)" fill="#e83f32" stroke="#ffe580" strokeWidth="5"/>
          <g transform="translate(187 364)" stroke="none">
            <g className="sky-eyes" fill="#422c33">
              {[-33, 33].map(x => (
                <g key={x}>
                  <ellipse cx={x} rx="9" ry="13"/>
                  <circle cx={x + 2} cy="-5" r="3.7" fill="white"/>
                  <circle cx={x - 2} cy="7" r="2.8" fill="#d59764"/>
                </g>
              ))}
            </g>
            <path d="M-17 11Q-11 24 0 10Q10 22 16 11M0 10V5" stroke="#502b31" fill="none" strokeWidth="3.5"/>
            <path d="M-6 4Q0 0 6 4L0 10Z" fill="#d47169" />
            <path d="M-46 17H-37M37 17H46" stroke="#ffb3a2" strokeWidth="13"/>
            <path d="M-42 13L-46 20M-34 13L-38 20M43 13L39 20M51 13L47 20" stroke="#f18c7c" strokeWidth="2"/>
          </g>
          <g className="sky-scope" strokeWidth="3">
            <path d="M0-9H40V9H0Z" fill="#70422c"/>
            <path d="M26-13L93-18V18L26 13Z" fill="#354553"/>
            <path d="M34-11V11M73-15V15" stroke="#fcc464" strokeWidth="7"/>
            <ellipse cx="92" rx="12" ry="22" fill="#ffca72"/>
            <ellipse cx="94" rx="8" ry="16" fill="#af2534"/>
            <ellipse cx="96" cy="-6" rx="3" ry="6" stroke="none"/>
            <ellipse cx="45" cy="14" rx="18" ry="13"/>
          </g>
        </g>
        <path id="gondola" d="M83 442L103 512Q180 540 257 512L277 442Z" fill="url(#wicker)" strokeWidth="4"/>
        <use href="#gondola" fill="url(#weave)" />
        <path d="M120 445L134 517M240 445L226 518" strokeWidth="13"/>
        <path d="M120 445L134 517M240 445L226 518" stroke="#ba6335" strokeWidth="7"/>
        <path d="M84 439Q180 455 276 439" strokeWidth="24"/>
        <path d="M84 439Q180 455 276 439" stroke="#ffbf64" strokeWidth="17"/>
        <path d="M85 434Q180 450 275 434" stroke="#ffedaf" strokeWidth="4"/>
        <g fill="#fff7df">
          <path d="M156 485Q180 458 204 485Q180 512 156 485Z" />
          <circle cx="180" cy="485" r="9" fill="#c54231"/>
          <circle cx="183" cy="482" r="2.6" stroke="none"/>
          <ellipse cx="135" cy="437" rx="19" ry="15"/>
          <ellipse className="sky-wave" cx="223" cy="437" rx="19" ry="15"/>
        </g>
      </g>
    </svg>
  )
}

function PaperPlane() {
  return (
    <svg className="sky-plane" viewBox="0 0 460 334" stroke="#193859" strokeWidth="4" strokeLinejoin="round" strokeLinecap="round" fill="none">
      <defs>
        <linearGradient id="fur" x2="0.25" y2="1">
          <stop stopColor="#7ecfff" /><stop offset=".42" stopColor="#348aff" /><stop offset="1" stopColor="#1965da" />
        </linearGradient>
        <linearGradient id="fold" x2=".25" y2="1">
          <stop stopColor="#fffde9" /><stop offset=".8" stopColor="#d5f0ff"/><stop offset="1" stopColor="#9ac5ec" />
        </linearGradient>
      </defs>
      <g className="sky-glide">
        <g stroke="#fffde5" strokeWidth="4">
          <path d="M380 243L455 235M393 262L428 259M307 283L383 277"/>
        </g>
        <path className="sky-tail" d="M300 195Q376 227 388 169C396 117 457 130 423 187Q383 250 298 217Z" fill="url(#fur)"/>
        <path d="M15 226L302 126L271 211Z" fill="#d3eaff" />
        <path className="sky-scarf" d="M292 172C335 101 396 157 445 69L439 105L461 107C412 171 364 121 293 185Z" fill="#f45433" stroke="#683c37"/>
        <path d="M249 158C298 146 348 189 331 244L146 252C132 183 165 149 249 158Z" fill="url(#fur)"/>
        <path d="M142 171Q223 194 302 155L308 187Q237 221 150 195Z" fill="#f44b31" stroke="#65353b"/>
        <path d="M151 176Q220 198 297 164" stroke="#ffa152" strokeWidth="6"/>
        <path d="M223 190L237 202L227 215L213 202Z" fill="#ffcf4b" stroke="#733a22" strokeWidth="3"/>
        {/* A headset with brass earcups and a hand-rolled curl of fur. */}
        <path d="M108 133C85 0 337-21 328 134" strokeWidth="19"/>
        <path d="M108 133C85 0 337-21 328 134" stroke="#925139" strokeWidth="11"/>
        <path d="M102 102C113 1 302-6 333 98" stroke="#ffcb73" strokeWidth="4"/>
        <path d="M118 107C114 83 113 9 127 12Q146 14 181 56Q195 50 214 50L202 37Q231 37 243 51L256 55Q301-3 312 13Q319 19 312 108L326 132L316 134L327 146L312 147C280 209 128 188 116 151L101 152L112 139L104 136Z" fill="url(#fur)"/>
        <path d="M127 88L129 31Q146 39 163 66ZM272 65Q287 40 302 31L303 88Z" fill="#ffc1b1" strokeWidth="3.2"/>
        <path d="M137 69L134 46L151 62ZM282 64L297 46L295 70Z" fill="#ed887e" stroke="none"/>
        <path d="M163 82Q210 51 257 73M133 20L157 41M278 42L300 20" stroke="#c7f3ff" strokeWidth="4"/>
        <path d="M188 66L196 80M209 62L212 82M230 63L227 78" stroke="#1260c8" strokeWidth="8"/>
        <path d="M121 142C120 125 159 148 178 128Q204 100 225 128C254 158 272 118 307 145C286 195 143 193 121 142Z" fill="#fdfbf0" stroke="none"/>
        <g className="sky-eyes" fill="#112f53" stroke="none">
          {[162, 247].map(x => (
            <g key={x}>
              <ellipse cx={x} cy="115" rx="13.5" ry="17.5" fill="white"/>
              <ellipse cx={x - 2} cy="115" rx="10.5" ry="15"/>
              <circle cx={x - 6} cy="109" r="4.6" fill="white"/>
              <circle cx={x + 1} cy="122" r="2.7" fill="#75d3fb"/>
            </g>
          ))}
        </g>
        <path d="M193 142Q206 171 218 142" fill="#fa8174" strokeWidth="3" />
        <path d="M185 138Q194 149 205 136Q215 148 225 137" strokeWidth="3.7"/>
        <path d="M199 128Q206 125 211 128L205 135Z" fill="#173653" strokeWidth="2"/>
        <path d="M142 139H153M258 139H269" stroke="#ffaea0" strokeWidth="11"/>
        <path d="M126 140L88 134M131 150L96 158M289 140L334 129M287 151L329 156" strokeWidth="3"/>
        {[106, 323].map(x => (
          <g key={x} transform={`translate(${x} 118)`}>
            <rect x="-16" y="-29" width="32" height="58" rx="14" fill="#33485d"/>
            <rect x="-12" y="-23" width="24" height="46" rx="11" fill="#e59137" stroke="#ffd583" strokeWidth="3"/>
            <path d="M0-14L-9 2H-2L-5 14L9-4H3L7-14" stroke="none" fill="#fffbe2" />
          </g>
        ))}
        <path d="M15 226L427 171L326 289L260 264L204 316L187 259Z" fill="#469df2"/>
        <path d="M15 226L427 171L372 223Z" fill="#f8fdff"/>
        <path d="M314 243L355 229L323 262L320 250L343 237L318 248Z" stroke="none" fill="white"/>
        <path d="M15 226L365 222L204 316L187 259Z" fill="url(#fold)" />
        <path d="M187 259L365 222L204 316Z" fill="#82bcef"/>
        <path d="M204 316L222 264L365 222Z" fill="#417ab8" strokeWidth="2"/>
        <path d="M46 224L405 176" stroke="#fffce7" strokeWidth="3"/>
        <g className="sky-arms" strokeWidth="41">
          <path d="M159 201Q142 163 162 115M263 188Q271 151 247 115" />
          <path d="M159 201Q142 163 162 115M263 188Q271 151 247 115" stroke="#388eff" strokeWidth="33" />
        </g>
        {[159, 263].map((x, i) => (
          <g key={x} transform={`translate(${x} ${i ? 192 : 207})`}>
            <g className={i ? 'sky-paw-right' : 'sky-paw-left'}>
              <ellipse rx="22" ry="17" fill="#fffced"/>
              <path d="M-8 15L-8 9M6 16L6 10" strokeWidth="2.5"/>
            </g>
          </g>
        ))}
      </g>
    </svg>
  )
}

export function LoginSky({ typing }: { typing: boolean }) {
  return (
    <div className="login-sky" aria-hidden="true" data-typing={typing}>
      <Valley />
      <svg className="sky-birds" viewBox="0 0 300 160" fill="#285775">
        <path d="M24 47Q42 45 52 60Q60 45 87 43Q61 51 52 68Q41 51 24 47M110 98Q125 96 135 108Q143 99 164 99Q143 104 135 115Q128 104 110 98M191 37Q211 34 219 47Q227 31 254 29Q229 37 220 54Q209 40 191 37"/>
      </svg>
      <svg className="sky-moon" viewBox="0 0 120 120" fill="#fffacb">
        <path d="M77 24A40 40 0 1 0 99 86A45 45 0 1 1 77 24Z" />
      </svg>
      <Balloon />
      <PaperPlane />
      <SkyFlight typing={typing} />
    </div>
  )
}
