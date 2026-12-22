export function LiquidBackdrop() {
  return (
    <div className="glass-backdrop" aria-hidden="true">
      <svg viewBox="0 0 1600 1000" preserveAspectRatio="xMidYMid slice" width="100%" height="100%">
        <defs>
          <linearGradient id="sg-sky" x1="0" y1="0" x2=".84" y2="1">
            <stop stopColor="#bedcf8" />
            <stop offset=".46" stopColor="#e9effb" />
            <stop offset="1" stopColor="#b4c1f0" />
          </linearGradient>
          <linearGradient id="sg-depth" x1=".28" y1=".04" x2=".6" y2="1">
            <stop stopColor="#92bcec" />
            <stop offset=".52" stopColor="#597ccc" />
            <stop offset="1" stopColor="#b5d8fc" />
          </linearGradient>
          <linearGradient id="sg-crest" x1=".15" y1=".05" x2=".47" y2=".96">
            <stop stopColor="#fdfdff" />
            <stop offset=".36" stopColor="#d5e6ff" />
            <stop offset=".78" stopColor="#89a8ed" />
            <stop offset="1" stopColor="#667bce" />
          </linearGradient>
          <linearGradient id="sg-haze" x1=".5" y1="0" x2=".45" y2="1">
            <stop stopColor="#fff" stopOpacity=".9" />
            <stop offset=".65" stopColor="#bbdafa" stopOpacity=".3" />
            <stop offset="1" stopColor="#c6baf3" />
          </linearGradient>
        </defs>
        <rect width="1600" height="1000" fill="url(#sg-sky)" />
        <path fill="url(#sg-depth)" d="M-90 210C350 690 650 1210 1700 195V1100H-90Z" />
        <path fill="url(#sg-crest)" d="M-90 815C570 580 970 1190 1720 115V1100H-90Z" />
        <path fill="url(#sg-haze)" d="M260 1100C685 695 1110 1080 1700 550V1100Z" />
      </svg>
    </div>
  )
}
