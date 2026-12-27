import { useEffect, useState, type FormEvent } from 'react'
import { SgButton, SgInput } from './AdaptiveControls'
import { Modal } from './Modal'
import { Spinner } from './Spinner'

interface PasswordModalProps {
  open: boolean
  busy: boolean
  t: (k: string) => string
  onClose: () => void
  onSubmit: (cur: string, next: string, confirm: string) => Promise<boolean>
}

export function PasswordModal({ open, busy, t, onClose, onSubmit }: PasswordModalProps) {
  const [cur, setCur] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')

  useEffect(() => {
    if (!open) {
      setCur('')
      setNext('')
      setConfirm('')
    }
  }, [open])

  const handleClose = () => {
    if (busy) return
    setCur('')
    setNext('')
    setConfirm('')
    onClose()
  }

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    const ok = await onSubmit(cur, next, confirm)
    if (ok) {
      setCur('')
      setNext('')
      setConfirm('')
      onClose()
    }
  }

  return (
    <Modal
      open={open}
      progress={busy ? t('正在更新面板密码…') : undefined}
      title={t('修改面板密码')}
      subtitle={t('更新管理员账号 admin 的登录密码，修改后当前会话保持有效')}
      closeLabel={t('关闭')}
      onClose={handleClose}
    >
      <form onSubmit={handleSubmit} className="space-y-3.5">
        <div>
          <label htmlFor="pw-cur" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
            {t('当前密码')}
          </label>
          <SgInput
            id="pw-cur"
            data-autofocus
            type="password"
            autoComplete="current-password"
            value={cur}
            onChange={(e) => setCur(e.target.value)}
            placeholder={t('请输入当前密码')}
            required
            className="w-full"
          />
        </div>
        <div>
          <label htmlFor="pw-new" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
            {t('新密码')}
          </label>
          <SgInput
            id="pw-new"
            type="password"
            autoComplete="new-password"
            value={next}
            onChange={(e) => setNext(e.target.value)}
            placeholder={t('请输入新密码（至少 8 位）')}
            minLength={8}
            required
            className="w-full"
          />
        </div>
        <div>
          <label htmlFor="pw-confirm" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
            {t('确认新密码')}
          </label>
          <SgInput
            id="pw-confirm"
            type="password"
            autoComplete="new-password"
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
            placeholder={t('请再次输入新密码')}
            minLength={8}
            required
            className="w-full"
          />
        </div>
        <div className="flex items-center justify-end gap-2.5 pt-2">
          <SgButton tone="secondary" size="sm" onClick={handleClose}>
            {t('取消')}
          </SgButton>
          <SgButton
            type="submit"
            tone="primary"
            size="sm"
            disabled={busy}
            icon={busy ? <Spinner size={13} /> : undefined}
          >
            {busy ? t('保存中…') : t('确认修改')}
          </SgButton>
        </div>
      </form>
    </Modal>
  )
}
