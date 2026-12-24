import { Modal } from './Modal'
import { SgButton } from './AdaptiveControls'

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
        <SgButton tone="secondary" size="sm" onClick={onClose}>
          {t('取消')}
        </SgButton>
        <SgButton
          data-autofocus
          tone={dialog.tone === 'danger' ? 'danger' : 'primary'}
          size="sm"
          onClick={handleConfirm}
          style={
            dialog.tone === 'warn'
              ? { background: 'var(--sg-warn-btn)', color: '#ffffff' }
              : undefined
          }
        >
          {dialog.confirmText || t('确认')}
        </SgButton>
      </div>
    </Modal>
  )
}
