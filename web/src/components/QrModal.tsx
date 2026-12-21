import { useEffect, useState } from 'react'
import QRCode from 'qrcode'
import { SgButton } from './AdaptiveControls'
import { Modal } from './Modal'

interface QrModalProps {
  open: boolean
  title: string
  caption: string
  value: string
  closeLabel: string
  onClose: () => void
}

export function QrModal({ open, title, caption, value, closeLabel, onClose }: QrModalProps) {
  const [dataUrl, setDataUrl] = useState('')

  useEffect(() => {
    if (!open || !value) {
      setDataUrl('')
      return
    }
    let alive = true
    QRCode.toDataURL(value, {
      width: 240,
      margin: 2,
      errorCorrectionLevel: 'M',
      color: { dark: '#111318', light: '#ffffff' },
    })
      .then((url) => {
        if (alive) setDataUrl(url)
      })
      .catch(() => {
        if (alive) setDataUrl('')
      })
    return () => {
      alive = false
    }
  }, [open, value])

  return (
    <Modal open={open} title={title} closeLabel={closeLabel} maxWidth="max-w-sm" onClose={onClose}>
      <div className="flex flex-col items-center gap-3.5 py-2">
        <div className="w-52 h-52 rounded-2xl bg-white p-2.5 border border-black/10 flex items-center justify-center shadow-sm">
          {dataUrl && <img src={dataUrl} alt={title} className="w-full h-full rounded-lg" />}
        </div>
        <p className="text-xs text-center leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
          {caption}
        </p>
      </div>
      <div className="flex justify-end pt-3">
        <SgButton tone="secondary" size="sm" onClick={onClose}>
          {closeLabel}
        </SgButton>
      </div>
    </Modal>
  )
}
