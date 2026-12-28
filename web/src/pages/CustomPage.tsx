import { Panel } from '../components/GlassPanel'
import { useEffect, useState } from 'react'
import { postApi } from '../lib/api'
import type { ApiResult, ClientState } from '../lib/types'
import { SgButton } from '../components/AdaptiveControls'
import { Modal } from '../components/Modal'
import { Spinner } from '../components/Spinner'

interface Props {
  registerUnsavedGuard: (guard: (() => string) | null) => void
  state: ClientState
  t: (key: string) => string
  tCode: (code: string) => string
  ingest: (next: ClientState) => void
}

export function CustomPage({ state, t, tCode, ingest, registerUnsavedGuard }: Props) {
  const [view, setView] = useState<ApiResult['custom']>()
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [reload, setReload] = useState(0)
  const [confirm, setConfirm] = useState<'apply' | 'reset' | null>(null)
  const dirty = !!view && text !== view.document
  const editing = !!state.custom_active
  useEffect(() => {
    if (!dirty) return
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', warn)
    registerUnsavedGuard(() => t('放弃未保存的修改？'))
    return () => {
      registerUnsavedGuard(null)
      window.removeEventListener('beforeunload', warn)
    }
  }, [dirty, registerUnsavedGuard, t])

  useEffect(() => {
    let current = true
    setView(undefined)
    setText('')
    setConfirm(null)
    setError('')
    postApi('/api/custom', { action: 'read' }, state.csrf).then((res) => {
      if (!current) return
      if (res.custom) {
        setView(res.custom)
        setText(res.custom.document)
      } else setError(res.code)
    }).catch(() => {
      if (current) setError('custom_invalid')
    })
    return () => { current = false }
  }, [state.csrf, editing, reload])

  async function commit() {
    if (!view || confirm !== 'apply' || busy) return
    setBusy(true)
    setError('')
    try {
      const body = { action: 'apply', revision: view.revision, document: text }
      const res = await postApi('/api/custom', body, state.csrf)
      if (res.ok && res.state) {
        ingest(res.state)
        if (confirm === 'apply') setView((prev) => prev ? { ...prev, active: true, document: text } : prev)
        setReload((n) => n + 1)
      } else setError(res.code)
    } catch {
      setError('custom_invalid')
    } finally {
      setBusy(false)
      setConfirm(null)
    }
  }

  async function resetConfig() {
    if (!view || confirm !== 'reset' || busy) return
    setBusy(true)
    setError('')
    try {
      const res = await postApi('/api/custom', { action: 'reset', revision: view.revision }, state.csrf)
      if (res.ok && res.state) {
        ingest(res.state)
        setReload((n) => n + 1)
      } else setError(res.code)
    } catch {
      setError('custom_invalid')
    } finally {
      setBusy(false)
      setConfirm(null)
    }
  }

  return (
    <div className="space-y-6">
      <Panel className="sg-card p-5 sm:p-6 space-y-5">
        <h2 className="text-base font-bold tracking-tight">{t('自定义服务端')}</h2>

        {state.pending_count > 0 && (
          <p role="status" className="sg-callout is-warn text-xs font-medium">
            {t('面板还有未应用的草稿。保存不会应用它们；关闭自定义服务端后可在首页应用草稿，或点「重置为默认配置」按面板当前状态重写此文件。')}
          </p>
        )}

        {view ? (
          <textarea
            aria-label="config.json"
            className="sg-input w-full font-mono text-[13px] leading-6 p-5 min-h-[320px] lg:h-[clamp(320px,48vh,720px)]"
            rows={20}
            wrap="off"
            spellCheck={false}
            autoComplete="off"
            autoCapitalize="off"
            value={text}
            disabled={busy || !editing}
            onChange={(e) => {
              setText(e.target.value)
              setConfirm(null)
              setError('')
            }}
          />
        ) : !error && (
          <div className="flex items-center gap-2 py-10 justify-center text-xs" style={{ color: 'var(--sg-text-muted)' }}>
            <Spinner size={15} />
            {t('处理中…')}
          </div>
        )}

        {error && (
          <p role="alert" className="sg-callout is-danger text-xs font-medium">
            {tCode(error)}
          </p>
        )}

        <div className="flex flex-wrap items-center gap-2.5">
          <SgButton
            tone="primary"
            size="sm"
            disabled={!editing || !view || busy || !text.trim()}
            onClick={() => setConfirm('apply')}
          >
            {t('校验并保存配置')}
          </SgButton>
          <SgButton
            tone="danger"
            size="sm"
            disabled={!editing || !view || busy}
            onClick={() => setConfirm('reset')}
          >
            {t('重置为默认配置')}
          </SgButton>
        </div>
      </Panel>

      <Modal
        open={!!confirm}
        progress={busy ? (confirm === 'reset' ? t('正在重置配置…') : t('正在校验并保存配置…')) : undefined}
        title={confirm === 'reset' ? t('重置为默认配置') : t('校验并保存配置')}
        maxWidth="max-w-sm"
        closeLabel={t('关闭')}
        onClose={() => { if (!busy) setConfirm(null) }}
      >
        {confirm && (
          <div className="space-y-4">
            <p className="text-sm leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
              {confirm === 'reset'
                ? t('将用面板当前状态编译的默认配置替换这份文件，并重载内核。自定义服务端保持打开，现有连接会短暂中断。')
                : t('校验通过后才会写入这份配置，并重载内核，现有连接会短暂中断。')}
            </p>
            <div className="flex justify-end gap-2 pt-1">
              <SgButton tone="secondary" size="sm" disabled={busy} onClick={() => setConfirm(null)}>
                {t('取消')}
              </SgButton>
              <SgButton
                tone={confirm === 'apply' ? 'primary' : 'danger'}
                size="sm"
                disabled={busy}
                onClick={() => { if (confirm === 'reset') void resetConfig(); else void commit() }}
                icon={busy ? <Spinner size={13} /> : undefined}
              >
                {busy ? t('应用中…') : confirm === 'reset' ? t('确认重置') : t('确认保存配置')}
              </SgButton>
            </div>
          </div>
        )}
      </Modal>
    </div>
  )
}
