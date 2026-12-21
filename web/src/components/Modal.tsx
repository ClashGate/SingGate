import { useEffect, useId, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { AnimatePresence, motion } from 'framer-motion'
import { X } from 'lucide-react'
import { GlassButton } from '@/components/liquid-glass'
import {
  GlassDialog,
  GlassDialogContent,
  GlassDialogTitle,
} from '@/components/liquid-glass/glass-dialog'
import { useLiquidTheme } from '@/lib/theme-context'

interface ModalProps {
  open: boolean
  title: string
  subtitle?: string
  closeLabel: string
  maxWidth?: string
  onClose: () => void
  children: ReactNode
}

export function Modal({
  open,
  title,
  subtitle,
  closeLabel,
  maxWidth = 'max-w-md',
  onClose,
  children,
}: ModalProps) {
  const panelRef = useRef<HTMLDivElement>(null)
  const titleId = useId()
  const liquid = useLiquidTheme()

  useEffect(() => {
    if (!open || liquid) return
    const prev = document.activeElement as HTMLElement | null
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    const raf = requestAnimationFrame(() => {
      const target =
        panelRef.current?.querySelector<HTMLElement>('[data-autofocus]') ?? panelRef.current
      target?.focus()
    })
    return () => {
      window.removeEventListener('keydown', onKey)
      cancelAnimationFrame(raf)
      prev?.focus?.()
    }
  }, [liquid, open, onClose])

  if (liquid) {
    const width =
      maxWidth === 'max-w-xl'
        ? 'w-[min(36rem,calc(100%-2rem))]'
        : maxWidth === 'max-w-sm'
          ? 'w-[min(24rem,calc(100%-2rem))]'
          : 'w-[min(28rem,calc(100%-2rem))]'

    return (
      <GlassDialog
        open={open}
        onOpenChange={(next) => {
          if (!next) onClose()
        }}
      >
        <GlassDialogContent className={width}>
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <GlassDialogTitle id={titleId}>{title}</GlassDialogTitle>
              {subtitle && (
                <p className="mt-1 text-xs leading-relaxed opacity-70">{subtitle}</p>
              )}
            </div>
            <GlassButton
              size="sm"
              icon={<X size={16} />}
              aria-label={closeLabel}
              className="px-0"
              onClick={onClose}
            />
          </div>
          <div className="min-h-0 overflow-y-auto overscroll-contain pe-1">{children}</div>
        </GlassDialogContent>
      </GlassDialog>
    )
  }

  return createPortal(
    <AnimatePresence>
      {open && (
        <motion.div
          className="sg-modal-overlay fixed inset-0 z-50 flex items-center justify-center p-4"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: 0.16 }}
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) onClose()
          }}
        >
          <motion.div
            ref={panelRef}
            role="dialog"
            aria-modal="true"
            aria-labelledby={titleId}
            tabIndex={-1}
            initial={{ opacity: 0, scale: 0.985, y: 4 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.985, y: 4 }}
            transition={{ duration: 0.18, ease: [0.16, 1, 0.3, 1] }}
            className={`sg-modal-panel w-full ${maxWidth} rounded-2xl p-6 outline-none`}
          >
            <div className="flex items-start justify-between gap-2 mb-4">
              <div className="min-w-0">
                <h3 id={titleId} className="sg-modal-title text-base font-bold tracking-tight">
                  {title}
                </h3>
                {subtitle && (
                  <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                    {subtitle}
                  </p>
                )}
              </div>
              <button
                type="button"
                onClick={onClose}
                aria-label={closeLabel}
                className="sg-modal-close"
              >
                <X size={16} />
              </button>
            </div>
            {children}
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>,
    document.body
  )
}
