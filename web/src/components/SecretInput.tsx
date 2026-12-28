import { useEffect, useRef, useState, type ComponentProps } from 'react'
import { Check, Copy, Eye, EyeOff, TriangleAlert } from 'lucide-react'
import { copyText } from '../lib/clipboard'
import { SgInput } from './AdaptiveControls'

type SecretInputProps = Pick<ComponentProps<typeof SgInput>, 'onChange' | 'placeholder' | 'required' | 'aria-describedby' | 'aria-invalid'> & {
  id: string
  value: string
  t: (key: string) => string
}

export function SecretInput({ id, value, t, ...props }: SecretInputProps) {
  const [visible, setVisible] = useState(false)
  const [status, setStatus] = useState<'copied' | 'failed'>()
  const request = useRef(0)
  useEffect(() => {
    setStatus(undefined)
    return () => { request.current++ }
  }, [value, visible])
  useEffect(() => {
    if (!status) return
    const timer = window.setTimeout(() => setStatus(undefined), 1800)
    return () => clearTimeout(timer)
  }, [status])

  async function copy() {
    if (!visible || !value) return
    const current = ++request.current
    const ok = await copyText(value)
    if (current !== request.current) return
    setStatus(ok ? 'copied' : 'failed')
    if (!ok) {
      const field = document.getElementById(id) as HTMLInputElement | null
      field?.focus()
      field?.select()
    }
  }

  const toggleLabel = visible ? t('隐藏密钥') : t('显示密钥')
  const copyLabel = status === 'copied' ? t('已复制') : status === 'failed' ? t('复制失败，请检查浏览器剪贴板权限') : t('复制密钥')
  return (
    <SgInput
      {...props}
      id={id}
      value={value}
      type={visible ? 'text' : 'password'}
      dir="ltr"
      autoComplete="off"
      autoCapitalize="none"
      spellCheck={false}
      className="min-w-0 flex-1"
      inputClassName="font-mono"
      style={{ paddingRight: '4.5rem' }}
      end={<>
        <button type="button" className="sg-input-clear" aria-controls={id} aria-pressed={visible}
          title={toggleLabel} aria-label={toggleLabel} onClick={() => setVisible(v => !v)}>
          {visible ? <EyeOff size={15} /> : <Eye size={15} />}
        </button>
        <button type="button" className="sg-input-clear disabled:opacity-40" aria-controls={id}
          title={copyLabel} aria-label={copyLabel} disabled={!visible || !value} onClick={() => void copy()}>
          {status === 'copied' ? <Check size={15} /> : status === 'failed' ? <TriangleAlert size={15} /> : <Copy size={15} />}
        </button>
        <span role="status" className="sr-only">{status && copyLabel}</span>
      </>}
    />
  )
}
