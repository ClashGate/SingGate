import { useEffect, useState } from 'react'
import { postApi } from '../lib/api'
import type { ApiResult, ClientState } from '../lib/types'

interface Props {
  state: ClientState
  t: (key: string) => string
  tCode: (code: string) => string
  ingest: (next: ClientState) => void
}

export function CustomPage({ state, t, tCode, ingest }: Props) {
  const [view, setView] = useState<ApiResult['custom']>()
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [reload, setReload] = useState(0)
  const [confirm, setConfirm] = useState<'apply' | 'restore' | null>(null)

  useEffect(() => {
    let current = true
    setView(undefined)
    setText('')
    setConfirm(null)
    setError('')
    postApi('/api/custom', { action: 'read' }, state.csrf).then(res => {
      if (!current) return
      if (res.custom) {
        setView(res.custom)
        setText(res.custom.document)
      } else setError(res.code)
    }).catch(() => { if (current) setError('custom_invalid') })
    return () => { current = false }
  }, [state.csrf, state.custom_active, reload])

  async function commit() {
    if (!view || !confirm || busy) return
    setBusy(true)
    setError('')
    try {
      const body = { action: confirm, revision: view.revision, document: confirm === 'apply' ? text : '' }
      const res = await postApi('/api/custom', body, state.csrf)
      if (res.ok && res.state) {
        ingest(res.state)
        setReload(n => n + 1)
      } else setError(res.code)
    } catch {
      setError('custom_invalid')
    } finally {
      setBusy(false)
      setConfirm(null)
    }
  }

  return (
    <section className="sg-card p-5 space-y-4">
      <div className="flex flex-wrap gap-3 items-center justify-between">
        <h2 className="text-lg font-bold">{t('自定义服务端')}</h2>
        <strong className="text-sm">{state.custom_active ? t('自定义模式') : t('默认模式')}</strong>
      </div>
      <p className="text-sm">{t('仅修改日志级别（warn、error、fatal）、时间戳、选择器默认成员及路由。支持已有出站、精确域名、域名后缀、IP 网段和内联规则集。')}</p>
      <p className="text-sm opacity-80">{t('凭证由系统保管。请勿粘贴密钥或更改监听、文件路径和远程资源。退出后恢复原始配置，未提交的编辑不会保存。')}</p>
      <p className="text-sm opacity-80">{t('集群入站的首条直连规则由系统维护，请勿改动。')}</p>
      {state.pending_count > 0 && <p role="alert">{t('请先应用或丢弃现有草稿。')}</p>}
      {view && <textarea aria-label="config.json" className="sg-input w-full font-mono text-xs leading-5 p-4"
        rows={23} wrap="off" spellCheck={false} autoComplete="off" autoCapitalize="off"
        value={text} disabled={busy} onChange={e => { setText(e.target.value); setConfirm(null); setError('') }} />}
      {error && <p role="alert" className="text-sm font-semibold">{tCode(error)}</p>}
      {confirm ? (
        <div className="flex flex-wrap items-center gap-3">
          <p className="text-sm">{t('操作会重载内核并中断现有连接。确认继续？')}</p>
          <button disabled={busy} className="sg-btn-primary" onClick={commit}>
            {busy ? t('应用中…') : confirm === 'restore' ? t('确认恢复默认配置') : t('确认应用自定义配置')}
          </button>
          <button disabled={busy} className="sg-btn-secondary" onClick={() => setConfirm(null)}>{t('取消')}</button>
        </div>
      ) : (
        <div className="flex flex-wrap items-center gap-3">
          <button disabled={!view || busy || state.pending_count > 0 || !text.trim()} className="sg-btn-primary"
            onClick={() => setConfirm('apply')}>{t('校验并应用自定义配置')}</button>
          {view?.active && <button className="sg-btn-secondary" onClick={() => setConfirm('restore')}>{t('退出并恢复默认配置')}</button>}
          <button disabled={busy} className="sg-btn-secondary" onClick={() => setReload(n => n + 1)}>{t('重新载入线上配置')}</button>
        </div>
      )}
    </section>
  )
}
