import { createPortal } from 'react-dom'
import { AnimatePresence, motion } from 'framer-motion'
import { AlertCircle, CheckCircle2, X } from 'lucide-react'
import { useLiquidTheme } from '@/lib/theme-context'

export interface ToastState {
  show: boolean
  ok: boolean
  msg: string
  detail: string
  detailOpen: boolean
}

interface ToastProps {
  toast: ToastState
  t: (k: string) => string
  onToggleDetail: () => void
  onClose: () => void
}

export function Toast({ toast, t, onToggleDetail, onClose }: ToastProps) {
  const liquid = useLiquidTheme()
  if (liquid) return null

  return createPortal(
    <AnimatePresence>
      {toast.show && (
        <motion.div
          role={toast.ok ? 'status' : 'alert'}
          aria-live={toast.ok ? 'polite' : 'assertive'}
          initial={{ opacity: 0, y: -12, scale: 0.98 }}
          animate={{ opacity: 1, y: 0, scale: 1 }}
          exit={{ opacity: 0, y: -10, scale: 0.98 }}
          transition={{ duration: 0.18, ease: [0.16, 1, 0.3, 1] }}
          className="fixed top-20 inset-x-4 sm:inset-x-auto sm:right-6 z-[70] sm:max-w-md rounded-2xl px-4 py-3 text-sm backdrop-blur-md"
          style={{
            background: 'var(--sg-surface)',
            border: `1px solid ${toast.ok ? 'var(--sg-live-border)' : 'var(--sg-danger-border)'}`,
            boxShadow: 'var(--sg-shadow-modal)',
          }}
        >
          <div className="flex items-center gap-2.5">
            {toast.ok ? (
              <CheckCircle2 size={17} className="shrink-0" style={{ color: 'var(--sg-live)' }} />
            ) : (
              <AlertCircle size={17} className="shrink-0" style={{ color: 'var(--sg-danger)' }} />
            )}
            <span className="sg-wrap flex-1 min-w-0 font-medium leading-snug text-[13px]">
              {toast.msg}
            </span>
            {toast.detail && (
              <button
                type="button"
                onClick={onToggleDetail}
                className="shrink-0 px-2 py-1 rounded-md text-xs font-semibold transition-colors"
                style={{
                  background: 'var(--sg-danger-bg)',
                  color: 'var(--sg-danger)',
                }}
              >
                {toast.detailOpen ? t('收起') : t('详情')}
              </button>
            )}
            <button
              type="button"
              onClick={onClose}
              aria-label={t('关闭')}
              className="shrink-0 w-6 h-6 rounded-md flex items-center justify-center transition-colors hover:bg-[var(--sg-surface-muted)]"
              style={{ color: 'var(--sg-text-muted)' }}
            >
              <X size={14} />
            </button>
          </div>
          {toast.detail && toast.detailOpen && (
            <pre
              dir="ltr"
              className="mt-2.5 max-h-48 overflow-auto rounded-xl px-3 py-2 text-[11px] leading-relaxed font-mono whitespace-pre-wrap break-all"
              style={{
                background: 'var(--sg-surface-muted)',
                border: '1px solid var(--sg-border)',
                color: 'var(--sg-text-secondary)',
              }}
            >
              {toast.detail}
            </pre>
          )}
        </motion.div>
      )}
    </AnimatePresence>,
    document.body
  )
}
