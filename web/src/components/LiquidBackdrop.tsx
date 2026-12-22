export function LiquidBackdrop() {
  return (
    <div className="glass-backdrop" aria-hidden="true">
      <svg viewBox="0 0 1440 960" preserveAspectRatio="none" width="100%" height="100%">
        <defs>
          <linearGradient id="mist" x1="0" y1="0" x2="0.3" y2="1">
            <stop stopColor="white" stopOpacity=".65" />
            <stop offset="1" stopColor="white" stopOpacity="0" />
          </linearGradient>
          <linearGradient id="tide" x1="0" y1="0" x2="0.86" y2="0.5">
            <stop stopColor="#507ef5" stopOpacity=".18" />
            <stop offset=".52" stopColor="#b6f7ff" stopOpacity=".58" />
            <stop offset=".86" stopColor="white" stopOpacity=".65" />
            <stop offset="1" stopColor="#b7b1fe" stopOpacity=".4" />
          </linearGradient>
        </defs>
        <path fill="url(#mist)" d="M0 240 C530 -120 790 640 1440 80 V960 H0Z" />
        <path fill="url(#mist)" d="M0 860 C540 865 1000 130 1440 485 V960 H0Z" />
        <path fill="url(#tide)" d="M0 990 C680 470 940 1100 1440 470 C1020 1240 650 540 0 1060Z" />
        <path fill="url(#mist)" d="M0 990 C570 660 1040 1300 1440 470 V960 H0Z" />
      </svg>
    </div>
  )
}
