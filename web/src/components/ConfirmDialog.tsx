import type { ReactNode } from 'react'
import { Modal } from './Modal'
import { SgButton } from './AdaptiveControls'

export interface ConfirmState {
  open: boolean
  decoration?: ReactNode
  title: string
  message: string
  confirmText: string
  tone: 'default' | 'danger' | 'warn'
  onCancel?: () => void
  onConfirm: (() => void) | null
}

interface ConfirmDialogProps {
  dialog: ConfirmState
  t: (k: string) => string
  onClose: () => void
}

export function ConfirmDialog({ dialog, t, onClose }: ConfirmDialogProps) {
  const cancel = () => {
    onClose()
    dialog.onCancel?.()
  }
  const handleConfirm = () => {
    const fn = dialog.onConfirm
    onClose()
    fn?.()
  }

  return (
    <Modal open={dialog.open} title={dialog.title || t('确认操作')} closeLabel={t('关闭')} onClose={cancel}>
      {dialog.decoration && <div className="sg-task-art">{dialog.decoration}</div>}
      <p className="text-sm leading-relaxed sg-wrap" style={{ color: 'var(--sg-text-secondary)' }}>
        {dialog.message}
      </p>
      <div className="sg-dialog-actions">
        <SgButton tone="secondary" size="sm" onClick={cancel} data-autofocus={dialog.tone === 'danger' || undefined}>
          {t('取消')}
        </SgButton>
        <SgButton
          data-autofocus={dialog.tone === 'default' || undefined}
          tone={dialog.tone === 'danger' ? 'danger' : 'primary'}
          size="sm"
          onClick={handleConfirm}
          className={dialog.tone === 'warn' ? 'sg-btn-warn' : undefined}
        >
          {dialog.confirmText || t('确认')}
        </SgButton>
      </div>
    </Modal>
  )
}
