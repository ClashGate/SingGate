import { useEffect, useState } from 'react'
import { postApi } from '../lib/api'
import type { ClusterMemberView, ClusterNodeSummary, ClusterView } from '../lib/types'

type Action =
  | 'grant-inventory'
  | 'revoke-inventory'
  | 'inventory'
  | 'import-node'
  | 'unimport-node'
  | 'open'
  | 'upgrade'
  | 'invite'
  | 'join'
  | 'cancel'
  | 'check'
  | 'remove'
  | 'leave'
  | 'status'

interface MemberSnapshot {
  status?: ClusterMemberView['status']
  inventory?: ClusterMemberView['inventory']
  nodes?: ClusterMemberView['nodes']
}

export function ClusterPage({ csrf, t }: { csrf: string; t: (key: string) => string }) {
  const [view, setView] = useState<ClusterView>()
  const [snapshots, setSnapshots] = useState<Record<string, MemberSnapshot>>({})
  const [origin, setOrigin] = useState('')
  const [code, setCode] = useState('')
  const [issued, setIssued] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const [confirm, setConfirm] = useState<{ action: Action; target: string }>()

  useEffect(() => {
    let current = true
    postApi('/api/cluster', { action: 'status' }, csrf).then(result => {
      if (current) {
        setView(result.cluster)
        setFailed(!result.ok)
      }
    }).catch(() => { if (current) setFailed(true) })
    return () => { current = false }
  }, [csrf])

  useEffect(() => {
    const expires = view?.pending?.expires
    if (!expires) return
    const timer = window.setTimeout(() => setIssued(''), Math.max(0, expires * 1000 - Date.now()))
    return () => window.clearTimeout(timer)
  }, [view?.pending?.expires])

  async function run(action: Action, targetOrigin = '', extra?: { node?: ClusterNodeSummary; node_name?: string }) {
    const target = targetOrigin || origin.trim()
    setBusy(true)
    setNotice('')
    if (target && (action === 'inventory' || action === 'remove' || action === 'leave')) {
      setSnapshots(prev => {
        const next = { ...prev }
        if (action === 'remove' || action === 'leave') {
          delete next[target]
        } else {
          next[target] = { ...next[target], inventory: undefined, nodes: undefined }
        }
        return next
      })
    }
    setConfirm(undefined)
    setFailed(false)
    try {
      const response = await postApi('/api/cluster', {
        action,
        origin: target,
        invitation: action === 'join' ? code.trim() : undefined,
        node: extra?.node,
        node_name: extra?.node_name,
      }, csrf, 15000)
      if (!response.ok || !response.cluster) {
        setFailed(true)
        return
      }
      const cluster = response.cluster
      setView(cluster)
      setSnapshots(prev => {
        const next: Record<string, MemberSnapshot> = {}
        for (const m of cluster.members) {
          const old = prev[m.origin] ?? {}
          if (target && m.origin === target && (action === 'check' || action === 'inventory')) {
            next[m.origin] = {
              status: m.status,
              inventory: action === 'inventory' ? m.inventory : old.inventory,
              nodes: action === 'inventory' ? m.nodes : old.nodes,
            }
          } else {
            next[m.origin] = old
          }
        }
        return next
      })
      if (action === 'invite') setIssued(response.invitation ?? '')
      else if (cluster.pending?.status !== 'redeem') setIssued('')
      if (action === 'invite' || action === 'join') setOrigin('')
      if (action === 'open' && response.url) {
        window.open(response.url, '_blank', 'noopener,noreferrer')
      }
      if (action === 'upgrade') {
        setNotice(t('已向成员发送升级指令，稍后可刷新健康状态确认新版本。'))
      }
    } catch {
      setFailed(true)
    } finally {
      setCode('')
      setBusy(false)
    }
  }

  function copyLink(uri: string) {
    navigator.clipboard?.writeText(uri).then(() => setNotice(t('已复制分享链接'))).catch(() => {})
  }

  const members = view?.members ?? []
  const imported = view?.imported ?? []
  const importedSet = new Set(imported.map(i => `${i.origin}\n${i.node_name}`))
  const pending = view?.pending
  const time = (seconds?: number) => seconds ? new Date(seconds * 1000).toLocaleString() : '—'

  return (
    <fieldset disabled={busy} className="space-y-4 min-w-0">
      <section className="sg-card p-5 space-y-4 min-w-0">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-bold text-lg">{t('集群管理')}</h2>
          <span className="text-xs font-mono" style={{ color: 'var(--sg-text-secondary)' }}>
            {t('已配对成员')} {members.length}
          </span>
        </div>
        <p className="text-sm" style={{ color: 'var(--sg-text-secondary)' }}>
          {t('手动配对多个已有的公网 HTTPS 面板。请核对地址。新配对默认共享本机节点名称、协议和监听状态，可随时按成员单独撤销。')}
        </p>

        {pending ? (
          <div className="space-y-3 pt-1">
            <strong className="block break-all">{pending.origin}</strong>
            <p className="text-sm">{t('邀请五分钟内有效，仅私下告知对方管理员。到期时间')} {time(pending.expires)}</p>
            {issued && (
              <input
                className="sg-input p-3 w-full font-mono"
                aria-label={t('一次性邀请码')}
                readOnly
                value={issued}
                onFocus={e => e.target.select()}
              />
            )}
            <div className="flex gap-2 flex-wrap">
              <button type="button" className="sg-btn-secondary" onClick={() => run('status')}>{t('刷新配对状态')}</button>
              <button type="button" className="sg-btn-secondary" onClick={() => run('cancel')}>{t('取消邀请')}</button>
            </div>
          </div>
        ) : (
          <div className="space-y-3 pt-1">
            <label className="block space-y-2 text-sm">
              <span>{t('对方面板地址')}</span>
              <input
                className="sg-input p-3 w-full"
                type="url"
                autoComplete="off"
                placeholder="https://panel.example.org:8443"
                value={origin}
                onChange={e => { setOrigin(e.target.value); setConfirm(undefined) }}
              />
            </label>
            <button
              type="button"
              className="sg-btn-secondary"
              disabled={!origin.trim()}
              onClick={() => setConfirm({ action: 'invite', target: origin.trim() })}
            >
              {t('创建一次性邀请')}
            </button>
            <label className="block space-y-2 text-sm">
              <span>{t('已有邀请？输入对方提供的邀请码')}</span>
              <input
                className="sg-input p-3 w-full"
                type="password"
                autoComplete="off"
                value={code}
                onChange={e => { setCode(e.target.value); setConfirm(undefined) }}
              />
            </label>
            <button
              type="button"
              className="sg-btn-primary"
              disabled={!origin.trim() || !code.trim()}
              onClick={() => setConfirm({ action: 'join', target: origin.trim() })}
            >
              {t('使用邀请配对')}
            </button>
          </div>
        )}

        {confirm && (confirm.action === 'invite' || confirm.action === 'join') && (
          <div className="space-y-2 pt-2">
            <p className="break-all text-sm">{t('确认信任此面板？')} {confirm.target}</p>
            <div className="flex gap-2 flex-wrap">
              <button type="button" className="sg-btn-primary" onClick={() => run(confirm.action, confirm.target)}>{t('确认操作')}</button>
              <button type="button" className="sg-btn-secondary" onClick={() => setConfirm(undefined)}>{t('取消')}</button>
            </div>
          </div>
        )}

        {notice && <p role="status" className="text-sm">{notice}</p>}

        {failed && (
          <p role="alert" className="text-sm flex flex-wrap items-center gap-2">
            <span>{t('操作失败，请检查 HTTPS 地址、邀请和配对状态。')}</span>
            <button type="button" className="sg-btn-secondary" onClick={() => run('status')}>{t('刷新配对状态')}</button>
          </p>
        )}
      </section>

      {imported.length > 0 && (
        <section className="sg-card p-5 space-y-3 min-w-0">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="font-semibold text-sm">{t('已导入订阅的成员节点')}</h3>
            <span className="text-xs font-mono" style={{ color: 'var(--sg-text-secondary)' }}>{imported.length}</span>
          </div>
          <div className="space-y-2">
            {imported.map(item => (
              <div key={`${item.origin}:${item.node_name}`} className="flex flex-wrap items-center justify-between gap-2 text-sm">
                <div className="flex flex-wrap items-center gap-2 min-w-0">
                  <strong className="break-all">{item.tag}</strong>
                  <span className="font-mono text-xs">{item.protocol}</span>
                  <span className="text-xs break-all" style={{ color: 'var(--sg-text-secondary)' }}>{item.origin}</span>
                </div>
                <div className="flex gap-2">
                  {item.share_uri && (
                    <button type="button" className="sg-btn-secondary sg-btn-sm" onClick={() => copyLink(item.share_uri!)}>
                      {t('复制链接')}
                    </button>
                  )}
                  <button
                    type="button"
                    className="sg-btn-secondary sg-btn-sm"
                    onClick={() => run('unimport-node', item.origin, { node_name: item.node_name })}
                  >
                    {t('移出订阅')}
                  </button>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {members.length === 0 && view && (
        <section className="sg-card p-5 text-sm" style={{ color: 'var(--sg-text-secondary)' }}>
          {t('尚未配对任何成员面板。')}
        </section>
      )}

      {members.map(member => {
        const snap = snapshots[member.origin]
        const status = snap?.status ?? member.status
        const inventory = snap?.inventory ?? member.inventory
        const nodes = snap?.nodes ?? member.nodes
        const memberConfirm = confirm && confirm.target === member.origin ? confirm : undefined
        return (
          <section key={member.origin} className="sg-card p-5 space-y-4 min-w-0">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div className="space-y-1 min-w-0">
                <strong className="block break-all text-base">{member.origin}</strong>
                <p className="text-sm">
                  {status === 'online' ? t('面板可达') : status === 'unreachable' ? t('面板不可达') : t('已配对，尚未检查')}
                </p>
                <p className="text-xs" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('对方版本')} {member.version ?? '—'} · {t('最近成功联系')} {time(member.last)}
                </p>
              </div>
              <div className="flex flex-wrap gap-2">
                <button type="button" className="sg-btn-primary" onClick={() => run('open', member.origin)}>
                  {t('免密打开面板')}
                </button>
                <a
                  className="sg-btn-secondary"
                  href={member.origin + '/login'}
                  target="_blank"
                  rel="noopener noreferrer"
                  referrerPolicy="no-referrer"
                >
                  {t('打开对方登录页')}
                </a>
              </div>
            </div>

            <div className="space-y-3 pt-1">
              <h3 className="font-semibold text-sm">{t('成员节点清单')}</h3>
              <p className="text-xs" style={{ color: 'var(--sg-text-secondary)' }}>
                {t('每次手动刷新获取成员已应用节点快照，可复制链接或导入本机订阅。')}
              </p>
              <div className="flex flex-wrap gap-2">
                <button type="button" className="sg-btn-primary" onClick={() => run('inventory', member.origin)}>
                  {t('刷新对方节点')}
                </button>
                {member.sharing ? (
                  <button type="button" className="sg-btn-secondary" onClick={() => run('revoke-inventory', member.origin)}>
                    {t('撤销清单授权')}
                  </button>
                ) : (
                  <button
                    type="button"
                    className="sg-btn-secondary"
                    onClick={() => setConfirm({ action: 'grant-inventory', target: member.origin })}
                  >
                    {t('共享本机节点清单')}
                  </button>
                )}
              </div>
              <p className="text-xs" style={{ color: 'var(--sg-text-secondary)' }}>
                {member.sharing ? t('对方可以读取本机节点清单。') : t('本机节点清单未共享。')}
              </p>
              <div role="status" className="text-sm">
                {inventory === 'denied' && t('对方未授权读取节点清单')}
                {inventory === 'unreachable' && t('无法连接对方面板')}
                {inventory === 'incompatible' && t('对方版本过旧或清单不兼容')}
                {inventory === 'ok' && !nodes?.length && t('对方暂无已应用节点')}
              </div>
              {nodes && nodes.length > 0 && (
                <div className="space-y-2">
                  {nodes.map(node => {
                    const isImported = importedSet.has(`${member.origin}\n${node.name}`)
                    return (
                      <div key={node.name} className="flex flex-wrap items-center justify-between gap-2 text-sm">
                        <div className="flex flex-wrap items-center gap-3 min-w-0">
                          <strong className="break-all">{node.name}</strong>
                          <span className="font-mono text-xs">{node.protocol}</span>
                          <span className="text-xs" style={{ color: 'var(--sg-text-secondary)' }}>
                            {node.status === 'listening' ? t('正在监听') : node.status === 'not-listening' ? t('未在监听') : t('监听状态未知')}
                          </span>
                        </div>
                        <div className="flex flex-wrap gap-2">
                          {node.share_uri && (
                            <button type="button" className="sg-btn-secondary sg-btn-sm" onClick={() => copyLink(node.share_uri!)}>
                              {t('复制链接')}
                            </button>
                          )}
                          {node.outbounds && node.outbounds.length > 0 && (
                            isImported ? (
                              <button
                                type="button"
                                className="sg-btn-secondary sg-btn-sm"
                                onClick={() => run('unimport-node', member.origin, { node_name: node.name })}
                              >
                                {t('移出订阅')}
                              </button>
                            ) : (
                              <button
                                type="button"
                                className="sg-btn-primary sg-btn-sm"
                                onClick={() => run('import-node', member.origin, { node })}
                              >
                                {t('加入订阅')}
                              </button>
                            )
                          )}
                        </div>
                      </div>
                    )
                  })}
                </div>
              )}
            </div>

            <div className="space-y-2 pt-1">
              <p className="text-xs" style={{ color: 'var(--sg-text-secondary)' }}>
                {t('移除仅撤销本机授权。退出会同时尝试通知对方。若对方离线，请在对方恢复后手动移除。')}
              </p>
              <div className="flex flex-wrap gap-2">
                <button type="button" className="sg-btn-primary" onClick={() => run('check', member.origin)}>
                  {t('检查成员健康状态')}
                </button>
                <button
                  type="button"
                  className="sg-btn-secondary"
                  onClick={() => setConfirm({ action: 'upgrade', target: member.origin })}
                >
                  {t('远程升级')}
                </button>
                <button
                  type="button"
                  className="sg-btn-secondary"
                  onClick={() => setConfirm({ action: 'remove', target: member.origin })}
                >
                  {t('本机移除')}
                </button>
                <button
                  type="button"
                  className="sg-btn-secondary"
                  onClick={() => setConfirm({ action: 'leave', target: member.origin })}
                >
                  {t('退出配对')}
                </button>
              </div>
            </div>

            {memberConfirm && (
              <div className="space-y-2 pt-1">
                <p className="break-all text-sm">
                  {memberConfirm.action === 'grant-inventory'
                    ? t('允许此面板读取本机节点名称、协议和监听状态？')
                    : memberConfirm.action === 'upgrade'
                      ? t('确认远程升级此成员的面板与内核？')
                      : t('确认立即撤销授权？')}{' '}
                  {memberConfirm.target}
                </p>
                <div className="flex gap-2 flex-wrap">
                  <button
                    type="button"
                    className="sg-btn-primary"
                    onClick={() => run(memberConfirm.action, memberConfirm.target)}
                  >
                    {t('确认操作')}
                  </button>
                  <button type="button" className="sg-btn-secondary" onClick={() => setConfirm(undefined)}>
                    {t('取消')}
                  </button>
                </div>
              </div>
            )}
          </section>
        )
      })}
    </fieldset>
  )
}
