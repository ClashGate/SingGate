import { useState } from 'react'
import {
  AlertCircle,
  ChevronDown,
  ChevronUp,
  GripVertical,
  Layers,
  Plus,
  RotateCcw,
  Route,
  Save,
  Trash2,
} from 'lucide-react'
import { postApi } from '../lib/api'
import type { ClientState, RouteGroup } from '../lib/types'
import { Spinner } from '../components/Spinner'

interface Props {
  state: ClientState
  t: (key: string) => string
  ingest: (next: ClientState) => void
}

export function RoutingPage(props: Props) {
  const { t, state } = props
  const [client, setClient] = useState(false)
  return (
    <div className="space-y-4">
      <section className="sg-card p-4 sm:p-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5 min-w-0">
            <span
              className="inline-flex h-8 w-8 items-center justify-center rounded-lg shrink-0"
              style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
            >
              <Route size={16} />
            </span>
            <div className="min-w-0">
              <h2 className="text-base font-bold tracking-tight">
                {client ? t('客户端分流') : t('服务端分流')}
              </h2>
              <p className="text-xs mt-0.5" style={{ color: 'var(--sg-text-muted)' }}>
                {client ? t('仅影响订阅。私有地址始终直连，自定义规则优先于内置区域规则。应用后请更新订阅。') : t('从上到下首次匹配生效。勾选出站，首选项为组默认值。保存草稿后再应用配置。')}
              </p>
            </div>
          </div>
          <div
            className="inline-flex rounded-xl p-1 border shrink-0"
            role="tablist"
            aria-label={t('分流')}
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            {[false, true].map((mode) => {
              const active = client === mode
              return (
                <button
                  key={String(mode)}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  onClick={() => setClient(mode)}
                  className="h-8 px-3 rounded-lg text-xs font-semibold transition-colors"
                  style={
                    active
                      ? { background: 'var(--sg-surface)', color: 'var(--sg-text)', boxShadow: 'var(--sg-shadow-card)' }
                      : { color: 'var(--sg-text-secondary)' }
                  }
                >
                  {mode ? t('客户端分流') : t('服务端分流')}
                </button>
              )
            })}
          </div>
        </div>
      </section>
      <div hidden={client}>
        <Editor key={JSON.stringify(state.routing)} {...props} client={false} />
      </div>
      <div hidden={!client}>
        <Editor key={JSON.stringify(state.client_routing)} {...props} client />
      </div>
    </div>
  )
}

