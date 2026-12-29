import { useEffect, useRef, useState } from 'react'
import { EditorView, keymap, lineNumbers } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { bracketMatching, HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { json, jsonParseLinter } from '@codemirror/lang-json'
import { linter } from '@codemirror/lint'
import { tags } from '@lezer/highlight'
import { Panel } from '../components/GlassPanel'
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

const example = JSON.stringify({
  log: { level: 'info' },
  dns: { servers: [{ type: 'udp', tag: 'resolver', server: '1.1.1.1' }], final: 'resolver' },
  route: { rules: [{ domain_suffix: 'example.org', outbound: 'direct' }] },
}, null, 2)

const theme = EditorView.theme({
  '&': { height: 'clamp(320px, 52vh, 720px)', color: 'var(--sg-text)' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': { fontFamily: '"JetBrains Mono", monospace', fontSize: '13px', lineHeight: '1.8' },
  '.cm-content': { padding: '14px 8px', caretColor: 'var(--sg-accent)' },
  '.cm-gutters': { background: 'transparent', color: 'var(--sg-text-muted)', borderColor: 'var(--sg-border)' },
  '.cm-lineNumbers .cm-gutterElement': { padding: '0 12px' },
})

export default function CustomPage({ state, t, tCode, ingest, registerUnsavedGuard }: Props) {
  const [view, setView] = useState<ApiResult['custom']>()
  const [dirty, setDirty] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [showExample, setShowExample] = useState(false)
  const host = useRef<HTMLDivElement>(null)
  const editor = useRef<EditorView | null>(null)
  const pending = state.pending_items.some(item => item.op === 'custom')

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
    if (dirty || busy) return
    let current = true
    postApi('/api/custom', { action: 'read' }, state.csrf).then(res => {
      if (!current) return
      if (res.custom) setView(res.custom)
      else setError(res.code)
    }).catch(() => {
      if (current) setError('custom_invalid')
    })
    return () => { current = false }
  }, [state.csrf, pending, dirty, busy])

  useEffect(() => {
    if (!host.current || !view) return
    const cm = new EditorView({
      parent: host.current, doc: view.document,
      extensions: [
        theme, lineNumbers(), json(), bracketMatching(), history(), linter(jsonParseLinter()),
        EditorView.contentAttributes.of({ 'aria-label': 'JSON', spellcheck: 'false' }),
        syntaxHighlighting(HighlightStyle.define([
          { tag: tags.propertyName, color: 'var(--sg-accent-text)' },
          { tag: [tags.bool, tags.number], color: 'var(--sg-accent)', fontWeight: '600' },
        ])),
        keymap.of([indentWithTab, ...defaultKeymap, ...historyKeymap]),
        EditorView.updateListener.of(update => {
          if (update.docChanged) {
            setDirty(update.state.doc.toString() !== view.document)
            setError('')
          }
        }),
      ],
    })
    editor.current = cm
    return () => { cm.destroy(); editor.current = null }
  }, [view])

  function replace(format: boolean) {
    const cm = editor.current
    if (!cm) return
    try {
      const insert = format ? JSON.stringify(JSON.parse(cm.state.doc.toString()), null, 2) : '{}'
      cm.dispatch({ changes: { from: 0, to: cm.state.doc.length, insert } })
      cm.focus()
    } catch { setError('custom_invalid') }
  }

  async function save() {
    if (!view || !editor.current || busy) return
    setBusy(true)
    setError('')
    try {
      const document = editor.current.state.doc.toString()
      const res = await postApi('/api/custom', { action: 'save', revision: view.revision, document }, state.csrf)
      if (res.ok && res.state) {
        setDirty(false)
        ingest(res.state)
      } else setError(res.code)
    } catch { setError('custom_invalid') }
    finally { setBusy(false) }
  }

  return (
    <Panel className="sg-card min-w-0 p-5 sm:p-6 space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <h2 className="text-base font-bold tracking-tight">{t('自定义服务端')}</h2>
        <span role="status" className="text-xs" style={{ color: 'var(--sg-text-muted)' }}>
          {dirty ? t('未保存') : pending ? t('待生效') : ''}
        </span>
        <div className="flex gap-2 ml-auto">
          <SgButton tone="secondary" size="sm" onClick={() => setShowExample(true)}>{t('示例')}</SgButton>
          <SgButton tone="secondary" size="sm" disabled={!view || busy} onClick={() => replace(true)}>{t('格式化')}</SgButton>
        </div>
      </div>
      {state.manual_config && <p className="sg-callout is-warn text-xs">{t('旧版手动配置仍在运行，未自动导入。保存草稿并应用后会备份并替换旧文件。')}</p>}
      <div ref={host} inert={busy} className="sg-input overflow-hidden focus-within:ring-2 focus-within:ring-[var(--sg-accent)]" />
      {error && <p role="alert" className="sg-callout is-danger text-xs">{tCode(error)}</p>}
      <div className="flex flex-wrap justify-end gap-2">
        <SgButton tone="secondary" size="sm" disabled={!view || busy} onClick={() => replace(false)}>{t('清空')}</SgButton>
        <SgButton tone="primary" size="sm" disabled={!view || busy || (!dirty && !(state.manual_config && !pending))}
          onClick={() => void save()} icon={busy ? <Spinner size={13} /> : undefined}>{t('保存草稿')}</SgButton>
      </div>
      <Modal open={showExample} title={t('示例')} closeLabel={t('关闭')} onClose={() => setShowExample(false)}>
        <pre className="text-xs overflow-auto leading-6">{example}</pre>
      </Modal>
    </Panel>
  )
}
