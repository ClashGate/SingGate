export function LiquidBackdrop() {
  return (
    <div className="glass-backdrop" aria-hidden="true">
      <div className="glass-backdrop__rail">
        <span className="glass-backdrop__orb glass-backdrop__orb--blue" />
        <span className="glass-backdrop__orb glass-backdrop__orb--violet" />
        <span className="glass-backdrop__orb glass-backdrop__orb--coral" />
        <span className="glass-backdrop__stripe" />
      </div>
      <span className="glass-backdrop__orb glass-backdrop__orb--lower" />
    </div>
  )
}
