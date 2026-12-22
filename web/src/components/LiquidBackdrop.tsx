// SVG gradients are read by the glass renderer as well as the browser. Keeping
// the folds in one viewBox aligns each refracted edge with the artwork behind it.
export function LiquidBackdrop() {
  return (
    <div className="glass-backdrop" aria-hidden="true">
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 1000" preserveAspectRatio="xMidYMid slice" width="100%" height="100%">
        <defs>
          <linearGradient id="sg-dawn" x2=".93" y2=".65">
            <stop stopColor="#72cfee" />
            <stop offset=".32" stopColor="#cef5fa" />
            <stop offset=".61" stopColor="#c3dbff" />
            <stop offset=".87" stopColor="#c2bcff" />
            <stop offset="1" stopColor="#f7dcf4" />
          </linearGradient>
          <linearGradient id="sg-fold" x1=".35" y1=".04" x2=".59" y2=".82">
            <stop stopColor="#d4fffa" />
            <stop offset=".35" stopColor="#82e2ed" />
            <stop offset=".61" stopColor="#66b3fe" />
            <stop offset=".84" stopColor="#6494fb" />
            <stop offset="1" stopColor="#95a5ff" />
          </linearGradient>
          <linearGradient id="sg-silk" x1=".15" y1=".4" x2=".43" y2=".91">
            <stop stopColor="#e8fbff" />
            <stop offset=".24" stopColor="#a6eff7" />
            <stop offset=".54" stopColor="#57c8fc" />
            <stop offset=".9" stopColor="#4c87f0" />
            <stop offset="1" stopColor="#627beb" />
          </linearGradient>
          <linearGradient id="sg-ice" x1=".07" y1=".3" x2=".96" y2=".68">
            <stop stopColor="#57bff2" />
            <stop offset=".27" stopColor="#d5fcff" />
            <stop offset=".49" stopColor="#9bcaff" />
            <stop offset=".76" stopColor="#afaafa" />
            <stop offset="1" stopColor="#ffd5e9" />
          </linearGradient>
          <linearGradient id="sg-pearl" x1=".62" y1=".98" x2=".29" y2=".3">
            <stop stopColor="#94b1ff" />
            <stop offset=".46" stopColor="#c2d6ff" />
            <stop offset=".78" stopColor="#eadeff" />
            <stop offset="1" stopColor="#ffffff" stopOpacity=".1" />
          </linearGradient>
        </defs>
        <rect width="1600" height="1000" fill="url(#sg-dawn)" />
        <path fill="url(#sg-fold)" d="M-40 115C490 50 608 1080 1640 94V1100H-40Z" />
        <path fill="url(#sg-ice)" d="M-40 9C455 55 469 962 1630 472V1080H-40Z" />
        <path fill="url(#sg-silk)" d="M-30 496C651 1234 937 26 1640 108V1050H-30Z" />
        <path fill="url(#sg-ice)" d="M-60 660C627 1207 1010 27 1670 108V1100H-60Z" />
        <path fill="url(#sg-pearl)" d="M120 1100C580 654 1258 836 1670 174V1080Z" />
        <path fill="url(#sg-silk)" d="M-40 825C541 493 1120 1422 1660 536V1100H-40Z" />
        <path fill="url(#sg-pearl)" d="M-40 878C517 500 1080 1450 1660 536V1100H-40Z" />
        <g fill="none" stroke="#fff" strokeOpacity=".34" strokeWidth="1.5">
          <path d="M-40 9C455 55 469 962 1630 472M-30 496C651 1234 937 26 1640 108M-40 825C541 493 1120 1422 1660 536" />
        </g>
      </svg>
    </div>
  )
}
