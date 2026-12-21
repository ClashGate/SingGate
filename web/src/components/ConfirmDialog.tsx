import { Modal } from './Modal'

export interface ConfirmState {
  open: boolean
  title: string
  message: string
  confirmText: string
  tone: 'default' | 'danger' | 'warn'
  onConfirm: (() => void) | null
}

interface ConfirmDialogProps {
  dialog: ConfirmState
  t: (k: string) => string
  onClose: () => void
}

export function ConfirmDialog({ dialog, t, onClose }: ConfirmDialogProps) {
  const handleConfirm = () => {
    const fn = dialog.onConfirm
    onClose()
    fn?.()
  }

  return (
    <Modal open={dialog.open} title={dialog.title || t('确认操作')} closeLabel={t('关闭')} onClose={onClose}>
      <p className="text-sm leading-relaxed sg-wrap" style={{ color: 'var(--sg-text-secondary)' }}>
        {dialog.message}
      </p>
      <div className="flex items-center justify-end gap-2.5 mt-6">
        <button type="button" onClick={onClose} className="sg-btn-secondary sg-btn-sm">
          {t('取消')}
        </button>
        <button
          type="button"
          data-autofocus
          onClick={handleConfirm}
          className={
            dialog.tone === 'danger'
              ? 'sg-btn-danger sg-btn-sm'
              : 'sg-btn-primary sg-btn-sm'
          }
          style={
            dialog.tone === 'warn'
              ? { background: 'var(--sg-warn)', color: '#ffffff' }
              : undefined
          }
        >
          {dialog.confirmText || t('确认')}
        </button>
      </div>
    </Modal>
  )
}
