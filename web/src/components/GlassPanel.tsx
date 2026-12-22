import type { ComponentProps } from 'react'
import { useLiquidTheme } from '@/lib/theme-context'
import { GlassLayer, type GlassOptics } from './liquid-glass/glass-layer'

// Only the wallpaper belongs in the refraction map. Dashboard labels and
// neighbouring controls must never be painted back into the panel.
const optics: GlassOptics = {
  bendMode: 'bezel', bendDepth: .17, refraction: 1.55, rimShine: .86,
  clearBlur: 0, clearBlurEdge: .45, dispersion: .08, saturation: 1.08,
  light: .68, rim: 1.12, reflection: .54, inner: .34, caustic: .45,
  borderColor: '#fff', borderAlpha: .55, borderWidth: .85,
  shadow: 0,
  cursorLight: false,
}

export function PanelLens({ tint = .46 }: { tint?: number }) {
  return <GlassLayer swell={false} restHeight={58} blur={0} tint={tint} optics={optics} except=".sg-shell" />
}

export function Panel({ children, ...props }: ComponentProps<'section'>) {
  const liquid = useLiquidTheme()
  return (
    <section {...props} data-glass-host={liquid ? '' : undefined}>
      {liquid && <PanelLens />}
      {children}
    </section>
  )
}
