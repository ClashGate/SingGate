import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import {
  AlertCircle, ArrowDown, ArrowUp, Check, CheckCircle2, ChevronRight, Info, Pencil, Plus,
  RotateCcw, Route, Save, Search, Trash2, X,
} from 'lucide-react'
import { ApiError, postApi } from '../lib/api'
import { translateCode } from '../lib/i18n'
import type { ClientState, LangCode, RouteGroup, Routing } from '../lib/types'
import { SgButton, SgInput, SgSelect } from '../components/AdaptiveControls'
import { Modal } from '../components/Modal'
import { Spinner } from '../components/Spinner'

interface Props {
  state: ClientState
  t: (key: string, params?: Record<string, string | number>) => string
  lang: LangCode
  ingest: (next: ClientState) => void
  registerUnsavedGuard: (guard: (() => boolean) | null) => void
}

type EditorState = { index: number | null; group: RouteGroup }
type Confirmation = { title: string; message: string; action: () => void }

function clonePolicy(policy: Routing): Routing {
  return {
    final: policy.final ?? '',
    groups: (policy.groups ?? []).map((group) => ({
      name: group.name,
      members: [...(group.members ?? [])],
      matches: [...(group.matches ?? [])],
      rule_sets: [...(group.rule_sets ?? [])],
    })),
  }
}

