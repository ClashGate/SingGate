import { useState } from 'react'
import {
  AlertCircle,
  Check,
  ChevronDown,
  ChevronUp,
  Layers,
  Plus,
  RotateCcw,
  Route,
  Save,
  Trash2,
} from 'lucide-react'
import { postApi } from '../lib/api'
import type { ClientState, LangCode, RouteGroup } from '../lib/types'
import { Spinner } from '../components/Spinner'

interface Props {
  state: ClientState
  t: (key: string, params?: Record<string, string | number>) => string
  lang: LangCode
  ingest: (next: ClientState) => void
}

function normalizeGroup(group: RouteGroup): RouteGroup {
  return {
    name: group.name,
    members: group.members ?? [],
    matches: group.matches ?? [],
    rule_sets: group.rule_sets ?? [],
  }
}

export function RoutingPage(props: Props) {
  const { t, state } = props
  const policy = state.routing
  const groups = policy.groups ?? []
  const ruleSetCount = groups.reduce((sum, group) => sum + (group.rule_sets?.length ?? 0), 0)
  const matchCount = groups.reduce((sum, group) => sum + group.matches.filter(Boolean).length, 0)

  return (
    <div className="space-y-4">
      <section className="sg-card p-5 sm:p-6">
        <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-4">
          <div className="flex items-start gap-3 min-w-0">
            <span
              className="inline-flex h-10 w-10 items-center justify-center rounded-xl shrink-0 border"
              style={{
                background: 'var(--sg-surface-muted)',
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-accent)',
              }}
            >
              <Route size={18} />
            </span>
            <div className="min-w-0">
              <h2 className="text-base font-bold tracking-tight">{t('服务端分流')}</h2>
              <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('按上方顺序首次匹配生效。每个策略组可同时使用常用 .srs 规则集和自定义域名/IP 规则。')}
              </p>
            </div>
          </div>
          <div className="sg-node-sum shrink-0">
            <span className="sg-node-count is-live">
              <span className="sg-node-dot" />
              {t('策略组')} <bdi dir="ltr">{groups.length}</bdi>
            </span>
            <span className="sg-node-count">
              {t('规则集')} <bdi dir="ltr">{ruleSetCount}</bdi>
            </span>
            <span className="sg-node-count">
              {t('自定义规则')} <bdi dir="ltr">{matchCount}</bdi>
            </span>
          </div>
        </div>
      </section>
      <Editor key={JSON.stringify(state.routing)} {...props} />
    </div>
  )
}

