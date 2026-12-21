import { useState } from 'react'
import { postApi } from '../lib/api'
import type { ClientState, RouteGroup } from '../lib/types'

interface Props {
  state: ClientState
  t: (key: string) => string
  ingest: (next: ClientState) => void
}

export function RoutingPage({ state, t, ingest }: Props) {
  const targets = state.route_targets
  const policy = state.routing
  const [groups, setGroups] = useState(policy.groups ?? [])
  const [fallback, setFallback] = useState(policy.final ?? '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(false)

  function edit(i: number, patch: Partial<RouteGroup>) {
    if (fallback && groups[i].name === fallback && patch.name !== undefined) setFallback(patch.name)
    setGroups(groups.map((g, j) => i === j ? { ...g, ...patch } : g))
  }

  function move(i: number, delta: number) {
    const next = [...groups]
    const [item] = next.splice(i, 1)
    next.splice(i + delta, 0, item)
    setGroups(next)
  }

  async function save() {
    setBusy(true)
    setError(false)
    try {
      const body = {
        groups: groups.map(g => ({
          ...g, name: g.name.trim(), matches: g.matches.map(m => m.trim()).filter(Boolean),
        })),
        final: fallback.trim(),
      }
      const res = await postApi('/api/routing', body, state.csrf)
      if (!res.ok || !res.state) setError(true)
      else ingest(res.state)
    } catch {
      setError(true)
    } finally {
      setBusy(false)
    }
  }

  return (
    <fieldset disabled={busy} className="space-y-4 min-w-0">
      <section className="sg-card p-5 space-y-2">
        <h2 className="text-lg font-bold">{t('服务端分流')}</h2>
        <p className="text-sm">{t('从上到下首次匹配生效。勾选出站，首选项为组默认值。保存草稿后再应用配置。')}</p>
        <p className="text-sm opacity-80">{t('每行一个域名后缀、精确域名或 IP 网段。例如 example.org、=app.example.org、192.0.2.0/24。')}</p>
      </section>
      {groups.map((g, i) => (
        <section className="sg-card p-5 space-y-3" key={i}>
          <div className="flex flex-wrap gap-2 items-center">
            <strong>{i + 1}</strong>
            <input className="sg-input p-2 flex-1 min-w-32" aria-label={t('策略组名称')} placeholder={t('策略组名称')}
              value={g.name} onChange={e => edit(i, { name: e.target.value })} />
            <button className="sg-btn-secondary" aria-label={t('上移策略组')} disabled={!i} onClick={() => move(i, -1)}>↑</button>
            <button className="sg-btn-secondary" aria-label={t('下移策略组')} disabled={i === groups.length - 1} onClick={() => move(i, 1)}>↓</button>
            <button className="sg-btn-secondary" onClick={() => {
              if (g.name === fallback) setFallback('')
              setGroups(groups.filter((_, j) => i !== j))
            }}>{t('删除策略组')}</button>
          </div>
          <textarea className="sg-input w-full font-mono text-sm p-3" rows={4} spellCheck={false}
            aria-label={t('匹配规则')} placeholder={'example.org\n=app.example.net\n192.0.2.0/24'}
            value={g.matches.join('\n')} onChange={e => edit(i, { matches: e.target.value.split('\n') })} />
          <div className="flex gap-3 flex-wrap max-h-40 overflow-auto">
            {targets.map(tag => (
              <label key={tag} className="inline-flex items-center gap-2 text-sm break-all">
                <input type="checkbox" checked={g.members.includes(tag)}
                  onChange={e => edit(i, { members: e.target.checked ? [...g.members, tag] : g.members.filter(x => x !== tag) })} />
                {tag}
              </label>
            ))}
          </div>
          <label className="text-sm flex items-center gap-2">{t('首选出站')}
            <select className="sg-input p-2 min-w-0" value={g.members[0] ?? ''} disabled={!g.members.length}
              onChange={e => edit(i, { members: [e.target.value, ...g.members.filter(x => x !== e.target.value)] })}>
              {g.members.map(m => <option key={m}>{m}</option>)}
            </select>
          </label>
        </section>
      ))}
      <section className="sg-card p-5 flex flex-wrap items-center gap-3">
        <button className="sg-btn-secondary" disabled={groups.length >= 32}
          onClick={() => setGroups([...groups, { name: '', members: [], matches: [] }])}>{t('添加策略组')}</button>
        <label className="flex gap-2 items-center text-sm min-w-0">{t('未匹配流量')}
          <select className="sg-input p-2 min-w-0" value={fallback} onChange={e => setFallback(e.target.value)}>
            <option value="">{t('默认直连')}</option>
            {[...targets, ...groups.map(g => g.name).filter(Boolean)].map((m, i) => <option key={i}>{m}</option>)}
          </select>
        </label>
        <button className="sg-btn-primary" onClick={save}>{t('保存分流草稿')}</button>
        <button className="sg-btn-secondary" onClick={() => { setGroups([]); setFallback('') }}>{t('恢复默认分流')}</button>
        {error && <p role="alert">{t('保存失败，请检查组名、出站和匹配规则。')}</p>}
      </section>
    </fieldset>
  )
}
