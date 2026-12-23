import wallpaper from '../assets/opal.png'

// The glass renderer samples the same cover crop as the browser.
export function LiquidBackdrop() {
  return (
    <div className="glass-backdrop" aria-hidden="true">
      <img src={wallpaper} alt="" className="size-full object-cover" fetchPriority="high" />
    </div>
  )
}
