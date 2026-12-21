import { useEffect, useState } from 'react'
import { fetchState, postApi } from '../lib/api'
import type { ClusterMemberView, ClientState, ClusterView } from '../lib/types'
import { Spinner } from '../components/Spinner'

type Action =
  | 'grant-inventory'
  | 'revoke-inventory'
  | 'inventory'
  | 'import-node'
  | 'unimport-node'
  | 'open'
  | 'upgrade'
  | 'sync-relay'
  | 'sync-config'
  | 'add'
  | 'mesh-sync'
  | 'check'
  | 'remove'
  | 'leave-all'
  | 'leave'
  | 'status'

interface MemberSnapshot {
  status?: ClusterMemberView['status']
  inventory?: ClusterMemberView['inventory']
  nodes?: ClusterMemberView['nodes']
}

const LOCAL_NODE_NAME_MAX = 15
const LOCAL_NODE_NAME_BAD = /[\x00-\x1f\x7f-\x9f\u200b-\u200f\u2028-\u202e\u2060-\u2064\u2066-\u2069\ufeff]/
const LOCAL_NODE_NAME_RESERVED = ['DIRECT', 'REJECT', 'REJECT-DROP', 'PASS', 'COMPATIBLE', 'GLOBAL']

export function ClusterPage({
  state,
  csrf,
  t,
  tCode,
  ingest,
}: {
  state: ClientState
  csrf: string
  ingest: (next: ClientState) => void
  t: (key: string, params?: Record<string, string | number>) => string
  tCode: (code: string, params?: Record<string, string | number>) => string
}) {
  const [view, setView] = useState<ClusterView>()
  const [snapshots, setSnapshots] = useState<Record<string, MemberSnapshot>>({})
  const [origin, setOrigin] = useState('')
  const [code, setCode] = useState('')
  const [syncPassword, setSyncPassword] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const [confirm, setConfirm] = useState<{ action: Action; target: string }>()
  const [addMode, setAddMode] = useState<'deploy' | 'existing'>('deploy')
  const [openDetails, setOpenDetails] = useState<Record<string, boolean>>({})
  const savedNodeName = state.settings.node_name || ''
  const [nodeNameInput, setNodeNameInput] = useState(savedNodeName)
  const [nameBusy, setNameBusy] = useState(false)

  useEffect(() => {
    setNodeNameInput(savedNodeName)
  }, [savedNodeName])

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

  async function run(action: Action, targetOrigin = '', extra?: { node_name?: string }) {
    const target = action === 'add' ? origin.trim() : targetOrigin
    const loginWindow = action === 'open' ? window.open('', '_blank') : null
    if (loginWindow) loginWindow.opener = null
    let opening = false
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
    setSyncPassword('')
    setFailed(false)
    setError('')
    try {
      const response = await postApi('/api/cluster', {
        action,
        origin: target,
        password: action === 'add' ? code : action === 'sync-config' ? syncPassword : undefined,
        node_name: extra?.node_name,
      }, csrf, action === 'add' || action === 'mesh-sync' ? 125000 : 65000)
      if (!response.ok || !response.cluster) {
        if (response.code === 'invalid_credentials') setError(t('对方面板密码错误'))
        if (response.code === 'mesh_already') setError(t('该面板已加入集群。'))
        if (response.code === 'mesh_version') setError(t('请将对方升级到 SingGate 0.21 或 ClashGate test 1.68 及以上。'))
        setFailed(true)
        return
      }
      const cluster = response.cluster
      setView(cluster)
      if (['add', 'remove', 'leave', 'leave-all', 'mesh-sync', 'sync-relay'].includes(action)) {
        void fetchState().then(ingest).catch(() => {})
      }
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
      if (action === 'add') {
        setOrigin('')
        setNotice(t('已建立双向互联并加入服务端出站。'))
      }
      if (action === 'mesh-sync') setNotice(t('已检查集群成员。'))
      if (cluster.pending_mesh) setNotice(action === 'remove' || action === 'leave-all'
        ? t('本机已断开。部分成员未收到通知，恢复在线后请检查集群。')
        : t('部分成员未能自动互联，恢复在线后可点成员的「检查」重试。'))
      if (action === 'open' && response.url) {
        opening = true
        if (loginWindow && !loginWindow.closed) loginWindow.location.replace(response.url)
        else window.open(response.url, '_blank', 'noopener,noreferrer')
      }
      if (action === 'upgrade') {
        setNotice(t('已向成员发送升级指令，稍后可刷新健康状态确认新版本。'))
      }
      if (action === 'sync-relay') {
        setNotice(t('已同步成员互联出站，可在服务端分流中选择使用。'))
      }
      if (action === 'sync-config') {
        setNotice([t('配置已同步到成员并生效。'), ...(response.port_changes?.length ? [t('已自动调整冲突端口'), ...response.port_changes] : [])].join(' · '))
      }
    } catch {
      setFailed(true)
    } finally {
      if (loginWindow && !opening && !loginWindow.closed) loginWindow.close()
      if (action === 'add') setCode('')
      setBusy(false)
    }
  }

  function copyLink(uri: string) {
    navigator.clipboard?.writeText(uri).then(() => setNotice(t('已复制分享链接'))).catch(() => {})
  }

  const nodeNameTrimmed = nodeNameInput.trim()
  const nodeNameError =
    nodeNameTrimmed === ''
      ? t('本机名称不能为空')
      : Array.from(nodeNameTrimmed).length > LOCAL_NODE_NAME_MAX
        ? t('本机名称最多 {n} 个字符', { n: LOCAL_NODE_NAME_MAX })
        : LOCAL_NODE_NAME_BAD.test(nodeNameTrimmed)
          ? t('本机名称不能包含换行、控制字符或不可见字符')
          : LOCAL_NODE_NAME_RESERVED.includes(nodeNameTrimmed.toUpperCase())
            ? t('「{name}」是内核保留名称，请换一个', { name: nodeNameTrimmed })
            : ''
  const nodeNameUnchanged = !!state.settings.node_name_set && nodeNameTrimmed === savedNodeName

  async function saveNodeName() {
    if (nameBusy || nodeNameError || nodeNameUnchanged) return
    setNameBusy(true)
    setNotice('')
    setFailed(false)
    setError('')
    try {
      const result = await postApi('/api/settings', { node_name: nodeNameTrimmed }, csrf)
      if (!result.ok) {
        setFailed(true)
        setError(tCode(result.code, result.params))
        return
      }
      await fetchState().then(ingest)
      setNotice(t('本机名称已保存为「{name}」，其他成员检查后会同步显示。', { name: nodeNameTrimmed }))
    } catch {
      setFailed(true)
      setError(t('本机名称保存失败'))
    } finally {
      setNameBusy(false)
    }
  }

  const [sshHost, setSshHost] = useState('')
  const [sshPort, setSshPort] = useState('22')
  const [sshUser, setSshUser] = useState('root')
  const [sshAuth, setSshAuth] = useState<'password' | 'key'>('password')
  const [sshPass, setSshPass] = useState('')
  const [sshKey, setSshKey] = useState('')
  const [sshCertMode, setSshCertMode] = useState<'ip' | 'port' | 'dns'>('ip')
  const [sshDomain, setSshDomain] = useState('')
  const [sshCFToken, setSshCFToken] = useState('')
  const [deployStatus, setDeployStatus] = useState<{ running?: boolean; done?: boolean; ok?: boolean; log?: string; error?: string }>()

  async function startSSHDeploy() {
    setBusy(true)
    setFailed(false)
    try {
      const res = await postApi('/api/cluster/deploy', {
        host: sshHost.trim(),
        port: Number(sshPort) || 22,
        user: sshUser.trim() || 'root',
        auth_mode: sshAuth,
        password: sshAuth === 'password' ? sshPass : '',
        private_key: sshAuth === 'key' ? sshKey : '',
        cert_mode: sshCertMode,
        domain: sshDomain.trim(),
        cf_token: sshCertMode === 'dns' ? sshCFToken.trim() : '',
      }, csrf, 15000)
      if (!res.ok) {
        setFailed(true)
        return
      }
      setSshPass('')
      setSshKey('')
      setSshCFToken('')
      setDeployStatus({ running: true })
      const poll = async () => {
        try {
          const r = await fetch('/api/cluster/deploy-task', { credentials: 'same-origin' })
          if (!r.ok) return
          const d = await r.json()
          setDeployStatus(d)
          if (d.running) window.setTimeout(poll, 2500)
        } catch {}
      }
      window.setTimeout(poll, 2000)
    } catch {
      setFailed(true)
    } finally {
      setBusy(false)
    }
  }

  const members = view?.members ?? []
  const imported = view?.imported ?? []
  const importedSet = new Set(imported.map(i => `${i.origin}\n${i.node_name}`))
  const time = (seconds?: number) => seconds ? new Date(seconds * 1000).toLocaleString() : '—'
  const onlineCount = members.filter(member => member.status === 'online').length
  const unreachableCount = members.filter(member => member.status === 'unreachable').length
  const waitingCount = members.filter(member => member.status === 'paired').length + (view?.pending_mesh ?? 0)

  return (
    <fieldset disabled={busy} className="space-y-4 min-w-0">
      {notice && (
        <div
          role="status"
          className="rounded-xl border px-4 py-3 text-sm"
          style={{
            background: 'var(--sg-live-bg)',
            borderColor: 'var(--sg-live-border)',
            color: 'var(--sg-live)',
          }}
        >
          {notice}
        </div>
      )}
      {failed && (
        <div
          role="alert"
          className="rounded-xl border px-4 py-3 text-sm flex flex-wrap items-center justify-between gap-3"
          style={{
            background: 'var(--sg-danger-bg)',
            borderColor: 'var(--sg-danger-border)',
            color: 'var(--sg-danger)',
          }}
        >
          <span>{error || t('操作失败，请检查双方 HTTPS、版本和面板地址。')}</span>
          <button type="button" className="sg-btn-secondary sg-btn-sm" onClick={() => run('status')}>
            {t('刷新配对状态')}
          </button>
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4 items-start">
        <section
          className={`${addMode === 'existing' ? 'sg-card p-5 sm:p-6 space-y-4 min-w-0 lg:col-start-1' : 'hidden'}`}
          data-cg-card="cluster-add"
        >
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <h2 className="text-base font-bold tracking-tight">{t('添加面板到集群')}</h2>
              <p className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('输入另一台已安装面板的地址与密码，自动建立双向加密互联并加入服务端出站。')}
              </p>
            </div>
          </div>

          <div
            className="sg-segmented w-full"
            style={{ display: 'grid', gridTemplateColumns: '1fr 1fr' }}
            role="radiogroup"
            aria-label={t('添加方式')}
          >
            <button
              type="button"
              role="radio"
              aria-checked={addMode === 'deploy'}
              className={addMode === 'deploy' ? 'is-active' : ''}
              onClick={() => setAddMode('deploy')}
            >
              {t('部署新服务器')}
            </button>
            <button
              type="button"
              role="radio"
              aria-checked={addMode === 'existing'}
              className={addMode === 'existing' ? 'is-active' : ''}
              onClick={() => setAddMode('existing')}
            >
              {t('添加已有面板')}
            </button>
          </div>

          <form className="space-y-3.5" onSubmit={event => { event.preventDefault(); void run('add') }}>
            <label className="block text-xs font-semibold">
              <span className="block mb-1.5">{t('对方面板地址')}</span>
              <input
                className="sg-input w-full h-10 px-3 text-sm"
                type="url"
                autoComplete="off"
                placeholder="https://panel.example.org:8443"
                required
                value={origin}
                onChange={event => setOrigin(event.target.value)}
              />
            </label>
            <label className="block text-xs font-semibold">
              <span className="block mb-1.5">{t('对方面板密码')}</span>
              <input
                className="sg-input w-full h-10 px-3 text-sm"
                type="password"
                autoComplete="off"
                required
                value={code}
                onChange={event => setCode(event.target.value)}
              />
            </label>
            <div className="flex gap-2 flex-wrap">
              <button type="submit" className="sg-btn-primary sg-btn-md" disabled={!origin.trim() || !code}>
                {t('添加到集群')}
              </button>
            </div>
          </form>
        </section>

        <section
          className={`${addMode === 'deploy' ? 'sg-card p-5 sm:p-6 space-y-4 min-w-0 lg:col-start-1' : 'hidden'}`}
          data-cg-card="cluster-deploy"
        >
          <div className="min-w-0">
            <h2 className="text-base font-bold tracking-tight">{t('添加面板到集群')}</h2>
            <p className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('通过 SSH 在新 Linux VPS 上运行 SingGate 安装脚本（TOFU 主机密钥校验，密码不进入命令行）。')}
            </p>
          </div>
          <div
            className="sg-segmented w-full"
            style={{ display: 'grid', gridTemplateColumns: '1fr 1fr' }}
            role="radiogroup"
            aria-label={t('添加方式')}
          >
            <button
              type="button"
              role="radio"
              aria-checked={addMode === 'deploy'}
              className={addMode === 'deploy' ? 'is-active' : ''}
              onClick={() => setAddMode('deploy')}
            >
              {t('部署新服务器')}
            </button>
            <button
              type="button"
              role="radio"
              aria-checked={addMode === 'existing'}
              className={addMode === 'existing' ? 'is-active' : ''}
              onClick={() => setAddMode('existing')}
            >
              {t('添加已有面板')}
            </button>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <label className="block text-xs font-semibold min-w-0">
              <span className="block mb-1.5">{t('服务器地址')}</span>
              <input className="sg-input w-full h-10 px-3 text-sm" placeholder="203.0.113.10" value={sshHost} onChange={event => setSshHost(event.target.value)} />
            </label>
            <label className="block text-xs font-semibold min-w-0">
              <span className="block mb-1.5">{t('SSH 端口')}</span>
              <input className="sg-input w-full h-10 px-3 text-sm tabular-nums" value={sshPort} onChange={event => setSshPort(event.target.value)} />
            </label>
            <label className="block text-xs font-semibold min-w-0">
              <span className="block mb-1.5">{t('SSH 用户名')}</span>
              <input className="sg-input w-full h-10 px-3 text-sm" value={sshUser} onChange={event => setSshUser(event.target.value)} />
            </label>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <label className="block text-xs font-semibold min-w-0">
              <span className="block mb-1.5">{t('认证方式')}</span>
              <select className="sg-input w-full h-10 px-3 text-sm" value={sshAuth} onChange={event => setSshAuth(event.target.value as 'password' | 'key')}>
                <option value="password">{t('密码')}</option>
                <option value="key">{t('私钥')}</option>
              </select>
            </label>
            <label className="block text-xs font-semibold min-w-0">
              <span className="block mb-1.5">{t('证书模式')}</span>
              <select className="sg-input w-full h-10 px-3 text-sm" value={sshCertMode} onChange={event => setSshCertMode(event.target.value as 'ip' | 'port' | 'dns')}>
                <option value="ip">IP</option>
                <option value="port">Port (HTTP-01)</option>
                <option value="dns">Cloudflare DNS</option>
              </select>
            </label>
          </div>
          {sshAuth === 'password' ? (
            <label className="block text-xs font-semibold">
              <span className="block mb-1.5">{t('SSH 密码')}</span>
              <input className="sg-input w-full h-10 px-3 text-sm" type="password" autoComplete="off" value={sshPass} onChange={event => setSshPass(event.target.value)} />
            </label>
          ) : (
            <label className="block text-xs font-semibold">
              <span className="block mb-1.5">{t('SSH 私钥（PEM）')}</span>
              <textarea className="sg-input w-full p-3 font-mono text-xs" rows={4} value={sshKey} onChange={event => setSshKey(event.target.value)} />
            </label>
          )}
          {sshCertMode !== 'ip' && (
            <label className="block text-xs font-semibold">
              <span className="block mb-1.5">{t('域名（端口 / DNS 模式必填）')}</span>
              <input className="sg-input w-full h-10 px-3 text-sm" placeholder="node.example.org" value={sshDomain} onChange={event => setSshDomain(event.target.value)} />
            </label>
          )}
          {sshCertMode === 'dns' && (
            <label className="block text-xs font-semibold">
              <span className="block mb-1.5">Cloudflare API Token</span>
              <input className="sg-input w-full h-10 px-3 text-sm" type="password" autoComplete="off" value={sshCFToken} onChange={event => setSshCFToken(event.target.value)} />
            </label>
          )}
          <button
            type="button"
            className="sg-btn-primary sg-btn-sm"
            disabled={!sshHost.trim() || deployStatus?.running || (sshAuth === 'password' ? !sshPass : !sshKey.trim())}
            onClick={() => void startSSHDeploy()}
          >
            {deployStatus?.running ? t('正在远程部署…') : t('开始 SSH 部署')}
          </button>
          {deployStatus?.done && (
            <p
              role="status"
              className="rounded-xl border px-3 py-2 text-xs font-medium"
              style={
                deployStatus.ok
                  ? { background: 'var(--sg-live-bg)', borderColor: 'var(--sg-live-border)', color: 'var(--sg-live)' }
                  : { background: 'var(--sg-danger-bg)', borderColor: 'var(--sg-danger-border)', color: 'var(--sg-danger)' }
              }
            >
              {deployStatus.ok ? t('SSH 部署完成') : t('SSH 部署失败')}
            </p>
          )}
          {deployStatus?.log && (
            <pre
              dir="ltr"
              className="p-3 rounded-xl border text-[11px] font-mono overflow-x-auto max-h-60 whitespace-pre-wrap"
              style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
            >
              {deployStatus.log}
            </pre>
          )}
        </section>

      <section
        className="sg-card p-5 sm:p-6 space-y-4 min-w-0 lg:col-start-2 lg:row-start-1"
        data-cg-card="cluster-members"
      >
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <div className="flex items-center gap-2.5 flex-wrap">
              <h2 className="text-base font-bold tracking-tight">{t('集群成员')}</h2>
              {(members.length > 0 || waitingCount > 0) && (
                <div className="sg-node-sum">
                  <span className={`sg-node-count is-live ${onlineCount ? '' : 'is-zero'}`}>
                    <span className="sg-node-dot" />
                    {t('正常')} <bdi dir="ltr">{onlineCount}</bdi>
                  </span>
                  {unreachableCount > 0 && (
                    <span className="sg-node-count is-warn">
                      <span className="sg-node-dot" />
                      {t('异常')} <bdi dir="ltr">{unreachableCount}</bdi>
                    </span>
                  )}
                  {waitingCount > 0 && (
                    <span className="sg-node-count is-wait">
                      <span className="sg-node-dot" />
                      {t('等待互联')} <bdi dir="ltr">{waitingCount}</bdi>
                    </span>
                  )}
                </div>
              )}
            </div>
            <p className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('成员之间自动保持双向加密互联。')}
            </p>
          </div>
          <button
            type="button"
            className="sg-btn-secondary sg-btn-sm shrink-0"
            onClick={() => void run('mesh-sync')}
          >
            {t('检查')}
          </button>
        </div>

        {members.length === 0 && (
          <div
            className="py-6 px-4 rounded-2xl border border-dashed text-center text-xs"
            style={{
              background: 'var(--sg-surface-muted)',
              borderColor: 'var(--sg-border)',
              color: 'var(--sg-text-muted)',
            }}
          >
            {view ? t('本机还没有加入集群') : t('加载中…')}
          </div>
        )}

        {members.length > 0 && (
          <div className="divide-y border rounded-2xl overflow-hidden" style={{ borderColor: 'var(--sg-border)' }}>
            {members.map(member => {
              const snap = snapshots[member.origin]
              const status = snap?.status ?? member.status
              const inventory = snap?.inventory ?? member.inventory
              const nodes = snap?.nodes ?? member.nodes
              const memberConfirm = confirm && confirm.target === member.origin ? confirm : undefined
              const healthy = status === 'online'
              const detailsOpen = !!openDetails[member.origin]
              return (
                <div key={member.origin} className="p-4 space-y-3">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="space-y-1 min-w-0 flex-[1_1_12rem]">
                      <div className="flex items-center gap-2 flex-wrap">
                        <span className={`sg-live-dot ${healthy ? 'is-ok' : status === 'unreachable' ? 'is-bad' : 'is-warn'}`} />
                        <strong className="break-all text-sm font-bold">
                          {member.node_name || member.origin}
                        </strong>
                        {member.product === 'clashgate' && (
                          <span
                            className="px-2 py-0.5 rounded-md text-[11px] font-semibold border"
                            style={{
                              background: 'var(--sg-surface-muted)',
                              borderColor: 'var(--sg-border)',
                              color: 'var(--sg-text-secondary)',
                            }}
                          >
                            ClashGate
                          </span>
                        )}
                        {!healthy && (
                          <span
                            className="px-2 py-0.5 rounded-md text-[11px] font-semibold border"
                            style={{ background: 'var(--sg-warn-bg)', borderColor: 'var(--sg-warn-border)', color: 'var(--sg-warn)' }}
                          >
                            {status === 'unreachable' ? t('面板不可达') : t('已配对，尚未检查')}
                          </span>
                        )}
                      </div>
                      <p className="text-xs" style={{ color: 'var(--sg-text-muted)' }}>
                        {member.node_name && <><span dir="ltr">{member.origin}</span> · </>}
                        {t('对方版本')} {member.version ?? '—'} · {t('最近成功联系')} {time(member.last)}
                      </p>
                      {member.relay_tag && (
                        <p className="text-xs font-mono break-all" style={{ color: 'var(--sg-text-secondary)' }}>
                          {t('已启用互联出站')}: {member.relay_tag}
                        </p>
                      )}
                    </div>
                    <div className="flex flex-wrap items-center gap-2 shrink-0 max-w-full">
                      <button type="button" className="sg-btn-secondary sg-btn-sm" onClick={() => run('open', member.origin)}>
                        {t('打开面板')}
                      </button>
                      <a
                        className="sg-btn-secondary sg-btn-sm"
                        href={member.origin + '/login'}
                        target="_blank"
                        rel="noopener noreferrer"
                        referrerPolicy="no-referrer"
                      >
                        {t('打开对方登录页')}
                      </a>
                      <button type="button" className="sg-btn-secondary sg-btn-sm" onClick={() => run('check', member.origin)}>
                        {t('检查')}
                      </button>
                      {member.product !== 'clashgate' && (
                        <button
                          type="button"
                          className="sg-btn-secondary sg-btn-sm"
                          onClick={() => setConfirm({ action: 'upgrade', target: member.origin })}
                        >
                          {t('更新')}
                        </button>
                      )}
                      <button
                        type="button"
                        className="sg-btn-danger sg-btn-sm"
                        onClick={() => setConfirm({ action: member.product ? 'remove' : 'leave', target: member.origin })}
                      >
                        {member.product ? t('移除成员') : t('退出配对')}
                      </button>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      className="sg-btn-secondary sg-btn-sm"
                      aria-expanded={detailsOpen}
                      onClick={() => setOpenDetails(prev => ({ ...prev, [member.origin]: !prev[member.origin] }))}
                    >
                      {detailsOpen ? t('收起节点与更多操作') : t('查看节点与更多操作')}
                    </button>
                    {nodes && nodes.length > 0 && (
                      <span className="sg-pill">{t('{n} 个节点', { n: nodes.length })}</span>
                    )}
                  </div>

                  {detailsOpen && (
                    <div
                      className="rounded-xl border overflow-hidden"
                      style={{ borderColor: 'var(--sg-border)' }}
                    >
                      <div
                        className="px-4 py-3 flex flex-wrap items-start justify-between gap-3 border-b"
                        style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
                      >
                        <div className="min-w-0">
                          <h3 className="font-semibold text-sm">{t('成员节点清单')}</h3>
                          <p className="mt-0.5 text-xs" style={{ color: 'var(--sg-text-muted)' }}>
                            {t('每次手动刷新获取成员已应用节点快照，可复制链接或导入本机订阅。')}
                          </p>
                        </div>
                        <div className="flex flex-wrap gap-2">
                          <button type="button" className="sg-btn-primary sg-btn-sm" onClick={() => run('inventory', member.origin)}>
                            {t('刷新对方节点')}
                          </button>
                          {member.sharing ? (
                            <button type="button" className="sg-btn-secondary sg-btn-sm" onClick={() => run('revoke-inventory', member.origin)}>
                              {t('撤销清单授权')}
                            </button>
                          ) : (
                            <button
                              type="button"
                              className="sg-btn-secondary sg-btn-sm"
                              onClick={() => setConfirm({ action: 'grant-inventory', target: member.origin })}
                            >
                              {t('共享本机节点清单')}
                            </button>
                          )}
                        </div>
                      </div>
                      <div className="p-4 space-y-3">
                        <p className="text-xs" style={{ color: 'var(--sg-text-secondary)' }}>
                          {member.sharing ? t('对方可以读取本机节点清单。') : t('本机节点清单未共享。')}
                        </p>
                        <div role="status" className="text-xs" style={{ color: 'var(--sg-text-muted)' }}>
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
                                <div
                                  key={node.name}
                                  className="p-3 rounded-xl border flex flex-wrap items-center justify-between gap-3"
                                  style={{ borderColor: 'var(--sg-border)' }}
                                >
                                  <div className="flex flex-wrap items-center gap-2.5 min-w-0">
                                    <strong className="break-all text-sm">{node.name}</strong>
                                    <span
                                      className="font-mono text-[11px] px-2 py-0.5 rounded-md border"
                                      style={{
                                        background: 'var(--sg-surface-muted)',
                                        borderColor: 'var(--sg-border)',
                                        color: 'var(--sg-text-secondary)',
                                      }}
                                    >
                                      {node.protocol}
                                    </span>
                                    {node.incompatible && (
                                      <span className="text-xs" style={{ color: 'var(--sg-warn)' }}>{t('不兼容')}</span>
                                    )}
                                    <span className="text-xs" style={{ color: 'var(--sg-text-muted)' }}>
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
                                          onClick={() => run('import-node', member.origin, { node_name: node.name })}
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
                        <div className="flex flex-wrap items-center gap-2 pt-2 border-t" style={{ borderColor: 'var(--sg-border)' }}>
                          {!member.product && (
                            <button type="button" className="sg-btn-secondary sg-btn-sm" onClick={() => run('sync-relay', member.origin)}>
                              {t('同步互联出站')}
                            </button>
                          )}
                          {member.product !== 'clashgate' && (
                            <button
                              type="button"
                              className="sg-btn-secondary sg-btn-sm"
                              onClick={() => { setSyncPassword(''); setConfirm({ action: 'sync-config', target: member.origin }) }}
                            >
                              {t('同步配置到此成员')}
                            </button>
                          )}
                        </div>
                      </div>
                    </div>
                  )}

              {memberConfirm && (
                <div
                  className="rounded-xl border p-4 space-y-3"
                  style={{
                    background: 'var(--sg-warn-bg)',
                    borderColor: 'var(--sg-warn-border)',
                  }}
                >
                  <p className="break-all text-sm font-medium" style={{ color: 'var(--sg-warn)' }}>
                    {memberConfirm.action === 'grant-inventory'
                      ? t('允许此面板读取本机已应用节点及其连接凭证？')
                      : memberConfirm.action === 'upgrade'
                        ? t('确认远程升级此成员的面板与内核？')
                        : memberConfirm.action === 'sync-config'
                          ? t('将本机已应用的节点、出站、分流、设置和登录密码覆盖到此成员，保留对方证书与集群互联。端口冲突会自动调整。')
                          : memberConfirm.action === 'remove' ? t('确认从整个集群移除此成员？') : t('确认立即撤销授权？')}{' '}
                    {memberConfirm.target}
                  </p>
                  {memberConfirm.action === 'sync-config' && (
                    <label className="block text-xs font-semibold">
                      <span className="block mb-1.5">{t('对方面板密码')}</span>
                      <input
                        type="password"
                        className="sg-input w-full h-10 px-3 text-sm"
                        autoComplete="off"
                        value={syncPassword}
                        onChange={event => setSyncPassword(event.target.value)}
                      />
                    </label>
                  )}
                  <div className="flex gap-2 flex-wrap">
                    <button
                      type="button"
                      className="sg-btn-primary sg-btn-sm"
                      disabled={memberConfirm.action === 'sync-config' && !syncPassword}
                      onClick={() => run(memberConfirm.action, memberConfirm.target)}
                    >
                      {t('确认操作')}
                    </button>
                    <button
                      type="button"
                      className="sg-btn-secondary sg-btn-sm"
                      onClick={() => { setConfirm(undefined); setSyncPassword('') }}
                    >
                      {t('取消')}
                    </button>
                  </div>
                </div>
                  )}
                </div>
              )
            })}
          </div>
        )}

        {confirm?.action === 'leave-all' && (
          <div
            className="rounded-xl border p-4 flex flex-wrap items-center justify-between gap-3"
            style={{
              background: 'var(--sg-warn-bg)',
              borderColor: 'var(--sg-warn-border)',
            }}
          >
            <p className="text-sm font-medium" style={{ color: 'var(--sg-warn)' }}>
              {t('退出集群并断开本机与所有成员的互联？')}
            </p>
            <div className="flex gap-2">
              <button type="button" className="sg-btn-secondary sg-btn-sm" onClick={() => setConfirm(undefined)}>
                {t('取消')}
              </button>
              <button type="button" className="sg-btn-danger sg-btn-sm" onClick={() => void run('leave-all')}>
                {t('确认操作')}
              </button>
            </div>
          </div>
        )}

        {members.length > 0 && (
          <div className="flex justify-end">
            <button
              type="button"
              className="sg-btn-danger sg-btn-sm"
              onClick={() => setConfirm({ action: 'leave-all', target: '' })}
            >
              {t('退出集群')}
            </button>
          </div>
        )}
      </section>

      {imported.length > 0 && (
        <section className="sg-card p-5 sm:p-6 space-y-3 min-w-0 lg:col-start-1 lg:row-start-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-sm font-bold">{t('已导入订阅的成员节点')}</h3>
            <span
              className="px-2 py-0.5 rounded-full text-xs font-semibold border tabular-nums"
              style={{
                background: 'var(--sg-surface-muted)',
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-text-secondary)',
              }}
            >
              {imported.length}
            </span>
          </div>
          <div className="divide-y rounded-xl border" style={{ borderColor: 'var(--sg-border)' }}>
            {imported.map(item => (
              <div key={`${item.origin}:${item.node_name}`} className="p-3.5 flex flex-wrap items-center justify-between gap-3">
                <div className="flex flex-wrap items-center gap-2 min-w-0">
                  <strong className="break-all text-sm">{item.tag}</strong>
                  <span
                    className="font-mono text-[11px] px-2 py-0.5 rounded-md border"
                    style={{
                      background: 'var(--sg-surface-muted)',
                      borderColor: 'var(--sg-border)',
                      color: 'var(--sg-text-secondary)',
                    }}
                  >
                    {item.protocol}
                  </span>
                  <span className="text-xs break-all" style={{ color: 'var(--sg-text-muted)' }}>{item.origin}</span>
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
        <section
          className="sg-card p-5 sm:p-6 space-y-4 min-w-0 lg:col-start-1 lg:row-start-2"
          data-cg-card="node-name"
        >
          <div>
            <h2 className="text-base font-bold tracking-tight">{t('本机名称')}</h2>
            <p className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('其他面板添加本机后会显示这个名称；成员下次检查连接时同步更新。')}
            </p>
          </div>
          <form
            className="space-y-2"
            noValidate
            onSubmit={(event) => {
              event.preventDefault()
              void saveNodeName()
            }}
          >
            <div className="flex items-stretch gap-2" data-cg-row="node-name">
              <input
                id="node-name"
                name="node_name"
                dir="auto"
                autoComplete="off"
                spellCheck={false}
                aria-label={t('本机名称')}
                aria-invalid={nodeNameError ? 'true' : undefined}
                aria-describedby={nodeNameError ? 'node-name-help' : undefined}
                className="sg-input flex-1 min-w-0 h-10 px-3 text-sm"
                value={nodeNameInput}
                onChange={(event) => setNodeNameInput(event.target.value)}
              />
              <button
                type="submit"
                disabled={nameBusy || !!nodeNameError || nodeNameUnchanged}
                className="sg-btn-primary h-10 min-w-[5.5rem] px-5 shrink-0"
              >
                {nameBusy ? <Spinner size={13} /> : null}
                {nameBusy ? t('保存中…') : t('保存')}
              </button>
            </div>
            {nodeNameError && (
              <div id="node-name-help" role="alert" aria-live="polite" className="text-xs leading-5" style={{ color: 'var(--sg-danger)' }}>
                {nodeNameError}
              </div>
            )}
          </form>
        </section>
      </div>
    </fieldset>
  )
}
