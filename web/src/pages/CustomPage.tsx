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
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [reload, setReload] = useState(0)
  const [confirm, setConfirm] = useState<'restore' | null>(null)
  useEffect(() => {
    let current = true
    setView(undefined)
    if (!state.custom_active) return
    setConfirm(null)
    setError('')
    postApi('/api/custom', { action: 'read' }, state.csrf).then(res => {
      if (!current) return
      if (res.custom) {
        setView(res.custom)
      } else setError(res.code)
    }).catch(() => { if (current) setError('custom_invalid') })
    return () => { current = false }
  }, [state.csrf, state.custom_active, reload])
  async function commit() {
    if (!view || !confirm || busy) return
    setBusy(true)
    setError('')
    try {
      const body = { action: confirm, revision: view.revision }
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
      <p className="text-sm">{t('施工中')} · {t('自定义服务端已停用。现有配置保持运行，退出后无法重新启用。')}</p>
      {error && <p role="alert" className="text-sm font-semibold">{tCode(error)}</p>}
      {confirm ? (
        <div className="flex flex-wrap items-center gap-3">
          <p className="text-sm">{t('操作会重载内核并中断现有连接。确认继续？')}</p>
          <button disabled={busy} className="sg-btn-primary" onClick={commit}>
            {busy ? t('应用中…') : t('确认恢复默认配置')}
          </button>
          <button disabled={busy} className="sg-btn-secondary" onClick={() => setConfirm(null)}>{t('取消')}</button>
        </div>
      ) : (
        <div className="flex flex-wrap items-center gap-3">
          {view?.active && <button className="sg-btn-secondary" onClick={() => setConfirm('restore')}>{t('退出并恢复默认配置')}</button>}
        </div>
      )}
    </section>
  )
}
