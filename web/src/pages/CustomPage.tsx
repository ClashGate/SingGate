import { useEffect, useRef, useState } from 'react'
import { BookOpen, Braces, ListTree, RotateCcw, Save } from 'lucide-react'
import { EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { bracketMatching, foldGutter, HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { json, jsonParseLinter } from '@codemirror/lang-json'
import { linter } from '@codemirror/lint'
import { tags } from '@lezer/highlight'
import { Panel } from '../components/GlassPanel'
import { ApiError, postApi } from '../lib/api'
import type { ApiResult, ClientState } from '../lib/types'
import { SgButton } from '../components/AdaptiveControls'
import { Modal } from '../components/Modal'
import { useUnsavedGuard, type RegisterUnsavedGuard } from '../lib/useUnsavedGuard'
import { Spinner } from '../components/Spinner'

interface Props {
  registerUnsavedGuard: RegisterUnsavedGuard
  state: ClientState
  t: (key: string) => string
  tCode: (code: string, params?: Record<string, string | number>) => string
  ingest: (next: ClientState) => void
}

const example = JSON.stringify({
  inbounds: [{ id: 'in1', type: 'hysteria2', tag: 'Home', listen_port: 24443 }],
  outbounds: [{ id: 'src1/0', type: 'socks', tag: 'Office', server: '192.0.2.10', server_port: 1080 }],
  route: {
    rules: [{ name: 'Work', members: ['Office', 'direct'], matches: ['example.org', '192.0.2.0/24'] }],
    final: 'direct',
  },
  log: { level: 'info' },
  dns: { servers: [{ type: 'udp', tag: 'resolver', server: '1.1.1.1' }], final: 'resolver' },
}, null, 2)

const theme = EditorView.theme({
  '&': { height: 'clamp(320px, 52vh, 720px)', color: 'var(--sg-text)' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': { fontFamily: '"JetBrains Mono", monospace', fontSize: '13px', lineHeight: '1.8' },
  '.cm-activeLine, .cm-activeLineGutter': { background: 'color-mix(in srgb, var(--sg-accent) 7%, transparent)' },
  '.cm-activeLineGutter': { color: 'var(--sg-accent-text)' },
  '.cm-content': { padding: '14px 8px', caretColor: 'var(--sg-accent)' },
  '.cm-gutters': { background: 'transparent', color: 'var(--sg-text-muted)', borderColor: 'var(--sg-border)' },
  '.cm-lineNumbers .cm-gutterElement': { padding: '0 12px' },
})

export default function CustomPage({ state, t, tCode, ingest, registerUnsavedGuard }: Props) {
  const [view, setView] = useState<NonNullable<ApiResult['custom']> & { observed?: string }>()
  const [retry, setRetry] = useState(0)
  const [loading, setLoading] = useState(true)
  const [readError, setReadError] = useState('')
  const [dirty, setDirty] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [showExample, setShowExample] = useState(false)
  const host = useRef<HTMLDivElement>(null)
  const editor = useRef<EditorView | null>(null)
  const hasFragment = state.pending_items.some(item => item.op === 'custom')
  const pending = state.pending_items.some(item => item.op !== 'reset-sub' && item.op !== 'client-routing')

  // A read can be newer than the last state poll. Only a third revision conflicts.
  const stale = dirty && !!state.custom_revision && state.custom_revision !== view?.observed && state.custom_revision !== view?.revision
  const locked = loading || busy || !view || !!readError

  useUnsavedGuard(dirty, t('放弃未保存的修改？'), registerUnsavedGuard)

  useEffect(() => {
    if (dirty || busy) return
    let current = true
    setLoading(true)
    setReadError('')
    postApi('/api/custom', { action: 'read' }, state.csrf).then(res => {
      if (!current) return
      if (res.custom) {
        const next = res.custom
        const sameText = editor.current?.state.doc.toString() === next.document
        setView(prev => sameText && prev?.revision === next.revision ? prev : { ...next, observed: state.custom_revision })
      } else setReadError(tCode(res.code, res.params))
    }).catch(cause => {
      if (current) setReadError(cause instanceof ApiError ? tCode(cause.code) : t('网络请求失败，请检查面板连接状态'))
    }).finally(() => { if (current) setLoading(false) })
    return () => { current = false }
  }, [state.csrf, state.custom_revision, retry, dirty, busy, t, tCode])

  useEffect(() => {
    if (!host.current || !view) return
    const cm = new EditorView({
      parent: host.current, doc: view.document,
      extensions: [
        theme, lineNumbers(), highlightActiveLine(), highlightActiveLineGutter(), foldGutter(),
        json(), bracketMatching(), history(), linter(jsonParseLinter()),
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
    if (!cm || !view) return
    try {
      const insert = format ? JSON.stringify(JSON.parse(cm.state.doc.toString()), null, 2) : view.document
      cm.dispatch({ changes: { from: 0, to: cm.state.doc.length, insert } })
      cm.focus()
    } catch { setError(tCode('custom_invalid')) }
  }

  async function save() {
    if (!view || !editor.current || locked || stale) return
    setBusy(true)
    setError('')
    try {
      const document = editor.current.state.doc.toString()
      const res = await postApi('/api/custom', { action: 'save', revision: view.revision, document }, state.csrf)
      if (res.ok && res.state) {
        setDirty(false)
        setView(undefined)
        ingest(res.state)
      } else setError(tCode(res.code, res.params))
    } catch (cause) {
      setError(cause instanceof ApiError ? tCode(cause.code) : t('网络请求失败，请检查面板连接状态'))
    } finally { setBusy(false) }
  }

  return (
    <Panel className="sg-card min-w-0 p-5 sm:p-6 space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <Braces size={18} className="text-[var(--sg-accent-text)]" aria-hidden />
        <h2 className="text-base font-bold tracking-tight">{t('自定义服务端')}</h2>
        <span role="status">
          {loading && <Spinner size={13} />}
          {!loading && view && !readError && <span className={`sg-pill ${dirty || pending ? 'is-warn' : 'is-live'}`}>
            {dirty ? t('未保存') : pending ? t('待生效') : t('已同步')}
          </span>}
        </span>
        <div className="flex gap-2 ml-auto">
          <SgButton icon={<BookOpen size={14} />} onClick={() => setShowExample(true)}>{t('示例')}</SgButton>
          <SgButton icon={<ListTree size={14} />} disabled={locked} onClick={() => replace(true)}>{t('格式化')}</SgButton>
        </div>
      </div>
      {state.manual_config && <p className="sg-callout is-warn text-xs">{t('旧版手动配置仍在运行，未自动导入。保存草稿并应用后会备份并替换旧文件。')}</p>}
      {readError ? (
        <div role="alert" className="sg-callout is-danger text-xs flex flex-wrap items-center justify-between gap-2">
          {readError}
          <SgButton icon={<RotateCcw size={13} />} onClick={() => setRetry(n => n + 1)}>{t('重试')}</SgButton>
        </div>
      ) : null}
      <div ref={host} hidden={!view} inert={locked} className="sg-input overflow-hidden focus-within:ring-2 focus-within:ring-[var(--sg-accent)]" />
      {(stale || error) && <p role="alert" className="sg-callout is-danger text-xs">{stale ? tCode('custom_stale') : error}</p>}
      <div className="flex flex-wrap items-center justify-end gap-2">
        <SgButton icon={<RotateCcw size={13} />} disabled={!dirty || busy} onClick={() => replace(false)}>{t('撤销修改')}</SgButton>
        <SgButton tone="primary" disabled={locked || stale || (!dirty && !(state.manual_config && !hasFragment))}
          onClick={() => void save()} icon={busy ? <Spinner size={13} /> : <Save size={13} />}>{t('保存草稿')}</SgButton>
      </div>
      <Modal open={showExample} title={t('示例')} closeLabel={t('关闭')} onClose={() => setShowExample(false)}>
        <p className="text-xs mb-3">{t('保留原节点的 id 和 type。分流规则的 members 使用出站标签，首项为默认出站。')}</p>
        <pre className="text-xs overflow-auto max-h-[55vh] leading-6">{example}</pre>
      </Modal>
    </Panel>
  )
}
