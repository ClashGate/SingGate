import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion'
import { TaskProgress } from './TaskProgress'
import { X } from 'lucide-react'
import { GlassButton } from '@/components/liquid-glass'
import {
  GlassDialog,
  GlassDialogContent,
  GlassDialogDescription,
  GlassDialogTitle,
} from '@/components/liquid-glass/glass-dialog'
import { useLiquidTheme } from '@/lib/theme-context'

interface ModalProps {
  progress?: string
  locked?: boolean
  open: boolean
  title: string
  subtitle?: string
  closeLabel: string
  maxWidth?: string
  onClose: () => void
  children: ReactNode
}

let openModalCount = 0
let savedBodyOverflow = ''

export function Modal({ progress, locked = !!progress, open, title, subtitle, closeLabel, maxWidth = 'max-w-md', onClose, children }: ModalProps) {
  const panelRef = useRef<HTMLDivElement>(null)
  const closeRef = useRef(onClose)
  closeRef.current = locked ? () => {} : onClose
  const titleId = useId()
  const liquid = useLiquidTheme()
  const reduceMotion = useReducedMotion()

  useEffect(() => {
    if (!open || liquid) return
    const previous = document.activeElement as HTMLElement | null
    if (openModalCount === 0) {
      savedBodyOverflow = document.body.style.overflow
      document.body.style.overflow = 'hidden'
    }
    openModalCount++
    const focusable = () => Array.from(
      panelRef.current?.querySelectorAll<HTMLElement>(
        'button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])',
      ) ?? [],
    ).filter((element) => element.getClientRects().length > 0)
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        const dialogs = Array.from(document.querySelectorAll<HTMLElement>('[role="dialog"][aria-modal="true"]'))
        if (dialogs.at(-1) !== panelRef.current) return
        event.preventDefault()
        event.stopImmediatePropagation()
        closeRef.current()
        return
      }
      if (event.key !== 'Tab') return
      const dialogs = Array.from(document.querySelectorAll<HTMLElement>('[role="dialog"][aria-modal="true"]'))
      if (dialogs.at(-1) !== panelRef.current) return
      const items = focusable()
      if (items.length === 0) {
        event.preventDefault()
        panelRef.current?.focus()
        return
      }
      const first = items[0]
      const last = items[items.length - 1]
      if (event.shiftKey && (document.activeElement === first || document.activeElement === panelRef.current)) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault()
        first.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    const frame = requestAnimationFrame(() => {
      const target = panelRef.current?.querySelector<HTMLElement>('[data-autofocus]') ?? panelRef.current
      target?.focus()
    })
    return () => {
      window.removeEventListener('keydown', onKey)
      cancelAnimationFrame(frame)
      openModalCount = Math.max(0, openModalCount - 1)
      if (openModalCount === 0) {
        document.body.style.overflow = savedBodyOverflow
      }
      previous?.focus?.()
    }
  }, [open, liquid])

  const content = progress ? <TaskProgress message={progress} /> : children
  const mark = (
    <img className="sg-dialog-record" data-playing={locked} src="/brand/singgate.svg?record3" width="44" height="44" alt="" />
  )

  if (liquid) {
    const width =
      maxWidth === 'max-w-2xl'
        ? 'w-[min(42rem,calc(100%-2rem))]'
        : maxWidth === 'max-w-xl'
          ? 'w-[min(36rem,calc(100%-2rem))]'
          : maxWidth === 'max-w-lg'
            ? 'w-[min(32rem,calc(100%-2rem))]'
            : maxWidth === 'max-w-sm'
              ? 'w-[min(24rem,calc(100%-2rem))]'
              : 'w-[min(28rem,calc(100%-2rem))]'
    return (
      <GlassDialog open={open} dismissible={!locked} onOpenChange={(next) => { if (!next) closeRef.current() }}>
        <GlassDialogContent className={width} tint={0.60} blur={3} dim={0.22}
          optics={{ borderColor: '#fff', borderAlpha: .74, borderWidth: 1, light: .6, refraction: 1.1, dispersion: .07 }}>
          <div className="sg-glass-dialog-heading flex items-start justify-between gap-3 px-1">
            {mark}
            <div className="min-w-0">
              <GlassDialogTitle id={titleId}>{title}</GlassDialogTitle>
              {subtitle && <GlassDialogDescription className="mt-1!">{subtitle}</GlassDialogDescription>}
            </div>
            {!locked && <GlassButton size="sm" icon={<X size={16} />} aria-label={closeLabel} className="px-0" onClick={onClose} />}
          </div>
          <div className="sg-modal-content min-h-0 min-w-0">
            <div className="sg-dialog-body">{content}</div>
          </div>
        </GlassDialogContent>
      </GlassDialog>
    )
  }

  return createPortal(
    <AnimatePresence>
      {open && (
        <motion.div
          className="sg-modal-overlay fixed inset-0 z-50 flex items-center justify-center p-3 sm:p-6"
          initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: reduceMotion ? 0 : 0.14 }}
          onMouseDown={(event) => { if (!locked && event.target === event.currentTarget) onClose() }}
        >
          <motion.div
            ref={panelRef}
            role="dialog"
            aria-modal="true"
            aria-labelledby={titleId}
            tabIndex={-1}
            initial={{ opacity: 0, y: 5, scale: 0.99 }} animate={{ opacity: 1, y: 0, scale: 1 }} exit={{ opacity: 0, y: 3, scale: 0.99 }}
            transition={{ duration: reduceMotion ? 0 : 0.16, ease: [0.16, 1, 0.3, 1] }}
            className={`sg-modal-panel w-full ${maxWidth} rounded-2xl outline-none flex flex-col`}
          >
            <div className="sg-modal-header flex items-start justify-between gap-3">
              {mark}
              <div className="min-w-0">
                <h3 id={titleId} className="sg-modal-title text-base font-bold tracking-tight">{title}</h3>
                {subtitle && <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>{subtitle}</p>}
              </div>
              {!locked && <button type="button" onClick={onClose} aria-label={closeLabel} className="sg-modal-close">
                <X size={17} />
              </button>}
            </div>
            <div className="sg-modal-content min-h-0">{content}</div>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>,
    document.body,
  )
}

// Avoid flashing an overlay for fast requests. Background polls never open this dialog.
export function TaskDialog({ title, message, closeLabel, elapsed, onDismiss, decoration }: {
  decoration?: ReactNode
  title: string
  message: string
  closeLabel: string
  elapsed?: number
  onDismiss?: () => void
}) {
  const active = !!message
  const [visible, setVisible] = useState(false)
  useEffect(() => {
    if (!active) {
      setVisible(false)
      return
    }
    const timer = window.setTimeout(() => setVisible(true), 300)
    return () => window.clearTimeout(timer)
  }, [active])
  if (!active || !visible) return null
  return (
    <Modal open locked={!onDismiss} title={title} closeLabel={closeLabel} onClose={onDismiss ?? (() => {})}>
      {decoration && <div className="sg-task-art">{decoration}</div>}
      <TaskProgress message={message} elapsed={elapsed} />
    </Modal>
  )
}
