import { Panel } from '../components/GlassPanel'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import {
  AlertCircle, Check, CheckCircle2, GripVertical, Pencil, Plus,
  RotateCcw, Route, Save, Trash2, X,
} from 'lucide-react'
import { ApiError, postApi } from '../lib/api'
import { translateCode } from '../lib/i18n'
import type { ClientState, LangCode, RouteGroup, Routing } from '../lib/types'
import { SgButton, SgInput } from '../components/AdaptiveControls'
import { Modal } from '../components/Modal'
import { Spinner } from '../components/Spinner'

interface Props {
  state: ClientState
  t: (key: string, params?: Record<string, string | number>) => string
  lang: LangCode
  ingest: (next: ClientState) => void
  registerUnsavedGuard: (guard: (() => boolean) | null) => void
}

type EditorState = { index: number | null; group: RouteGroup; urls: string }

function emptyGroup(): RouteGroup {
  return { name: '', all_exits: true, members: ['direct', 'reject'], matches: [], rule_sets: [] }
}

function isExternal(id: string) {
  return id.startsWith('https://')
}

function validSource(raw: string) {
  try {
    const url = new URL(raw)
    return isExternal(raw) && raw.length <= 4096 && !/[\s#]/.test(raw) &&
      !url.username && !url.password && url.pathname.toLowerCase().endsWith('.srs')
  } catch {
    return false
  }
}

type Confirmation = { title: string; message: string; action: () => void }

// Display existing pairs together without rewriting stored GeoSite rules.
function visibleSetIds(ids: string[] = []) {
  const pair = ids.includes('cn-domain') && ids.includes('cn-ip')
  return ids.filter((id) => !pair || id !== 'cn-ip').map((id) => {
    if (pair && id === 'cn-domain') return 'cn'
    return id === 'steam-cn' ? 'acl4ssr-steam-cn' : id
  })
}

function clonePolicy(policy: Routing): Routing {
  return {
    final: policy.final === 'direct' ? '' : policy.final ?? '',
    groups: (policy.groups ?? []).map((group) => ({
      name: group.name,
      all_exits: group.all_exits,
      members: [...(group.members ?? [])],
      matches: [...(group.matches ?? [])],
      rule_sets: [...(group.rule_sets ?? [])],
    })),
  }
}

function matchError(value: string): 'domain' | 'ip' | '' {
  const input = value.trim()
  if (!input) return ''
  if (input.includes('/')) {
    const [host, bits, extra] = input.split('/')
    if (extra !== undefined || !/^(0|[1-9]\d{0,2})$/.test(bits)) return 'ip'
    if (host.includes(':')) {
      if (Number(bits) > 128 || !/^[a-f0-9:.]+$/i.test(host)) return 'ip'
      try {
        new URL(`http://[${host}]/`)
        return ''
      } catch {
        return 'ip'
      }
    }
    const parts = host.split('.')
    return Number(bits) <= 32 && parts.length === 4 &&
      parts.every((n) => /^(0|[1-9]\d{0,2})$/.test(n) && Number(n) <= 255) ? '' : 'ip'
  }
  const domain = input.startsWith('=') ? input.slice(1) : input
  if (domain.length > 253 || !domain.includes('.') || /^\d{1,3}(\.\d{1,3}){3}$/.test(domain)) return 'domain'
  return domain.split('.').every((label) => /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/i.test(label)) ? '' : 'domain'
}

export function RoutingPage({ state, t, lang, ingest, registerUnsavedGuard }: Props) {
  const [draft, setDraft] = useState<Routing>(() => clonePolicy(state.routing))
  const [editor, setEditor] = useState<EditorState | null>(null)
  const [confirm, setConfirm] = useState<Confirmation | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [dragIndex, setDragIndex] = useState<number | null>(null)
  const [overIndex, setOverIndex] = useState<number | null>(null)
  const stateRef = useRef(state)
  const policyKey = JSON.stringify(clonePolicy(state.routing))
  const [baseline, setBaseline] = useState(policyKey)
  stateRef.current = state

  const dirty = JSON.stringify(draft) !== baseline
  const conflict = dirty && policyKey !== baseline
  const unsaved = dirty || !!editor
  const dirtyRef = useRef(dirty)
  dirtyRef.current = unsaved
  const groups = draft.groups ?? []
  const targets = state.route_targets ?? []
  const presets = state.rule_set_presets ?? []

  useEffect(() => {
    if (editor || confirm || dirty || baseline === policyKey) return
    setBaseline(policyKey)
    setMessage('')
    setDraft(clonePolicy(state.routing))
    setError('')
  }, [baseline, confirm, dirty, editor, policyKey, state.routing])

  useEffect(() => {
    if (!unsaved) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [unsaved])

  useEffect(() => {
    registerUnsavedGuard(() => {
      if (!dirtyRef.current) return true
      return window.confirm(t('当前分流有未保存的修改，确定离开并放弃这些修改吗？'))
    })
    return () => registerUnsavedGuard(null)
  }, [registerUnsavedGuard, t])

  const presetName = useCallback((id: string) => {
    if (isExternal(id)) {
      const url = new URL(id)
      return url.hostname + ' / ' + url.pathname.split('/').pop()
    }
    if (id === 'cn-domain') return t('中国域名')
    if (id === 'cn-ip') return t('中国 IP')
    const preset = presets.find((item) => item.id === id)
    return preset ? (lang === 'en' ? preset.name_en : preset.name) : id
  }, [lang, presets, t])

  function openEditor(index: number | null) {
    setMessage('')
    setError('')
    const group = index === null ? emptyGroup() : clonePolicy({ groups: [groups[index]] }).groups![0]
    setEditor({ index, group, urls: (group.rule_sets ?? []).filter(isExternal).join('\n') })
  }

  function requestCloseEditor() {
    if (!editor) return
    const original = editor.index === null ? emptyGroup() : groups[editor.index]
    if (JSON.stringify(editor.group) !== JSON.stringify(original) ||
        editor.urls !== (original.rule_sets ?? []).filter(isExternal).join('\n')) {
      setConfirm({
        title: t('放弃未保存的修改？'),
        message: t('关闭后，本次在编辑窗口中的修改将丢失。'),
        action: () => { setEditor(null); setError('') },
      })
    } else {
      setEditor(null)
      setError('')
    }
  }

  function commitEditor(event: FormEvent) {
    event.preventDefault()
    if (!editor) return
    const urls = [...new Set(editor.urls.split('\n').map((url) => url.trim()).filter(Boolean))]
    if (!urls.every(validSource)) {
      setError(t('请填写有效的 HTTPS .srs 地址，每行一个'))
      return
    }
    const group = {
      ...editor.group,
      rule_sets: [...(editor.group.rule_sets ?? []).filter((id) => !isExternal(id)), ...urls],
      name: editor.group.name.trim(),
      matches: [...new Set(editor.group.matches.map((match) => match.trim().toLowerCase()).filter(Boolean))],
    }
    if (!group.name || new TextEncoder().encode(group.name).length > 128 || /\p{Cc}/u.test(group.name)) {
      setError(t('请输入有效的策略组名称'))
      return
    }
    if (targets.includes(group.name) || groups.some((item, index) => index !== editor.index && item.name === group.name)) {
      setError(t('策略组名称不能重复，也不能与出站名称相同'))
      return
    }
    if (!group.members.length || group.members.some((tag) => !targets.includes(tag))) {
      setError(t('请至少选择一个出站目标'))
      return
    }
    if (!group.matches.length && !(group.rule_sets ?? []).length) {
      setError(t('请填写规则集 URL、域名或 IP 网段'))
      return
    }
    const invalid = group.matches.find((match) => matchError(match))
    if (invalid) {
      setError(matchError(invalid) === 'ip' ? t('IP 网段格式无效，请使用 192.0.2.0/24 这样的格式') : t('域名格式无效，请检查：{rule}', { rule: invalid }))
      return
    }
    const nextGroups = [...groups]
    const previousName = editor.index === null ? '' : groups[editor.index].name
    if (editor.index === null) {
      // Specific imports take precedence over broad built-in lists.
      const index = groups.findIndex((g) => g.rule_sets?.some((id) => !isExternal(id)))
      nextGroups.splice(index < 0 ? groups.length : index, 0, group)
    } else nextGroups[editor.index] = group
    const total = nextGroups.reduce((n, g) => n + g.matches.length + (g.rule_sets?.length ?? 0), 0)
    const imports = new Set(nextGroups.flatMap((g) => (g.rule_sets ?? []).filter(isExternal)))
    if (imports.size > 32) {
      setError(t('最多引入 32 个外部规则集'))
      return
    }
    if (total > 1024 || group.members.length > 64 || (group.rule_sets?.length ?? 0) > 32) {
      setError(t('最多 1024 条匹配条件，每组最多 64 个出站和 32 个规则集'))
      return
    }
    setDraft({ ...draft, groups: nextGroups, final: editor.index !== null && draft.final === previousName ? group.name : draft.final })
    setEditor(null)
    setError('')
    setMessage('')
  }

  function updateDraft(next: Routing) {
    setDraft(next)
    setMessage('')
    setError('')
  }

  function reorder(from: number, to: number) {
    if (from === to || from < 0 || to < 0 || from >= groups.length || to >= groups.length) return
    const next = [...groups]
    const [item] = next.splice(from, 1)
    next.splice(to, 0, item)
    updateDraft({ ...draft, groups: next })
  }

  function remove(index: number) {
    const name = groups[index].name
    setConfirm({
      title: t('删除策略组「{name}」？', { name }),
      message: t('删除只影响当前编辑内容，保存草稿后才会写入面板。'),
      action: () => updateDraft({
        groups: groups.filter((_, groupIndex) => groupIndex !== index),
        final: draft.final === name ? '' : draft.final,
      }),
    })
  }

  function reset() {
    setConfirm({
      title: t('恢复默认分流？'),
      message: t('将当前规则替换为六组默认规则，初始出站均为直连。保存草稿并应用后生效。'),
      action: () => {
        updateDraft(clonePolicy(state.routing_defaults))
      },
    })
  }

  function discard() {
    setConfirm({
      title: t('撤销本页未保存的修改？'),
      message: t('将恢复为面板最近保存的分流草稿，不会丢弃其他模块的草稿。'),
      action: () => {
        dirtyRef.current = false
        setBaseline(JSON.stringify(clonePolicy(stateRef.current.routing)))
        setDraft(clonePolicy(stateRef.current.routing))
        setMessage('')
        setError('')
      },
    })
  }

  async function save() {
    setBusy(true)
    setError('')
    setMessage('')
    try {
      const previousPolicyKey = JSON.stringify(stateRef.current.routing)
      const result = await postApi('/api/routing', { ...clonePolicy(draft) }, stateRef.current.csrf)
      if (!result.ok || !result.state) {
        setError(result.code ? translateCode(lang, result.code, result.params) : t('保存失败，请稍后重试'))
        return
      }
      if (JSON.stringify(stateRef.current.routing) !== previousPolicyKey) {
        setMessage(t('分流已保存，但面板同时收到了其他更新，请核对最新草稿'))
        return
      }
      ingest(result.state)
      dirtyRef.current = false
      setBaseline(JSON.stringify(clonePolicy(result.state.routing)))
      setDraft(clonePolicy(result.state.routing))
      setMessage(t('分流草稿已保存，待应用'))
    } catch (cause) {
      setError(cause instanceof ApiError
        ? translateCode(lang, cause.code, cause.params)
        : t('网络请求失败，请检查面板连接状态'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="space-y-4">
      {message && <div role="status" className="sg-routing-notice is-success"><CheckCircle2 size={16} /> <span>{message}</span></div>}
      {error && !editor && <div role="alert" className="sg-routing-notice is-error"><AlertCircle size={16} /> <span>{error}</span></div>}
      {conflict && <div role="alert" className="sg-routing-notice is-error"><AlertCircle size={16} />{t('面板分流已变更，请先撤销本页修改以载入最新草稿。')}</div>}
      <Panel className="sg-card sg-routing-card">
        <div className="sg-routing-section-header">
          <div className="flex items-center gap-2 flex-wrap">
            <h2 className="font-bold">{t('分流规则')} · {groups.length}</h2>
            {dirty && <span className="sg-pill is-warn">{t('有未保存修改')}</span>}
          </div>
          {groups.length > 0 && (
            <SgButton tone="primary" onClick={() => openEditor(null)} disabled={busy || groups.length >= 32} icon={<Plus size={14} />}>
              {t('添加规则')}
            </SgButton>
          )}
        </div>
        {groups.length === 0 ? (
          <div className="px-5 py-10 text-center">
            <Route size={24} className="mx-auto mb-3" style={{ color: 'var(--sg-text-muted)' }} />
            <h3 className="text-sm font-bold mb-4">{t('还没有分流规则')}</h3>
            <SgButton onClick={() => openEditor(null)} icon={<Plus size={14} />}>{t('添加第一条规则')}</SgButton>
          </div>
        ) : (
          <div className="sg-routing-list">
            {groups.map((group, index) => (
              <div
                className={`sg-routing-row${dragIndex === index ? ' is-dragging' : ''}${overIndex === index && dragIndex !== null && dragIndex !== index ? (dragIndex > index ? ' is-drag-over-top' : ' is-drag-over-bottom') : ''}`}
                key={group.name}
                data-routing-index={index}
                draggable={!busy}
                onDragStart={(event) => {
                  if ((event.target as HTMLElement | null)?.closest('button, a, input, textarea')) {
                    event.preventDefault()
                    return
                  }
                  setDragIndex(index)
                  event.dataTransfer.effectAllowed = 'move'
                  event.dataTransfer.setData('text/plain', String(index))
                }}
                onDragOver={(event) => {
                  event.preventDefault()
                  event.dataTransfer.dropEffect = 'move'
                  if (overIndex !== index) setOverIndex(index)
                }}
                onDrop={(event) => {
                  event.preventDefault()
                  if (dragIndex !== null && dragIndex !== index) {
                    reorder(dragIndex, index)
                  }
                  setDragIndex(null)
                  setOverIndex(null)
                }}
                onDragEnd={() => {
                  setDragIndex(null)
                  setOverIndex(null)
                }}
              >
                <span
                  className="sg-routing-drag"
                  aria-hidden="true"
                  onPointerDown={(event) => {
                    if (busy || (event.pointerType !== 'touch' && event.pointerType !== 'pen')) return
                    event.preventDefault()
                    event.currentTarget.setPointerCapture(event.pointerId)
                    setDragIndex(index)
                    setOverIndex(index)
                  }}
                  onPointerMove={(event) => {
                    if (dragIndex === null || (event.pointerType !== 'touch' && event.pointerType !== 'pen')) return
                    const hit = document.elementFromPoint(event.clientX, event.clientY)?.closest<HTMLElement>('[data-routing-index]')
                    const target = hit ? Number(hit.dataset.routingIndex) : Number.NaN
                    if (Number.isInteger(target) && target !== overIndex) setOverIndex(target)
                  }}
                  onPointerUp={(event) => {
                    if (event.pointerType !== 'touch' && event.pointerType !== 'pen') return
                    if (dragIndex !== null && overIndex !== null && dragIndex !== overIndex) {
                      reorder(dragIndex, overIndex)
                    }
                    setDragIndex(null)
                    setOverIndex(null)
                  }}
                  onPointerCancel={() => {
                    setDragIndex(null)
                    setOverIndex(null)
                  }}
                >
                  <GripVertical size={15} />
                </span>
                <div className="sg-routing-order" aria-label={t('优先级 {n}', { n: index + 1 })}>{index + 1}</div>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-bold text-sm sg-wrap">{group.name || t('未命名规则')}</span>
                  </div>
                </div>
                <div className="sg-routing-actions">
                  <SgButton size="sm" onClick={() => openEditor(index)} disabled={busy} icon={<Pencil size={13} />}>{t('编辑')}</SgButton>
                  <SgButton size="sm" tone="quiet" onClick={() => remove(index)} disabled={busy} icon={<Trash2 size={13} />} aria-label={t('删除规则')} title={t('删除规则')} />
                </div>
              </div>
            ))}
          </div>
        )}
        <div className="sg-routing-default p-4 sm:p-5">
          <div className="flex items-center gap-2 flex-wrap">
              <SgButton onClick={reset} disabled={busy} icon={<RotateCcw size={13} />}>{t('恢复默认分流')}</SgButton>
              <div className="flex-1" />
              {dirty && <SgButton onClick={discard} disabled={busy} icon={<X size={13} />}>{t('撤销修改')}</SgButton>}
              <SgButton tone="primary" onClick={() => void save()} disabled={busy || !dirty || conflict} icon={busy ? <Spinner size={13} /> : <Save size={13} />}>
                {busy ? t('保存中…') : t('保存分流草稿')}
              </SgButton>
          </div>
        </div>
      </Panel>

      {editor && (
        <RuleEditor
          editor={editor}
          setEditor={setEditor}
          t={t}
          presetName={presetName}
          error={error}
          setError={setError}
          onSubmit={commitEditor}
          onClose={requestCloseEditor}
        />
      )}

      <Modal open={!!confirm} title={confirm?.title ?? ''} closeLabel={t('关闭')} onClose={() => setConfirm(null)}>
        <p className="text-sm leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>{confirm?.message}</p>
        <div className="flex justify-end gap-2 mt-6">
          <SgButton onClick={() => setConfirm(null)}>{t('取消')}</SgButton>
          <SgButton tone="danger" data-autofocus onClick={() => { const action = confirm?.action; setConfirm(null); action?.() }}>{t('确认')}</SgButton>
        </div>
      </Modal>
    </div>
  )
}

interface RuleEditorProps {
  editor: EditorState
  setEditor: (editor: EditorState) => void
  t: Props['t']
  presetName: (id: string) => string
  error: string
  setError: (error: string) => void
  onSubmit: (event: FormEvent) => void
  onClose: () => void
}

function RuleEditor({
  editor, setEditor, t, presetName, error, setError, onSubmit, onClose,
}: RuleEditorProps) {
  const group = editor.group
  const selectedSets = visibleSetIds(group.rule_sets).filter((id) => !isExternal(id))
  const matches = group.matches.join('\n')
  const invalidMatch = group.matches.map((match) => ({ match, kind: matchError(match) })).find((item) => item.kind)

  function patch(next: Partial<RouteGroup>) {
    setEditor({ ...editor, group: { ...group, ...next } })
    setError('')
  }

  function toggleSet(id: string) {
    const kept = (group.rule_sets ?? []).filter((item) => {
      if (id === 'cn' && (item === 'cn-domain' || item === 'cn-ip')) return false
      if (id === 'acl4ssr-steam-cn' && item === 'steam-cn') return false
      return item !== id
    })
    patch({ rule_sets: selectedSets.includes(id) ? kept : [...kept, id] })
  }

  return (
    <Modal
      open
      title={editor.index === null ? t('添加分流规则') : t('编辑分流规则')}
      closeLabel={t('关闭')}
      maxWidth="max-w-lg"
      onClose={onClose}
    >
      <form onSubmit={onSubmit}>
        <fieldset className="space-y-5 min-w-0">
          <section>
            <h4 className="sg-routing-form-title"><span>1</span>{t('基本信息')}</h4>
            <SgInput
              className="w-full"
              data-autofocus
              aria-label={t('规则名称')}
              placeholder={t('例如：GitHub、OpenAI')}
              value={group.name}
              onChange={(event) => patch({ name: event.target.value })}
              maxLength={128}
            />
          </section>

          <section>
            <h4 className="sg-routing-form-title"><span>2</span>{t('匹配条件')}</h4>
            <div className="sg-routing-form-block">
              <label className="block text-xs font-semibold mb-2" htmlFor="routing-urls">{t('外部规则集（SRS）')}</label>
              {selectedSets.length > 0 && (
                <div className="flex flex-wrap gap-1.5 mb-2.5">
                  {selectedSets.map((id) => (
                    <button type="button" key={id} className="sg-routing-selected" onClick={() => toggleSet(id)} title={t('点击移除')}>
                      {presetName(id)} <X size={12} />
                    </button>
                  ))}
                </div>
              )}
              <textarea id="routing-urls" rows={3} spellCheck={false} autoCapitalize="none"
                className="sg-input block w-full font-mono text-xs p-3"
                placeholder="https://example.org/rules.srs" value={editor.urls}
                onChange={(event) => { setEditor({ ...editor, urls: event.target.value }); setError('') }}
                aria-describedby="routing-url-help" />
              <p id="routing-url-help" className="mt-2 text-xs leading-relaxed text-[var(--sg-text-secondary)]">
                {t('每行一个 HTTPS 地址')}
              </p>
            </div>

            <div className="sg-routing-form-block mt-4">
              <label className="block text-xs font-semibold mb-2" htmlFor="routing-custom-matches">{t('自定义域名 / IP 网段')}</label>
              <textarea
                id="routing-custom-matches"
                className="sg-input block w-full font-mono text-xs p-3"
                rows={3}
                spellCheck={false}
                autoCapitalize="none"
                placeholder={'example.org\n=app.example.net\n192.0.2.0/24'}
                value={matches}
                onChange={(event) => patch({ matches: event.target.value.split('\n') })}
                aria-invalid={!!invalidMatch}
                aria-describedby="routing-custom-help"
              />
              <p id="routing-custom-help" className="mt-2 text-xs leading-relaxed text-[var(--sg-text-secondary)]" style={invalidMatch ? { color: 'var(--sg-danger)' } : undefined}>
                {invalidMatch
                  ? invalidMatch.kind === 'ip' ? t('IP 网段格式无效，请使用 192.0.2.0/24 这样的格式') : t('域名格式无效，请检查：{rule}', { rule: invalidMatch.match })
                  : t('每行一条，域名前加 = 仅匹配该域名')}
              </p>
            </div>
          </section>
        </fieldset>
        {error && <div role="alert" className="sg-routing-notice is-error mt-4"><AlertCircle size={16} /><span>{error}</span></div>}
        <div className="sg-routing-modal-footer">
          <SgButton onClick={onClose}>{t('取消')}</SgButton>
          <SgButton type="submit" tone="primary" icon={<Check size={14} />}>{editor.index === null ? t('添加规则') : t('保存规则')}</SgButton>
        </div>
      </form>
    </Modal>
  )
}