function matchError(value: string): 'domain' | 'ip' | '' {
  const input = value.trim()
  if (!input) return ''
  // IP prefixes are authoritatively validated by Go's netip.ParsePrefix.
  if (input.includes('/')) return ''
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
  const stateRef = useRef(state)
  const policyKey = JSON.stringify(state.routing)
  stateRef.current = state

  const dirty = JSON.stringify(draft) !== JSON.stringify(clonePolicy(state.routing))
  const dirtyRef = useRef(dirty)
  dirtyRef.current = dirty
  const groups = draft.groups ?? []
  const targets = state.route_targets ?? []
  const presets = state.rule_set_presets ?? []
  const targetLabel = useCallback((tag: string) => tag === 'direct' ? t('直连') : tag, [t])

  useEffect(() => {
    if (editor || confirm || dirty) return
    setDraft(clonePolicy(state.routing))
    setError('')
  }, [confirm, dirty, editor, policyKey, state.routing])

  useEffect(() => {
    if (!dirty) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  useEffect(() => {
    registerUnsavedGuard(() => {
      if (!dirtyRef.current) return true
      return window.confirm(t('当前分流有未保存的修改，确定离开并放弃这些修改吗？'))
    })
    return () => registerUnsavedGuard(null)
  }, [registerUnsavedGuard, t])

  const presetName = useCallback((id: string) => {
    const preset = presets.find((item) => item.id === id)
    return preset ? (lang === 'en' ? preset.name_en : preset.name) : id
  }, [lang, presets])

  function openEditor(index: number | null) {
    setMessage('')
    setError('')
    setEditor({
      index,
      group: index === null
        ? { name: '', members: ['direct'], matches: [], rule_sets: [] }
        : clonePolicy({ groups: [groups[index]] }).groups![0],
    })
  }

  function requestCloseEditor() {
    if (!editor) return
    const original = editor.index === null
      ? { name: '', members: ['direct'], matches: [], rule_sets: [] }
      : groups[editor.index]
    if (JSON.stringify(editor.group) !== JSON.stringify(original)) {
      setConfirm({
        title: t('放弃未保存的修改？'),
        message: t('关闭后，本次在编辑窗口中的修改将丢失。'),
        action: () => setEditor(null),
      })
    } else setEditor(null)
  }

  function commitEditor(event: FormEvent) {
    event.preventDefault()
    if (!editor) return
    const group = {
      ...editor.group,
      name: editor.group.name.trim(),
      matches: editor.group.matches.map((match) => match.trim()).filter(Boolean),
    }
    if (!group.name || Array.from(group.name).some((char) => char.charCodeAt(0) < 32)) {
      setError(t('请输入有效的策略组名称'))
      return
    }
    if (targets.includes(group.name) || groups.some((item, index) => index !== editor.index && item.name === group.name)) {
      setError(t('策略组名称不能重复，也不能与出站名称相同'))
      return
    }
    if (!group.members.length) {
      setError(t('请至少选择一个出站目标'))
      return
    }
    if (!group.matches.length && !(group.rule_sets ?? []).length) {
      setError(t('请至少选择一个规则集或填写一条自定义规则'))
      return
    }
    const invalid = group.matches.find((match) => matchError(match))
    if (invalid) {
      setError(matchError(invalid) === 'ip' ? t('IP 网段格式无效，请使用 192.0.2.0/24 这样的格式') : t('域名格式无效，请检查：{rule}', { rule: invalid }))
      return
    }
    const nextGroups = [...groups]
    const previousName = editor.index === null ? '' : groups[editor.index].name
    if (editor.index === null) nextGroups.push(group)
    else nextGroups[editor.index] = group
    setDraft({ ...draft, groups: nextGroups, final: draft.final === previousName ? group.name : draft.final })
    setEditor(null)
    setError('')
    setMessage(t('规则已更新，请点击「保存分流草稿」'))
  }

  function updateDraft(next: Routing) {
    setDraft(next)
    setMessage('')
    setError('')
  }

  function move(index: number, delta: number) {
    const next = [...groups]
    const [item] = next.splice(index, 1)
    next.splice(index + delta, 0, item)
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
      message: t('这会清除当前编辑的所有策略组，并将未匹配流量设为直连。点击「保存分流草稿」后才会写入面板。'),
      action: () => updateDraft({ groups: [], final: '' }),
    })
  }

  function discard() {
    setConfirm({
      title: t('撤销本页未保存的修改？'),
      message: t('将恢复为面板最近保存的分流草稿，不会丢弃其他模块的草稿。'),
      action: () => {
        dirtyRef.current = false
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
      setDraft(clonePolicy(result.state.routing))
      setMessage(t('分流草稿已保存，还需点击顶部「应用配置」才会生效'))
    } catch (cause) {
      setError(cause instanceof ApiError
        ? translateCode(lang, cause.code, cause.params)
        : t('网络请求失败，请检查面板连接状态'))
    } finally {
      setBusy(false)
    }
  }

  const ruleSetCount = groups.reduce((total, group) => total + (group.rule_sets?.length ?? 0), 0)
  const customCount = groups.reduce((total, group) => total + group.matches.filter(Boolean).length, 0)
  const finalOptions = Array.from(new Set([
    ...targets,
    ...groups.map((group) => group.name).filter(Boolean),
    ...(draft.final ? [draft.final] : []),
  ]))

  return (
    <div className="space-y-4">
      <section className="sg-card p-5 sm:p-6">
        <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
          <div className="flex items-start gap-3 min-w-0">
            <span className="sg-routing-icon"><Route size={19} /></span>
            <div className="min-w-0">
              <h2 className="text-base font-bold tracking-tight">{t('服务端分流')}</h2>
              <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('决定服务器收到的流量从哪个出口发出。规则从上到下匹配，命中后不再继续。')}
              </p>
            </div>
          </div>
          <SgButton tone="primary" onClick={() => openEditor(null)} disabled={busy || groups.length >= 32} icon={<Plus size={14} />}>
            {t('添加规则')}
          </SgButton>
        </div>
        <div className="sg-routing-stats mt-4">
          <span>{t('规则')} <strong>{groups.length}</strong></span>
          <span>{t('规则集')} <strong>{ruleSetCount}</strong></span>
          <span>{t('自定义规则')} <strong>{customCount}</strong></span>
        </div>
      </section>

      {message && <div role="status" className="sg-routing-notice is-success"><CheckCircle2 size={16} /> <span>{message}</span></div>}
      {error && !editor && <div role="alert" className="sg-routing-notice is-error"><AlertCircle size={16} /> <span>{error}</span></div>}

      <section className="sg-card overflow-hidden">
        <div className="sg-routing-section-header">
          <div>
            <h3>{t('匹配规则')}</h3>
            <p>{t('数字越小，优先级越高')}</p>
          </div>
          {dirty && <span className="sg-pill is-warn">{t('有未保存修改')}</span>}
        </div>
        {groups.length === 0 ? (
          <div className="px-5 py-10 text-center">
            <Route size={24} className="mx-auto mb-3" style={{ color: 'var(--sg-text-muted)' }} />
            <h3 className="text-sm font-bold">{t('还没有分流规则')}</h3>
            <p className="text-xs mt-1.5 mb-4" style={{ color: 'var(--sg-text-muted)' }}>{t('所有流量将使用下方的默认出站')}</p>
            <SgButton onClick={() => openEditor(null)} icon={<Plus size={14} />}>{t('添加第一条规则')}</SgButton>
          </div>
        ) : (
          <div className="sg-routing-list">
            {groups.map((group, index) => (
              <div className="sg-routing-row" key={index}>
                <div className="sg-routing-order" aria-label={t('优先级 {n}', { n: index + 1 })}>{index + 1}</div>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-bold text-sm sg-wrap">{group.name || t('未命名规则')}</span>
                    <span className="sg-routing-destination">
                      <ChevronRight size={12} /> {targetLabel(group.members[0] ?? '')}
                    </span>
                  </div>
                  <div className="sg-routing-summary">
                    {(group.rule_sets ?? []).length > 0 && (
                      <span>{t('规则集：')} {(group.rule_sets ?? []).map(presetName).join('、')}</span>
                    )}
                    {group.matches.filter(Boolean).length > 0 && (
                      <span>{t('自定义：')} {group.matches.filter(Boolean).join('、')}</span>
                    )}
                    <span>{t('可用出站：')} {group.members.map(targetLabel).join('、')}</span>
                  </div>
                </div>
                <div className="sg-routing-actions">
                  <SgButton size="sm" onClick={() => move(index, -1)} disabled={!index || busy} icon={<ArrowUp size={14} />} aria-label={t('上移规则')} title={t('上移规则')} />
                  <SgButton size="sm" onClick={() => move(index, 1)} disabled={index === groups.length - 1 || busy} icon={<ArrowDown size={14} />} aria-label={t('下移规则')} title={t('下移规则')} />
                  <SgButton size="sm" onClick={() => openEditor(index)} disabled={busy} icon={<Pencil size={13} />}>{t('编辑')}</SgButton>
                  <SgButton size="sm" tone="danger" onClick={() => remove(index)} disabled={busy} icon={<Trash2 size={13} />} aria-label={t('删除规则')} title={t('删除规则')} />
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="sg-card p-4 sm:p-5">
        <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
          <SgSelect
            id="routing-final"
            className="w-full lg:max-w-sm"
            label={t('默认出站（未命中任何规则时）')}
            value={draft.final ?? ''}
            onValueChange={(value) => updateDraft({ ...draft, final: value })}
            options={[{ value: '', label: t('直连') }, ...finalOptions.map((tag) => ({ value: tag, label: targetLabel(tag) }))]}
          />
          <div className="flex items-center gap-2 flex-wrap">
            <SgButton onClick={reset} disabled={busy} icon={<RotateCcw size={13} />}>{t('恢复默认分流')}</SgButton>
            {dirty && <SgButton onClick={discard} disabled={busy} icon={<X size={13} />}>{t('撤销修改')}</SgButton>}
            <SgButton tone="primary" onClick={() => void save()} disabled={busy || !dirty} icon={busy ? <Spinner size={13} /> : <Save size={13} />}>
              {busy ? t('保存中…') : t('保存分流草稿')}
            </SgButton>
          </div>
        </div>
        <p className="flex items-start gap-1.5 mt-3 text-[11px] leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
          <Info size={13} className="shrink-0 mt-0.5" />
          {t('这里保存的是草稿。确认无误后，还需点击页面顶部的「应用配置」才会重载服务端。客户端订阅始终使用固定的 ACL4SSR 模板。')}
        </p>
      </section>

      {editor && (
        <RuleEditor
          editor={editor}
          setEditor={setEditor}
          targets={targets}
          presets={presets}
          lang={lang}
          t={t}
          targetLabel={targetLabel}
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
  targets: string[]
  presets: NonNullable<ClientState['rule_set_presets']>
  lang: LangCode
  t: Props['t']
  targetLabel: (tag: string) => string
  presetName: (id: string) => string
  error: string
  setError: (error: string) => void
  onSubmit: (event: FormEvent) => void
  onClose: () => void
}

function RuleEditor({
  editor, setEditor, targets, presets, lang, t, targetLabel, presetName, error, setError, onSubmit, onClose,
}: RuleEditorProps) {
  const [search, setSearch] = useState('')
  const group = editor.group
  const selectedSets = group.rule_sets ?? []
  const query = search.trim().toLocaleLowerCase()
  const visiblePresets = presets.filter((preset) => !query || `${preset.name} ${preset.name_en} ${preset.id}`.toLocaleLowerCase().includes(query))
  const options = Array.from(new Set([...targets, ...group.members]))
  const matches = group.matches.join('\n')
  const invalidMatch = group.matches.map((match) => ({ match, kind: matchError(match) })).find((item) => item.kind)

  function patch(next: Partial<RouteGroup>) {
    setEditor({ ...editor, group: { ...group, ...next } })
    setError('')
  }

  function toggleMember(tag: string) {
    const members = group.members.includes(tag)
      ? group.members.filter((member) => member !== tag)
      : [...group.members, tag]
    patch({ members })
  }

  function makePrimary(tag: string) {
    patch({ members: [tag, ...group.members.filter((member) => member !== tag)] })
  }

  function toggleSet(id: string) {
    patch({ rule_sets: selectedSets.includes(id) ? selectedSets.filter((item) => item !== id) : [...selectedSets, id] })
  }

  return (
    <Modal
      open
      title={editor.index === null ? t('添加分流规则') : t('编辑分流规则')}
      subtitle={t('先设置匹配条件，再选择满足条件时使用的出站。')}
      closeLabel={t('关闭')}
      maxWidth="max-w-2xl"
      onClose={onClose}
    >
      <form onSubmit={onSubmit}>
        <fieldset className="space-y-5 min-w-0">
          <section>
            <h4 className="sg-routing-form-title"><span>1</span>{t('基本信息')}</h4>
            <SgInput
              data-autofocus
              aria-label={t('规则名称')}
              placeholder={t('例如：国内直连、海外服务')}
              value={group.name}
              onChange={(event) => patch({ name: event.target.value })}
              maxLength={128}
            />
          </section>

          <section>
            <div className="flex items-center justify-between gap-3 mb-3">
              <h4 className="sg-routing-form-title"><span>2</span>{t('匹配条件')}</h4>
              <span className="text-[11px]" style={{ color: 'var(--sg-text-muted)' }}>{t('同一规则的多个条件按“或”匹配')}</span>
            </div>
            <div className="sg-routing-form-block">
              <div className="flex items-center justify-between gap-2 mb-2">
                <label className="text-xs font-semibold" htmlFor="routing-set-search">{t('常用 .srs 规则集')}</label>
                <span className="text-[11px]" style={{ color: 'var(--sg-text-muted)' }}>{t('已选 {n} 个', { n: selectedSets.length })}</span>
              </div>
              {selectedSets.length > 0 && (
                <div className="flex flex-wrap gap-1.5 mb-2.5">
                  {selectedSets.map((id) => (
                    <button type="button" key={id} className="sg-routing-selected" onClick={() => toggleSet(id)} title={t('点击移除')}>
                      {presetName(id)} <X size={12} />
                    </button>
                  ))}
                </div>
              )}
              <SgInput
                id="routing-set-search"
                size="sm"
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder={t('搜索规则集名称')}
                start={<Search size={14} />}
                end={search ? <button type="button" onClick={() => setSearch('')} aria-label={t('清除搜索')} className="sg-routing-clear"><X size={14} /></button> : undefined}
              />
              <div className="sg-routing-set-grid mt-2">
                {visiblePresets.map((preset) => (
                  <label key={preset.id} className={`sg-routing-check ${selectedSets.includes(preset.id) ? 'is-selected' : ''}`} title={preset.url}>
                    <input type="checkbox" checked={selectedSets.includes(preset.id)} onChange={() => toggleSet(preset.id)} />
                    <span className="min-w-0 truncate">{lang === 'en' ? preset.name_en : preset.name}</span>
                  </label>
                ))}
                {!visiblePresets.length && <p className="col-span-full py-3 text-center text-xs" style={{ color: 'var(--sg-text-muted)' }}>{t('没有匹配的规则集')}</p>}
              </div>
              <p className="mt-2 text-[11px] leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>{t('服务端规则集由 sing-box 从维护者的 GitHub 下载并缓存；客户端订阅不依赖 GitHub。')}</p>
            </div>

            <div className="mt-4">
              <label className="block text-xs font-semibold mb-1.5" htmlFor="routing-custom-matches">{t('自定义域名 / IP 网段')}</label>
              <textarea
                id="routing-custom-matches"
                className="sg-input w-full font-mono text-xs p-3"
                rows={4}
                spellCheck={false}
                placeholder={'example.org\n=app.example.net\n192.0.2.0/24'}
                value={matches}
                onChange={(event) => patch({ matches: event.target.value.split('\n') })}
                aria-invalid={!!invalidMatch}
                aria-describedby="routing-custom-help"
              />
              <p id="routing-custom-help" className="mt-1.5 text-[11px] leading-relaxed" style={{ color: invalidMatch ? 'var(--sg-danger)' : 'var(--sg-text-muted)' }}>
                {invalidMatch
                  ? invalidMatch.kind === 'ip' ? t('IP 网段格式无效，请使用 192.0.2.0/24 这样的格式') : t('域名格式无效，请检查：{rule}', { rule: invalidMatch.match })
                  : t('每行一条。example.org 匹配域名及其子域名；=example.org 只匹配精确域名；IP 请填写网段。')}
              </p>
            </div>
          </section>

          <section>
            <h4 className="sg-routing-form-title"><span>3</span>{t('出站选择')}</h4>
            <div className="sg-routing-form-block">
              <p className="text-[11px] mb-2" style={{ color: 'var(--sg-text-muted)' }}>{t('勾选一个或多个可用出口，默认出站必须包含在其中。')}</p>
              <div className="sg-routing-target-grid">
                {options.map((tag) => (
                  <label key={tag} className={`sg-routing-check ${group.members.includes(tag) ? 'is-selected' : ''}`}>
                    <input type="checkbox" checked={group.members.includes(tag)} onChange={() => toggleMember(tag)} />
                    <span className="min-w-0 break-all">{targetLabel(tag)}</span>
                  </label>
                ))}
              </div>
            </div>
            <SgSelect
              id="routing-primary"
              className="mt-3"
              label={t('默认出站')}
              value={group.members[0] ?? ''}
              onValueChange={makePrimary}
              options={group.members.length
                ? group.members.map((tag) => ({ value: tag, label: targetLabel(tag) }))
                : [{ value: '', label: t('请先选择出站目标') }]}
            />
          </section>
        </fieldset>
        {error && <div role="alert" className="sg-routing-notice is-error mt-4"><AlertCircle size={16} /><span>{error}</span></div>}
        <div className="sg-routing-modal-footer">
          <span className="sg-routing-modal-hint text-[11px]" style={{ color: 'var(--sg-text-muted)' }}>{t('保存规则后，仍需保存分流草稿')}</span>
          <div className="flex gap-2 shrink-0">
            <SgButton onClick={onClose}>{t('取消')}</SgButton>
            <SgButton type="submit" tone="primary" icon={<Check size={14} />}>{editor.index === null ? t('添加规则') : t('保存规则')}</SgButton>
          </div>
        </div>
      </form>
    </Modal>
  )
}