function Editor({ state, t, lang, ingest }: Props) {
  const targets = state.route_targets ?? []
  const presets = state.rule_set_presets ?? []
  const policy = state.routing
  const initialGroups = (policy.groups ?? []).map(normalizeGroup)
  const [groups, setGroups] = useState<RouteGroup[]>(initialGroups)
  const [fallback, setFallback] = useState(policy.final ?? '')
  const [openIndex, setOpenIndex] = useState<number | null>(initialGroups.length ? 0 : null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(false)

  function edit(index: number, patch: Partial<RouteGroup>) {
    const current = groups[index]
    if (fallback && current.name === fallback && patch.name !== undefined) {
      setFallback(patch.name)
    }
    setGroups(groups.map((group, groupIndex) => (groupIndex === index ? { ...group, ...patch } : group)))
  }

  function addGroup() {
    const next = [...groups, { name: '', members: [], matches: [], rule_sets: [] }]
    setGroups(next)
    setOpenIndex(next.length - 1)
  }

  function move(index: number, delta: number) {
    const next = [...groups]
    const [item] = next.splice(index, 1)
    next.splice(index + delta, 0, item)
    setGroups(next)
    if (openIndex === index) setOpenIndex(index + delta)
    else if (openIndex === index + delta) setOpenIndex(index)
  }

  function remove(index: number) {
    const removed = groups[index]
    if (removed.name === fallback) setFallback('')
    setGroups(groups.filter((_, groupIndex) => groupIndex !== index))
    if (openIndex === index) setOpenIndex(null)
    else if (openIndex !== null && openIndex > index) setOpenIndex(openIndex - 1)
  }

  function toggleMember(index: number, tag: string) {
    const group = groups[index]
    const selected = group.members.includes(tag)
    edit(index, {
      members: selected ? group.members.filter((member) => member !== tag) : [...group.members, tag],
    })
  }

  function makePrimary(index: number, tag: string) {
    const group = groups[index]
    edit(index, { members: [tag, ...group.members.filter((member) => member !== tag)] })
  }

  function toggleRuleSet(index: number, id: string) {
    const current = groups[index].rule_sets ?? []
    edit(index, {
      rule_sets: current.includes(id) ? current.filter((value) => value !== id) : [...current, id],
    })
  }

  async function save() {
    setBusy(true)
    setError(false)
    try {
      const result = await postApi(
        '/api/routing',
        {
          groups: groups.map((group) => ({
            name: group.name.trim(),
            members: group.members,
            matches: group.matches.map((match) => match.trim()).filter(Boolean),
            rule_sets: group.rule_sets ?? [],
          })),
          final: fallback.trim(),
        },
        state.csrf
      )
      if (!result.ok || !result.state) setError(true)
      else ingest(result.state)
    } catch {
      setError(true)
    } finally {
      setBusy(false)
    }
  }

  const fallbackOptions = [...targets, ...groups.map((group) => group.name.trim()).filter(Boolean)]
  const presetName = (id: string) => {
    const preset = presets.find((item) => item.id === id)
    if (!preset) return id
    return lang === 'en' ? preset.name_en : preset.name
  }

  return (
    <fieldset disabled={busy} className="space-y-4 min-w-0">
      {groups.length === 0 ? (
        <section
          className="rounded-2xl border border-dashed px-5 py-10 text-center space-y-3"
          style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border-strong)' }}
        >
          <span
            className="mx-auto inline-flex h-11 w-11 items-center justify-center rounded-xl border"
            style={{ background: 'var(--sg-surface)', borderColor: 'var(--sg-border)', color: 'var(--sg-text-muted)' }}
          >
            <Layers size={19} />
          </span>
          <div>
            <h3 className="text-sm font-bold">{t('还没有服务端分流策略组')}</h3>
            <p className="text-xs max-w-lg mx-auto leading-relaxed mt-1" style={{ color: 'var(--sg-text-muted)' }}>
              {t('新建策略组后，可选择国内域名、国内 IP、广告拦截等常用规则集，也可单独填写域名和网段。')}
            </p>
          </div>
          <button type="button" className="sg-btn-primary sg-btn-sm" onClick={addGroup}>
            <Plus size={13} />
            {t('添加策略组')}
          </button>
        </section>
      ) : (
        <div className="space-y-3">
          {groups.map((group, index) => {
            const open = openIndex === index
            const selectedSets = group.rule_sets ?? []
            const optionTags = Array.from(new Set([...targets, ...group.members]))
            const primary = group.members[0] ?? ''
            return (
              <section
                key={index}
                className="sg-card overflow-hidden"
                style={open ? { borderColor: 'var(--sg-accent-border, var(--sg-border-strong))' } : undefined}
              >
                <div className="p-4 sm:p-5 flex flex-wrap items-center gap-2.5">
                  <span
                    className="inline-flex h-7 min-w-7 items-center justify-center rounded-lg px-2 text-[11px] font-bold tabular-nums border shrink-0"
                    style={{
                      background: 'var(--sg-surface-muted)',
                      borderColor: 'var(--sg-border)',
                      color: 'var(--sg-text-secondary)',
                    }}
                  >
                    {index + 1}
                  </span>
                  <input
                    className="sg-input h-9 px-3 text-sm font-semibold flex-[1_1_12rem] max-w-sm min-w-0"
                    aria-label={t('策略组名称')}
                    placeholder={t('策略组名称')}
                    value={group.name}
                    onChange={(event) => edit(index, { name: event.target.value })}
                  />
                  <div className="flex items-center gap-1.5 flex-wrap min-w-0">
                    <span className="sg-pill">{t('{n} 个出站', { n: group.members.length })}</span>
                    {selectedSets.length > 0 && (
                      <span className="sg-pill is-live">{t('{n} 个规则集', { n: selectedSets.length })}</span>
                    )}
                    <span className="sg-pill">{t('{n} 条自定义规则', { n: group.matches.filter(Boolean).length })}</span>
                  </div>
                  <div className="ms-auto flex items-center gap-1.5 shrink-0">
                    <button
                      type="button"
                      className="sg-btn-secondary sg-btn-sm !px-2.5"
                      aria-label={t('展开配置')}
                      title={open ? t('收起配置') : t('展开配置')}
                      aria-expanded={open}
                      onClick={() => setOpenIndex(open ? null : index)}
                    >
                      {open ? <ChevronUp size={14} /> : <ChevronDown size={14} />}
                    </button>
                    <button
                      type="button"
                      className="sg-btn-secondary sg-btn-sm !px-2.5"
                      aria-label={t('上移策略组')}
                      title={t('上移策略组')}
                      disabled={!index}
                      onClick={() => move(index, -1)}
                    >
                      <ChevronUp size={14} />
                    </button>
                    <button
                      type="button"
                      className="sg-btn-secondary sg-btn-sm !px-2.5"
                      aria-label={t('下移策略组')}
                      title={t('下移策略组')}
                      disabled={index === groups.length - 1}
                      onClick={() => move(index, 1)}
                    >
                      <ChevronDown size={14} />
                    </button>
                    <button
                      type="button"
                      className="sg-btn-danger sg-btn-sm"
                      aria-label={t('删除策略组')}
                      onClick={() => remove(index)}
                    >
                      <Trash2 size={13} />
                    </button>
                  </div>
                </div>

                {open && (
                  <div className="px-4 pb-4 sm:px-5 sm:pb-5 pt-4 border-t space-y-4" style={{ borderColor: 'var(--sg-border)' }}>
                    <div className="grid grid-cols-1 xl:grid-cols-12 gap-4">
                      <div className="xl:col-span-5 space-y-3 min-w-0">
                        <div>
                          <div className="flex items-center justify-between gap-2 mb-2">
                            <span className="text-xs font-semibold">{t('出站目标')}</span>
                            <span className="text-[11px]" style={{ color: 'var(--sg-text-muted)' }}>
                              {t('首个勾选为默认出站')}
                            </span>
                          </div>
                          <div
                            className="rounded-xl border p-2.5 max-h-56 overflow-auto space-y-1.5"
                            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
                          >
                            {optionTags.map((tag) => {
                              const order = group.members.indexOf(tag)
                              const selected = order >= 0
                              return (
                                <button
                                  key={tag}
                                  type="button"
                                  onClick={() => toggleMember(index, tag)}
                                  className="w-full flex items-center gap-2.5 rounded-lg border px-2.5 py-2 text-left text-xs transition-colors"
                                  style={
                                    selected
                                      ? {
                                          background: 'var(--sg-surface)',
                                          borderColor: 'var(--sg-accent)',
                                          color: 'var(--sg-text)',
                                        }
                                      : {
                                          background: 'transparent',
                                          borderColor: 'var(--sg-border)',
                                          color: 'var(--sg-text-secondary)',
                                        }
                                  }
                                >
                                  <span
                                    className="inline-flex h-4 w-4 items-center justify-center rounded border shrink-0"
                                    style={{
                                      background: selected ? 'var(--sg-accent)' : 'var(--sg-surface)',
                                      borderColor: selected ? 'var(--sg-accent)' : 'var(--sg-border-strong)',
                                      color: '#fff',
                                    }}
                                  >
                                    {selected && <Check size={11} />}
                                  </span>
                                  <span className="flex-1 min-w-0 break-all font-mono">{tag}</span>
                                  {selected && (
                                    <span
                                      className="text-[10px] font-bold tabular-nums px-1.5 py-0.5 rounded"
                                      style={{ background: 'var(--sg-accent-soft, var(--sg-surface-muted))' }}
                                    >
                                      #{order + 1}
                                    </span>
                                  )}
                                </button>
                              )
                            })}
                          </div>
                        </div>
                        {group.members.length > 0 && (
                          <label className="block text-xs font-semibold">
                            <span className="block mb-1.5">{t('默认出站')}</span>
                            <select
                              className="sg-input w-full h-9 px-3 text-sm min-w-0"
                              value={primary}
                              onChange={(event) => makePrimary(index, event.target.value)}
                            >
                              {group.members.map((member) => (
                                <option key={member}>{member}</option>
                              ))}
                            </select>
                          </label>
                        )}
                      </div>

                      <div className="xl:col-span-7 space-y-4 min-w-0">
                        <div>
                          <div className="flex items-center justify-between gap-2 mb-2">
                            <span className="text-xs font-semibold">{t('常用 .srs 规则集')}</span>
                            <span className="text-[11px]" style={{ color: 'var(--sg-text-muted)' }}>
                              {t('已选 {n} 个', { n: selectedSets.length })}
                            </span>
                          </div>
                          <div className="grid grid-cols-2 sm:grid-cols-3 gap-1.5">
                            {presets.map((preset) => {
                              const selected = selectedSets.includes(preset.id)
                              return (
                                <button
                                  key={preset.id}
                                  type="button"
                                  title={preset.url}
                                  aria-pressed={selected}
                                  onClick={() => toggleRuleSet(index, preset.id)}
                                  className="flex items-center gap-2 min-w-0 rounded-lg border px-2.5 py-2 text-left text-xs font-medium transition-colors"
                                  style={
                                    selected
                                      ? {
                                          background: 'var(--sg-accent-soft, var(--sg-live-bg))',
                                          borderColor: 'var(--sg-accent)',
                                          color: 'var(--sg-text)',
                                        }
                                      : {
                                          background: 'var(--sg-surface)',
                                          borderColor: 'var(--sg-border)',
                                          color: 'var(--sg-text-secondary)',
                                        }
                                  }
                                >
                                  <span
                                    className="inline-flex h-4 w-4 items-center justify-center rounded border shrink-0"
                                    style={{
                                      background: selected ? 'var(--sg-accent)' : 'var(--sg-surface)',
                                      borderColor: selected ? 'var(--sg-accent)' : 'var(--sg-border-strong)',
                                      color: '#fff',
                                    }}
                                  >
                                    {selected && <Check size={11} />}
                                  </span>
                                  <span className="truncate">{lang === 'en' ? preset.name_en : preset.name}</span>
                                </button>
                              )
                            })}
                          </div>
                          <p className="mt-2 text-[11px] leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                            {t('服务端规则集指向其维护的 GitHub 上游，由 sing-box 自动缓存并按天刷新；客户端订阅仍使用 SingGate 本地模板，不依赖 GitHub。')}
                          </p>
                          {selectedSets.length > 0 && (
                            <div
                              className="mt-2 rounded-xl border px-3 py-2 space-y-1.5 max-h-28 overflow-auto"
                              style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
                            >
                              {selectedSets.map((id) => {
                                const preset = presets.find((item) => item.id === id)
                                return (
                                  <div key={id} className="text-[11px] leading-relaxed">
                                    <div className="font-semibold">{presetName(id)}</div>
                                    <div dir="ltr" className="font-mono break-all" style={{ color: 'var(--sg-text-muted)' }}>
                                      {preset?.url || id}
                                    </div>
                                  </div>
                                )
                              })}
                            </div>
                          )}
                        </div>

                        <div>
                          <label className="block text-xs font-semibold mb-1.5" htmlFor={`routing-matches-${index}`}>
                            {t('自定义匹配规则')}
                          </label>
                          <textarea
                            id={`routing-matches-${index}`}
                            className="sg-input w-full font-mono text-xs p-3"
                            rows={4}
                            spellCheck={false}
                            aria-label={t('自定义匹配规则')}
                            placeholder={'example.org\n=app.example.net\n192.0.2.0/24'}
                            value={group.matches.join('\n')}
                            onChange={(event) => edit(index, { matches: event.target.value.split('\n') })}
                          />
                          <p className="mt-1.5 text-[11px] leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                            {t('每行一个域名后缀、精确域名或 IP 网段。例如 example.org、=app.example.org、192.0.2.0/24。')}
                          </p>
                        </div>
                      </div>
                    </div>
                  </div>
                )}
              </section>
            )
          })}
          <div>
            <button type="button" className="sg-btn-secondary sg-btn-sm" disabled={groups.length >= 32} onClick={addGroup}>
              <Plus size={13} />
              {t('添加策略组')}
            </button>
          </div>
        </div>
      )}

      <section className="sg-card p-4 sm:p-5 space-y-3">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <label className="block text-xs font-semibold min-w-0">
            <span className="block mb-1.5">{t('未匹配流量的默认去向')}</span>
            <select
              className="sg-input h-9 min-w-44 px-3 text-sm font-normal"
              value={fallback}
              onChange={(event) => setFallback(event.target.value)}
            >
              <option value="">{t('默认直连')}</option>
              {fallbackOptions.map((member, index) => (
                <option key={`${member}-${index}`}>{member}</option>
              ))}
            </select>
          </label>
          <div className="ms-auto flex items-center gap-2 flex-wrap">
            <button
              type="button"
              className="sg-btn-secondary sg-btn-sm"
              onClick={() => {
                setGroups([])
                setFallback('')
                setOpenIndex(null)
              }}
            >
              <RotateCcw size={13} />
              {t('恢复默认分流')}
            </button>
            <button type="button" className="sg-btn-primary sg-btn-sm" onClick={() => void save()}>
              {busy ? <Spinner size={13} /> : <Save size={13} />}
              {busy ? t('保存中…') : t('保存分流草稿')}
            </button>
          </div>
        </div>
        {error && (
          <p
            role="alert"
            className="flex items-center gap-2 text-xs rounded-xl border px-3 py-2"
            style={{
              background: 'var(--sg-danger-bg)',
              borderColor: 'var(--sg-danger-border)',
              color: 'var(--sg-danger)',
            }}
          >
            <AlertCircle size={14} />
            {t('保存失败，请检查组名、出站和匹配规则。')}
          </p>
        )}
      </section>
    </fieldset>
  )
}