function Editor({ state, t, ingest, client }: Props & { client: boolean }) {
  const targets = client ? ['proxy', 'direct'] : state.route_targets
  const policy = client ? state.client_routing : state.routing
  const [disableRegional, setDisableRegional] = useState(state.client_routing.disable_regional ?? false)
  const [groups, setGroups] = useState(policy.groups ?? [])
  const [fallback, setFallback] = useState(policy.final ?? '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(false)

  function edit(index: number, patch: Partial<RouteGroup>) {
    if (fallback && groups[index].name === fallback && patch.name !== undefined) {
      setFallback(patch.name)
    }
    setGroups(groups.map((group, groupIndex) => (groupIndex === index ? { ...group, ...patch } : group)))
  }

  function move(index: number, delta: number) {
    const next = [...groups]
    const [item] = next.splice(index, 1)
    next.splice(index + delta, 0, item)
    setGroups(next)
  }

  function remove(index: number) {
    const removed = groups[index]
    if (removed.name === fallback) setFallback('')
    setGroups(groups.filter((_, groupIndex) => groupIndex !== index))
  }

  async function save() {
    setBusy(true)
    setError(false)
    try {
      const body = {
        groups: groups.map((group) => ({
          ...group,
          name: group.name.trim(),
          matches: group.matches.map((match) => match.trim()).filter(Boolean),
        })),
        final: fallback.trim(),
        ...(client ? { disable_regional: disableRegional } : {}),
      }
      const result = await postApi(client ? '/api/client-routing' : '/api/routing', body, state.csrf)
      if (!result.ok || !result.state) setError(true)
      else ingest(result.state)
    } catch {
      setError(true)
    } finally {
      setBusy(false)
    }
  }

  const fallbackOptions = [...targets, ...groups.map((group) => group.name).filter(Boolean)]

  return (
    <fieldset disabled={busy} className="space-y-4 min-w-0">
      {client && (
        <section className="sg-card p-4 sm:p-5">
          <label className="flex items-start gap-3 cursor-pointer select-none">
            <input
              type="checkbox"
              className="mt-0.5"
              checked={!disableRegional}
              onChange={(event) => setDisableRegional(!event.target.checked)}
            />
            <span className="min-w-0">
              <span className="block text-sm font-semibold">{t('使用内置中国大陆直连及 DNS 规则')}</span>
              <span className="block mt-0.5 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('仅影响订阅。私有地址始终直连，自定义规则优先于内置区域规则。应用后请更新订阅。')}
              </span>
            </span>
          </label>
        </section>
      )}

      {groups.length === 0 ? (
        <section
          className="rounded-2xl border border-dashed px-5 py-10 text-center space-y-3"
          style={{
            background: 'var(--sg-surface-muted)',
            borderColor: 'var(--sg-border-strong)',
          }}
        >
          <span
            className="mx-auto inline-flex h-10 w-10 items-center justify-center rounded-xl"
            style={{ background: 'var(--sg-surface)', color: 'var(--sg-text-muted)' }}
          >
            <Layers size={18} />
          </span>
          <p className="text-xs max-w-lg mx-auto leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
            {t('从上到下首次匹配生效。勾选出站，首选项为组默认值。保存草稿后再应用配置。')}
          </p>
          <button
            type="button"
            className="sg-btn-primary sg-btn-sm"
            onClick={() => setGroups([{ name: '', members: [], matches: [] }])}
          >
            <Plus size={13} />
            {t('添加策略组')}
          </button>
        </section>
      ) : (
        <div className="space-y-3">
          {groups.map((group, index) => {
            const members = Array.from(new Set([...targets, ...group.members]))
            return (
              <section key={index} className="sg-card p-4 sm:p-5 space-y-4">
                <div className="flex flex-wrap items-center gap-2">
                  <span
                    className="inline-flex items-center gap-1 text-xs tabular-nums"
                    style={{ color: 'var(--sg-text-muted)' }}
                  >
                    <GripVertical size={15} />
                    {index + 1}
                  </span>
                  <input
                    className="sg-input h-9 px-3 text-sm font-semibold flex-[1_1_12rem] min-w-0"
                    aria-label={t('策略组名称')}
                    placeholder={t('策略组名称')}
                    value={group.name}
                    onChange={(event) => edit(index, { name: event.target.value })}
                  />
                  <div className="flex items-center gap-1.5 shrink-0">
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
                      onClick={() => remove(index)}
                    >
                      <Trash2 size={13} />
                      <span className="hidden sm:inline">{t('删除策略组')}</span>
                    </button>
                  </div>
                </div>

                <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
                  <div>
                    <label className="block text-xs font-semibold mb-1.5">{t('匹配规则')}</label>
                    <textarea
                      className="sg-input w-full font-mono text-xs p-3"
                      rows={5}
                      spellCheck={false}
                      aria-label={t('匹配规则')}
                      placeholder={'example.org\n=app.example.net\n192.0.2.0/24'}
                      value={group.matches.join('\n')}
                      onChange={(event) => edit(index, { matches: event.target.value.split('\n') })}
                    />
                    <p className="mt-1.5 text-[11px] leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                      {t('每行一个域名后缀、精确域名或 IP 网段。例如 example.org、=app.example.org、192.0.2.0/24。')}
                    </p>
                  </div>

                  <div className="space-y-3">
                    <div>
                      <span className="block text-xs font-semibold mb-1.5">{t('首选出站')}</span>
                      <div
                        className="rounded-xl border p-2.5 max-h-36 overflow-auto space-y-1.5"
                        style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
                      >
                        {members.map((tag) => (
                          <label key={tag} className="flex items-start gap-2 text-xs break-all cursor-pointer">
                            <input
                              type="checkbox"
                              className="mt-0.5 shrink-0"
                              checked={group.members.includes(tag)}
                              onChange={(event) =>
                                edit(index, {
                                  members: event.target.checked
                                    ? [...group.members, tag]
                                    : group.members.filter((member) => member !== tag),
                                })
                              }
                            />
                            <span>{tag}</span>
                          </label>
                        ))}
                      </div>
                    </div>
                    <label className="block text-xs font-semibold">
                      <span className="block mb-1.5">{t('首选出站')}</span>
                      <select
                        className="sg-input w-full h-9 px-3 text-sm min-w-0"
                        value={group.members[0] ?? ''}
                        disabled={!group.members.length}
                        onChange={(event) =>
                          edit(index, {
                            members: [event.target.value, ...group.members.filter((member) => member !== event.target.value)],
                          })
                        }
                      >
                        {group.members.length === 0 && <option value="">—</option>}
                        {group.members.map((member) => (
                          <option key={member}>{member}</option>
                        ))}
                      </select>
                    </label>
                  </div>
                </div>
              </section>
            )
          })}
        </div>
      )}

      <section className="sg-card p-4 sm:p-5 space-y-3">
        <div className="flex flex-wrap items-end gap-3">
          <button
            type="button"
            className="sg-btn-secondary sg-btn-sm"
            disabled={groups.length >= 32}
            onClick={() => setGroups([...groups, { name: '', members: [], matches: [] }])}
          >
            <Plus size={13} />
            {t('添加策略组')}
          </button>
          <label className="flex flex-wrap gap-2 items-center text-xs font-semibold min-w-0">
            {t('未匹配流量')}
            <select
              className="sg-input h-9 min-w-40 px-3 text-sm font-normal"
              value={fallback}
              onChange={(event) => setFallback(event.target.value)}
            >
              <option value="">{client ? t('默认使用 proxy') : t('默认直连')}</option>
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
                setDisableRegional(false)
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
