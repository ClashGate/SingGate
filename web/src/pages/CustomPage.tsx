import { Panel } from '../components/GlassPanel'
import { useEffect, useRef, useState } from 'react'
import { AlignLeft, Download, FileUp, RotateCcw } from 'lucide-react'
import { postApi } from '../lib/api'
import type { ApiResult, ClientState } from '../lib/types'
import { SgButton, SgLinkButton } from '../components/AdaptiveControls'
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
  const [syntaxError, setSyntaxError] = useState('')
  const [reload, setReload] = useState(0)
  const [confirm, setConfirm] = useState<'apply' | 'restore' | 'reload' | 'load-file' | null>(null)
  const [pendingFileText, setPendingFileText] = useState<string | null>(null)
  const dirty = !!view && text !== view.document
  const mode = dirty ? view.active : !!state.custom_active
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

  const fileRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    let current = true
    setView(undefined)
    setText('')
    setConfirm(null)
    setPendingFileText(null)
    setError('')
    setSyntaxError('')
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
  }, [state.csrf, mode, reload])

  async function commit() {
    if (!view || !confirm || confirm === 'reload' || confirm === 'load-file' || busy) return
    setBusy(true)
    setError('')
    setSyntaxError('')
    try {
      const body = { action: confirm, revision: view.revision, document: confirm === 'apply' ? text : '' }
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

  async function loadFile(file: File | undefined) {
    if (!file) return
    if (file.size > 512 * 1024) {
      setError('custom_invalid')
      return
    }
    try {
      const contents = await file.text()
      if (dirty) {
        setPendingFileText(contents)
        setConfirm('load-file')
        return
      }
      setText(contents)
      setConfirm(null)
      setError('')
      setSyntaxError('')
    } catch {
      setError('custom_invalid')
    } finally {
      if (fileRef.current) fileRef.current.value = ''
    }
  }

  function formatJSON() {
    try {
      const parsed = JSON.parse(text)
      setText(JSON.stringify(parsed, null, 2) + '\n')
      setSyntaxError('')
      setError('')
    } catch (err) {
      setSyntaxError(err instanceof Error ? err.message : t('JSON 语法无效'))
    }
  }

  return (
    <div className="space-y-6">
      <Panel className="sg-card p-5 sm:p-6 space-y-5">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div className="space-y-1.5">
            <div className="flex items-center gap-2.5 flex-wrap">
              <h2 className="text-base font-bold tracking-tight">{t('自定义服务端')}</h2>
              <span className={`sg-pill ${state.custom_active ? 'is-warn' : 'is-live'}`}>
                {state.custom_active ? t('当前：自定义配置') : t('当前：默认服务端模板')}
              </span>
            </div>
            <p className="text-xs" style={{ color: 'var(--sg-text-muted)' }}>
              {t('直接编辑完整的服务端配置，校验通过后立即生效。')}
            </p>
          </div>
          {view?.active && (
            <SgButton
              tone="danger"
              size="sm"
              disabled={busy}
              className="shrink-0"
              onClick={() => setConfirm('restore')}
              icon={busy ? <Spinner size={13} /> : <RotateCcw size={13} />}
            >
              {busy ? t('正在恢复默认服务端模板…') : t('恢复默认服务端模板')}
            </SgButton>
          )}
        </div>

        <div className="sg-callout is-warn">
          <p>{t('请勿修改系统凭证、监听路径或集群首条直连规则；未应用的内容退出后不保留。')}</p>
        </div>

        {state.pending_count > 0 && (
          <p role="alert" className="sg-callout is-warn text-xs font-medium">{t('请先应用或丢弃现有草稿。')}</p>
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
            disabled={busy}
            onChange={(e) => {
              setText(e.target.value)
              setConfirm(null)
              setError('')
              setSyntaxError('')
            }}
          />
        ) : !error && (
          <div className="flex items-center gap-2 py-10 justify-center text-xs" style={{ color: 'var(--sg-text-muted)' }}>
            <Spinner size={15} />
            {t('处理中…')}
          </div>
        )}

        {(error || syntaxError) && (
          <p role="alert" className="sg-callout is-danger text-xs font-medium">
            {syntaxError || tCode(error)}
          </p>
        )}

        <div className="flex flex-wrap items-center gap-2.5">
          <SgButton
            tone="primary"
            size="sm"
            disabled={!view || busy || state.pending_count > 0 || !text.trim()}
            onClick={() => setConfirm('apply')}
          >
            {t('校验并应用自定义配置')}
          </SgButton>
          <SgButton
            tone="secondary"
            size="sm"
            disabled={!view || busy || !text.trim()}
            onClick={formatJSON}
            icon={<AlignLeft size={13} />}
          >
            {t('格式化 JSON')}
          </SgButton>
          <SgLinkButton
            href="/api/custom/schema"
            download="sing-box-schema.json"
            tone="secondary"
            size="sm"
            icon={<Download size={13} />}
          >
            {t('下载 JSON Schema')}
          </SgLinkButton>
          <input
            ref={fileRef}
            type="file"
            accept=".json,.txt"
            className="hidden"
            onChange={(e) => void loadFile(e.target.files?.[0])}
          />
          <SgButton
            tone="secondary"
            size="sm"
            disabled={busy || !view}
            onClick={() => fileRef.current?.click()}
            icon={<FileUp size={13} />}
          >
            {t('从本地文件载入')}
          </SgButton>
          <SgButton
            tone="secondary"
            size="sm"
            disabled={busy}
            onClick={() => {
              if (dirty) setConfirm('reload')
              else setReload(n => n + 1)
            }}
          >
            {t('重新载入线上配置')}
          </SgButton>
        </div>
      </Panel>

      <Modal
        open={!!confirm}
        progress={busy ? confirm === 'restore' ? t('正在恢复默认服务端模板…') : t('正在校验并应用自定义配置…') : undefined}
        title={
          confirm === 'restore'
            ? t('恢复默认服务端模板')
            : confirm === 'reload'
              ? t('重新载入线上配置')
              : confirm === 'load-file'
                ? t('从本地文件载入')
                : t('校验并应用自定义配置')
        }
        maxWidth="max-w-sm"
        closeLabel={t('关闭')}
        onClose={() => { if (!busy) { setConfirm(null); setPendingFileText(null) } }}
      >
        {confirm && (
          <div className="space-y-4">
            <p className="text-sm leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
              {confirm === 'restore'
                ? t('恢复默认服务端模板会重载内核并中断现有连接。确认继续？')
                : confirm === 'reload' || confirm === 'load-file'
                  ? t('放弃未保存的修改？')
                  : t('自定义配置会在确认后重载内核，现有连接将短暂中断。')}
            </p>
            <div className="flex justify-end gap-2 pt-1">
              <SgButton tone="secondary" size="sm" disabled={busy} onClick={() => { setConfirm(null); setPendingFileText(null) }}>
                {t('取消')}
              </SgButton>
              <SgButton
                tone={confirm === 'apply' ? 'primary' : 'danger'}
                size="sm"
                disabled={busy}
                onClick={() => {
                  if (confirm === 'reload') {
                    setConfirm(null)
                    setReload(n => n + 1)
                  } else if (confirm === 'load-file') {
                    if (pendingFileText !== null) {
                      setText(pendingFileText)
                      setError('')
                      setSyntaxError('')
                    }
                    setPendingFileText(null)
                    setConfirm(null)
                  } else {
                    void commit()
                  }
                }}
                icon={busy ? <Spinner size={13} /> : undefined}
              >
                {busy
                  ? t('应用中…')
                  : confirm === 'restore'
                    ? t('确认恢复默认配置')
                    : confirm === 'reload' || confirm === 'load-file'
                      ? t('确认操作')
                      : t('确认应用自定义配置')}
              </SgButton>
            </div>
          </div>
        )}
      </Modal>
    </div>
  )
}
