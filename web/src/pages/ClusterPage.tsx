import { Panel } from '../components/GlassPanel'
import { copyText } from '../lib/clipboard'
import { useEffect, useState } from 'react'
import { CircleHelp } from 'lucide-react'
import { fetchState, postApi } from '../lib/api'
import type { ClusterMemberView, ClientState, ClusterView } from '../lib/types'
import { SgButton, SgInput, SgLinkButton, SgSelect, SgTabs } from '../components/AdaptiveControls'
import { Modal } from '../components/Modal'
import { Spinner } from '../components/Spinner'
import { Switch as GlassSwitch } from '@/components/liquid-glass/controls/Switch'
import { useLiquidTheme } from '@/lib/theme-context'

function TailscaleSwitch({
  checked,
  label,
  disabled = false,
  onChange,
}: {
  checked: boolean
  label: string
  disabled?: boolean
  onChange: (next: boolean) => void
}) {
  const liquid = useLiquidTheme()
  return liquid ? (
    <div className="sg-settings-switch inline-flex shrink-0" title={label}>
      <GlassSwitch
        checked={checked}
        onChange={onChange}
        label={label}
        size="md"
        color="#0868ec"
        disabled={disabled}
      />
    </div>
  ) : (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`sg-switch shrink-0 ${checked ? 'is-on' : ''}`}
    >
      <span />
    </button>
  )
}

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
  onNotify,
}: {
  onNotify: (message: string, ok: boolean) => void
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
  const [nameTouched, setNameTouched] = useState(false)
  const [nodeNameInput, setNodeNameInput] = useState(savedNodeName)
  const [nameBusy, setNameBusy] = useState(false)
  const tsCfg = state.settings.tailscale
  const [tsOpen, setTsOpen] = useState(false)
  const [tsBusy, setTsBusy] = useState(false)
  const [tsEnabled, setTsEnabled] = useState(false)
  const [tsAuthKey, setTsAuthKey] = useState('')
  const [tsControlURL, setTsControlURL] = useState('')
  const [tsHostname, setTsHostname] = useState('')
  const [tsExitNode, setTsExitNode] = useState(true)
  const [tsRoutes, setTsRoutes] = useState('')
  const [tsSSH, setTsSSH] = useState(false)
  const [tsDERPEnabled, setTsDERPEnabled] = useState(false)
  const [tsDERPPort, setTsDERPPort] = useState('')
  const [tsDERPSTUN, setTsDERPSTUN] = useState('3478')
  const [showTsKeyGuide, setShowTsKeyGuide] = useState(false)

  function openTailscaleModal() {
    setTsEnabled(!!tsCfg?.enabled)
    setTsAuthKey('')
    setTsControlURL(tsCfg?.control_url ?? '')
    setTsHostname(tsCfg?.hostname ?? '')
    setTsExitNode(tsCfg ? !!tsCfg.advertise_exit_node : true)
    setTsRoutes((tsCfg?.advertise_routes ?? []).join(', '))
    setTsSSH(!!tsCfg?.ssh_server)
    setTsDERPEnabled(!!tsCfg?.derp_enabled)
    setTsDERPPort(tsCfg?.derp_port ? String(tsCfg.derp_port) : '')
    setTsDERPSTUN(tsCfg?.derp_enabled ? String(tsCfg.derp_stun_port ?? 0) : '3478')
    setShowTsKeyGuide(false)
    setTsOpen(true)
  }

  async function saveTailscale() {
    if (tsBusy) return
    setTsBusy(true)
    try {
      const payload: Record<string, unknown> = {
        enabled: tsEnabled,
        control_url: tsControlURL.trim(),
        hostname: tsHostname.trim(),
        advertise_exit_node: tsExitNode,
        advertise_routes: tsRoutes
          .split(/[\s,]+/)
          .map((s) => s.trim())
          .filter(Boolean),
        ssh_server: tsSSH,
        derp_enabled: tsDERPEnabled,
        derp_port: tsDERPPort.trim() ? Number(tsDERPPort.trim()) || 0 : 0,
        derp_stun_port: tsDERPSTUN.trim() ? Number(tsDERPSTUN.trim()) || 0 : 0,
      }
      if (tsAuthKey.trim() !== '') {
        payload.auth_key = tsAuthKey.trim()
      }
      const res = await postApi('/api/tailscale', payload, csrf, 45000)
      if (res.state) ingest(res.state)
      if (!res.ok) {
        onNotify(res.code ? tCode(res.code) : t('操作失败'), false)
        return
      }
      setTsOpen(false)
      onNotify(t('Tailscale 配置已生效'), true)
    } catch {
      onNotify(t('操作失败'), false)
    } finally {
      setTsBusy(false)
    }
  }

  useEffect(() => {
    setNodeNameInput(savedNodeName)
    setNameTouched(false)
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
      if (['add', 'remove', 'leave', 'leave-all', 'mesh-sync', 'sync-relay', 'import-node', 'unimport-node'].includes(action)) {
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

  async function copyLink(uri: string) {
    const ok = await copyText(uri)
    onNotify(ok ? t('已复制分享链接') : t('复制失败，请检查浏览器剪贴板权限'), ok)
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
  const showNameError = nameTouched && !!nodeNameError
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
  const [deployStatus, setDeployStatus] = useState<{ host?: string; running?: boolean; done?: boolean; ok?: boolean; log?: string; error?: string }>()

  const [deployCheck, setDeployCheck] = useState(0)
  const [deployOffline, setDeployOffline] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    let timer = 0
    const poll = async () => {
      try {
        const r = await fetch('/api/cluster/deploy-task', {
          credentials: 'same-origin', cache: 'no-store', signal: controller.signal,
        })
        if (!r.ok) throw new Error()
        const task = await r.json()
        if (controller.signal.aborted) return
        setDeployOffline(false)
        setDeployStatus(task)
        if (task.running) timer = window.setTimeout(poll, 2500)
      } catch {
        if (controller.signal.aborted) return
        setDeployOffline(true)
        timer = window.setTimeout(poll, 5000)
      }
    }
    void poll()
    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [deployCheck])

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
        if (res.running) onNotify(t('已有部署任务正在进行，本次请求未启动'), false)
        else setFailed(true)
        return
      }
      setSshPass('')
      setSshKey('')
      setSshCFToken('')
      setDeployStatus({ running: true, host: sshHost.trim() })
    } catch {
      setFailed(true)
    } finally {
      setDeployCheck(n => n + 1)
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
    <>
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
          <SgButton tone="secondary" size="sm" onClick={() => run('status')}>
            {t('刷新配对状态')}
          </SgButton>
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-2 lg:grid-rows-[auto_1fr] gap-5 items-start">
        <Panel
          className={`${addMode === 'existing' ? 'sg-card p-5 sm:p-6 space-y-4 min-w-0 lg:col-start-1 lg:row-start-1 lg:row-span-2' : 'hidden'}`}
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

          <SgTabs
            ariaLabel={t('添加方式')}
            value={addMode}
            onValueChange={(value) => setAddMode(value as 'deploy' | 'existing')}
            options={[
              { value: 'deploy', label: t('部署新服务器') },
              { value: 'existing', label: t('添加已有面板') },
            ]}
          />

          <form className="space-y-3.5" onSubmit={event => { event.preventDefault(); void run('add') }}>
            <label className="block text-xs font-semibold">
              <span className="block mb-1.5">{t('对方面板地址')}</span>
              <SgInput
                className="w-full"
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
              <SgInput
                className="w-full"
                type="password"
                autoComplete="off"
                required
                value={code}
                onChange={event => setCode(event.target.value)}
              />
            </label>
            <div className="flex gap-2 flex-wrap">
              <SgButton
                type="submit"
                tone="primary"
                size="md"
                disabled={!origin.trim() || !code}
              >
                {t('添加到集群')}
              </SgButton>
            </div>
          </form>
        </Panel>

        <Panel
          className={`${addMode === 'deploy' ? 'sg-card p-5 sm:p-6 space-y-4 min-w-0 lg:col-start-1 lg:row-start-1 lg:row-span-2' : 'hidden'}`}
          data-cg-card="cluster-deploy"
        >
          <div className="min-w-0">
            <h2 className="text-base font-bold tracking-tight">{t('添加面板到集群')}</h2>
            <p className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('通过 SSH 在新 Linux VPS 上运行 SingGate 安装脚本（TOFU 主机密钥校验，密码不进入命令行）。')}
            </p>
          </div>
          <SgTabs
            ariaLabel={t('添加方式')}
            value={addMode}
            onValueChange={(value) => setAddMode(value as 'deploy' | 'existing')}
            options={[
              { value: 'deploy', label: t('部署新服务器') },
              { value: 'existing', label: t('添加已有面板') },
            ]}
          />
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <label className="block text-xs font-semibold min-w-0">
              <span className="block mb-1.5">{t('服务器地址')}</span>
              <SgInput className="w-full" placeholder="203.0.113.10" value={sshHost} onChange={event => setSshHost(event.target.value)} />
            </label>
            <label className="block text-xs font-semibold min-w-0">
              <span className="block mb-1.5">{t('SSH 端口')}</span>
              <SgInput className="w-full tabular-nums" value={sshPort} onChange={event => setSshPort(event.target.value)} />
            </label>
            <label className="block text-xs font-semibold min-w-0">
              <span className="block mb-1.5">{t('SSH 用户名')}</span>
              <SgInput className="w-full" value={sshUser} onChange={event => setSshUser(event.target.value)} />
            </label>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <SgSelect
              label={t('认证方式')}
              value={sshAuth}
              onValueChange={(value) => setSshAuth(value as 'password' | 'key')}
              options={[
                { value: 'password', label: t('密码') },
                { value: 'key', label: t('私钥') },
              ]}
            />
            <SgSelect
              label={t('证书模式')}
              value={sshCertMode}
              onValueChange={(value) => setSshCertMode(value as 'ip' | 'port' | 'dns')}
              options={[
                { value: 'ip', label: 'IP' },
                { value: 'port', label: 'Port (HTTP-01)' },
                { value: 'dns', label: 'Cloudflare DNS' },
              ]}
            />
          </div>
          {sshAuth === 'password' ? (
            <label className="block text-xs font-semibold">
              <span className="block mb-1.5">{t('SSH 密码')}</span>
              <SgInput className="w-full" type="password" autoComplete="off" value={sshPass} onChange={event => setSshPass(event.target.value)} />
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
              <SgInput className="w-full" placeholder="node.example.org" value={sshDomain} onChange={event => setSshDomain(event.target.value)} />
            </label>
          )}
          {sshCertMode === 'dns' && (
            <label className="block text-xs font-semibold">
              <span className="block mb-1.5">Cloudflare API Token</span>
              <SgInput className="w-full" type="password" autoComplete="off" value={sshCFToken} onChange={event => setSshCFToken(event.target.value)} />
            </label>
          )}
          <SgButton
            tone="primary"
            size="sm"
            disabled={!deployStatus || deployOffline || deployStatus.running || !sshHost.trim() ||
              (sshCertMode !== 'ip' && !sshDomain.trim()) || (sshCertMode === 'dns' && !sshCFToken.trim()) || (sshAuth === 'password' ? !sshPass : !sshKey.trim())}
            onClick={() => void startSSHDeploy()}
            icon={deployStatus?.running ? <Spinner size={13} /> : undefined}
          >
            {deployStatus?.running ? t('正在远程部署…') : t('开始 SSH 部署')}
          </SgButton>
          {deployOffline && <p role="status" className="sg-callout is-warn">{t('暂时无法获取部署状态，正在重试')}</p>}
          {deployStatus?.host && <p className="text-xs">{t('部署目标')} · {deployStatus.host}</p>}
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
              {!deployStatus.ok && deployStatus.error && <span> · {deployStatus.error}</span>}
            </p>
          )}
          {deployStatus?.log && (
            <details>
              <summary className="text-xs cursor-pointer">{t('部署日志（可能包含凭据）')}</summary>
              <pre
                dir="ltr"
                className="p-3 rounded-xl border text-[11px] font-mono overflow-x-auto max-h-60 whitespace-pre-wrap"
                style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
              >
                {deployStatus.log}
              </pre>
            </details>
          )}
        </Panel>

      <Panel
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
          <SgButton
            tone="secondary"
            size="sm"
            className="shrink-0"
            onClick={() => void run('mesh-sync')}
          >
            {t('检查')}
          </SgButton>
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
                      <SgButton tone="secondary" size="sm" onClick={() => run('open', member.origin)}>
                        {t('打开面板')}
                      </SgButton>
                      <SgLinkButton
                        tone="secondary"
                        size="sm"
                        href={member.origin + '/login'}
                        target="_blank"
                        rel="noopener noreferrer"
                        referrerPolicy="no-referrer"
                      >
                        {t('打开对方登录页')}
                      </SgLinkButton>
                      <SgButton tone="secondary" size="sm" onClick={() => run('check', member.origin)}>
                        {t('检查')}
                      </SgButton>
                      {member.product !== 'clashgate' && (
                        <SgButton
                          tone="secondary"
                          size="sm"
                          onClick={() => setConfirm({ action: 'upgrade', target: member.origin })}
                        >
                          {t('更新')}
                        </SgButton>
                      )}
                      <SgButton
                        tone="danger"
                        size="sm"
                        onClick={() => setConfirm({ action: member.product ? 'remove' : 'leave', target: member.origin })}
                      >
                        {member.product ? t('移除成员') : t('退出配对')}
                      </SgButton>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <SgButton
                      tone="secondary"
                      size="sm"
                      aria-expanded={detailsOpen}
                      onClick={() => setOpenDetails(prev => ({ ...prev, [member.origin]: !prev[member.origin] }))}
                    >
                      {detailsOpen ? t('收起节点与更多操作') : t('查看节点与更多操作')}
                    </SgButton>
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
                          <SgButton tone="primary" size="sm" onClick={() => run('inventory', member.origin)}>
                            {t('刷新对方节点')}
                          </SgButton>
                          {member.sharing ? (
                            <SgButton tone="secondary" size="sm" onClick={() => run('revoke-inventory', member.origin)}>
                              {t('撤销清单授权')}
                            </SgButton>
                          ) : (
                            <SgButton
                              tone="secondary"
                              size="sm"
                              onClick={() => setConfirm({ action: 'grant-inventory', target: member.origin })}
                            >
                              {t('共享本机节点清单')}
                            </SgButton>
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
                                    <span className="sg-compat-tag" title={t('支持 sing-box 客户端')}>
                                      sing-box
                                    </span>
                                    <span
                                      className={`sg-compat-tag ${node.clash_compatible === false ? 'is-unsupported' : 'is-clash'}`}
                                      title={
                                        node.clash_compatible === false
                                          ? t('Clash / Mihomo 不支持此节点，将在 Clash 订阅中自动忽略')
                                          : t('支持 Clash / Mihomo 客户端')
                                      }
                                    >
                                      Clash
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
                                      <SgButton tone="secondary" size="sm" onClick={() => copyLink(node.share_uri!)}>
                                        {t('复制链接')}
                                      </SgButton>
                                    )}
                                    {node.outbounds && node.outbounds.length > 0 && (
                                      isImported ? (
                                        <SgButton
                                          tone="secondary"
                                          size="sm"
                                          onClick={() => run('unimport-node', member.origin, { node_name: node.name })}
                                        >
                                          {t('移出订阅')}
                                        </SgButton>
                                      ) : (
                                        <SgButton
                                          tone="primary"
                                          size="sm"
                                          onClick={() => run('import-node', member.origin, { node_name: node.name })}
                                        >
                                          {t('加入订阅')}
                                        </SgButton>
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
                            <SgButton tone="secondary" size="sm" onClick={() => run('sync-relay', member.origin)}>
                              {t('同步互联出站')}
                            </SgButton>
                          )}
                          {member.product !== 'clashgate' && (
                            <SgButton
                              tone="secondary"
                              size="sm"
                              onClick={() => { setSyncPassword(''); setConfirm({ action: 'sync-config', target: member.origin }) }}
                            >
                              {t('同步配置到此成员')}
                            </SgButton>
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
                      <SgInput
                        type="password"
                        className="w-full"
                        autoComplete="off"
                        value={syncPassword}
                        onChange={event => setSyncPassword(event.target.value)}
                      />
                    </label>
                  )}
                  <div className="flex gap-2 flex-wrap">
                    <SgButton
                      tone="primary"
                      size="sm"
                      disabled={memberConfirm.action === 'sync-config' && !syncPassword}
                      onClick={() => run(memberConfirm.action, memberConfirm.target)}
                    >
                      {t('确认操作')}
                    </SgButton>
                    <SgButton
                      tone="secondary"
                      size="sm"
                      onClick={() => { setConfirm(undefined); setSyncPassword('') }}
                    >
                      {t('取消')}
                    </SgButton>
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
              <SgButton tone="secondary" size="sm" onClick={() => setConfirm(undefined)}>
                {t('取消')}
              </SgButton>
              <SgButton tone="danger" size="sm" onClick={() => void run('leave-all')}>
                {t('确认操作')}
              </SgButton>
            </div>
          </div>
        )}

        {members.length > 0 && (
          <div className="flex justify-end">
            <SgButton
              tone="danger"
              size="sm"
              onClick={() => setConfirm({ action: 'leave-all', target: '' })}
            >
              {t('退出集群')}
            </SgButton>
          </div>
        )}
      </Panel>

      {imported.length > 0 && (
        <Panel className="sg-card p-5 sm:p-6 space-y-3 min-w-0 lg:col-start-1 lg:row-start-3">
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
                  <span className="sg-compat-tag" title={t('支持 sing-box 客户端')}>
                    sing-box
                  </span>
                  <span
                    className={`sg-compat-tag ${item.clash_compatible === false ? 'is-unsupported' : 'is-clash'}`}
                    title={
                      item.clash_compatible === false
                        ? t('Clash / Mihomo 不支持此节点，将在 Clash 订阅中自动忽略')
                        : t('支持 Clash / Mihomo 客户端')
                    }
                  >
                    Clash
                  </span>
                  <span className="text-xs break-all" style={{ color: 'var(--sg-text-muted)' }}>{item.origin}</span>
                </div>
                <div className="flex gap-2">
                  {item.share_uri && (
                    <SgButton tone="secondary" size="sm" onClick={() => copyLink(item.share_uri!)}>
                      {t('复制链接')}
                    </SgButton>
                  )}
                  <SgButton
                    tone="secondary"
                    size="sm"
                    onClick={() => run('unimport-node', item.origin, { node_name: item.node_name })}
                  >
                    {t('移出订阅')}
                  </SgButton>
                </div>
              </div>
            ))}
          </div>
        </Panel>
      )}
        <div className="space-y-5 min-w-0 lg:col-start-2 lg:row-start-2">
          <Panel
            className="sg-card p-5 sm:p-6 space-y-4 min-w-0"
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
                <SgInput
                  id="node-name"
                  name="node_name"
                  dir="auto"
                  autoComplete="off"
                  spellCheck={false}
                  aria-label={t('本机名称')}
                  aria-invalid={showNameError ? 'true' : undefined}
                  aria-describedby={showNameError ? 'node-name-help' : undefined}
                  className="min-w-0 flex-1"
                  value={nodeNameInput}
                  onChange={(event) => {
                    setNameTouched(true)
                    setNodeNameInput(event.target.value)
                  }}
                />
                <SgButton
                  type="submit"
                  tone="primary"
                  size="md"
                  disabled={nameBusy || !!nodeNameError || nodeNameUnchanged}
                  className="min-w-[5.5rem] shrink-0"
                  icon={nameBusy ? <Spinner size={13} /> : undefined}
                >
                  {nameBusy ? t('保存中…') : t('保存')}
                </SgButton>
              </div>
              {showNameError && (
                <div id="node-name-help" role="alert" aria-live="polite" className="text-xs leading-5" style={{ color: 'var(--sg-danger)' }}>
                  {nodeNameError}
                </div>
              )}
            </form>
          </Panel>

          <Panel id="cluster-tailscale-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center gap-3 min-h-[80px]">
            <div className="flex items-center justify-between gap-4">
              <div className="min-w-0">
                <h2 className="text-base font-bold tracking-tight flex items-center gap-2 flex-wrap">
                  {t('Tailscale 组网')}
                  {tsCfg?.enabled && <span className="sg-pill is-live">{t('已启用')}</span>}
                  {tsCfg?.derp_enabled && <span className="sg-pill">DERP</span>}
                </h2>
                <p className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                  {t('配置 Exit Node 出口节点、Tailscale SSH 与自建 DERP 中继')}
                </p>
              </div>
              <SgButton
                tone="secondary"
                size="sm"
                disabled={tsBusy || state.custom_active}
                onClick={openTailscaleModal}
                className="shrink-0"
              >
                {t('配置')}
              </SgButton>
            </div>
          </Panel>
        </div>
      </div>
    </fieldset>

    <Modal
      open={tsOpen}
      title={t('Tailscale 组网配置')}
      maxWidth="max-w-xl"
      closeLabel={t('关闭')}
      onClose={() => {
        if (!tsBusy) setTsOpen(false)
      }}
    >
      <div className="space-y-4">
        <div className="flex items-center justify-between gap-4">
          <div>
            <div className="text-sm font-semibold">{t('启用 Tailscale 节点')}</div>
            <p className="text-xs text-[var(--sg-text-secondary)]">{t('由 sing-box 内置运行，可作为 Exit Node 或启用 Tailscale SSH')}</p>
          </div>
          <TailscaleSwitch checked={tsEnabled} label={t('启用 Tailscale 节点')} onChange={setTsEnabled} />
        </div>

        {tsEnabled && (
          <div className="space-y-3 pt-1">
            <div>
              <label htmlFor="ts-auth-key" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                {t('Tailscale Auth Key')}
              </label>
              <div className="flex items-stretch gap-2">
                <SgInput
                  id="ts-auth-key"
                  dir="ltr"
                  type="text"
                  value={tsAuthKey}
                  onChange={(e) => setTsAuthKey(e.target.value)}
                  placeholder={tsCfg?.has_auth_key ? t('已保存（留空保持不变）') : 'tskey-auth-...'}
                  autoComplete="off"
                  spellCheck={false}
                  className="min-w-0 flex-1"
                  inputClassName="font-mono"
                />
                <SgButton
                  type="button"
                  tone="secondary"
                  size="md"
                  icon={<CircleHelp size={14} />}
                  className="shrink-0 whitespace-nowrap"
                  aria-expanded={showTsKeyGuide}
                  onClick={() => setShowTsKeyGuide((prev) => !prev)}
                >
                  {t('如何获取')}
                </SgButton>
              </div>
              {showTsKeyGuide && (
                <div
                  className="mt-2.5 rounded-xl border px-3.5 py-3 text-xs leading-relaxed space-y-1.5"
                  style={{
                    borderColor: 'var(--sg-border)',
                    backgroundColor: 'var(--sg-surface-muted)',
                    color: 'var(--sg-text-secondary)',
                  }}
                >
                  <p className="font-semibold" style={{ color: 'var(--sg-text)' }}>
                    {t('获取 Tailscale Auth Key 步骤')}
                  </p>
                  <ol className="list-decimal pl-4 space-y-1">
                    <li>{t('登录 Tailscale 后台（login.tailscale.com），进入「Settings → Keys（密钥）」。')}</li>
                    <li>{t('在 Auth keys 区域点击「Generate auth key」，按需勾选 Reusable（可复用）或设置有效期后生成。')}</li>
                    <li>{t('复制 tskey-auth-... 开头的密钥粘贴到上方；若使用自建 Headscale，请在下方填写控制服务器地址并粘贴对应的 Pre-Auth Key。')}</li>
                    <li>{t('若启用了 Exit Node 或广播子网路由，设备首次上线后需在 Tailscale 后台对应机器的「Edit route settings」中批准放行。')}</li>
                  </ol>
                </div>
              )}
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label htmlFor="ts-hostname" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('节点主机名（可选）')}
                </label>
                <SgInput
                  id="ts-hostname"
                  dir="ltr"
                  type="text"
                  value={tsHostname}
                  onChange={(e) => setTsHostname(e.target.value)}
                  placeholder={t('留空使用默认主机名')}
                  autoComplete="off"
                  spellCheck={false}
                  className="w-full"
                />
              </div>
              <div>
                <label htmlFor="ts-control-url" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('控制服务器地址（可选）')}
                </label>
                <SgInput
                  id="ts-control-url"
                  dir="ltr"
                  type="text"
                  value={tsControlURL}
                  onChange={(e) => setTsControlURL(e.target.value)}
                  placeholder={t('留空使用官方 Tailscale（支持 Headscale）')}
                  autoComplete="off"
                  spellCheck={false}
                  className="w-full"
                  inputClassName="font-mono"
                />
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <label className="flex items-center justify-between gap-3 px-3.5 py-2.5 rounded-xl border border-[var(--sg-border)] text-sm cursor-pointer">
                <span className="font-medium">{t('出口节点（Exit Node）')}</span>
                <input
                  type="checkbox"
                  checked={tsExitNode}
                  onChange={(e) => setTsExitNode(e.target.checked)}
                  className="accent-[var(--sg-accent)]"
                />
              </label>
              <label className="flex items-center justify-between gap-3 px-3.5 py-2.5 rounded-xl border border-[var(--sg-border)] text-sm cursor-pointer">
                <span className="font-medium">{t('Tailscale SSH')}</span>
                <input
                  type="checkbox"
                  checked={tsSSH}
                  onChange={(e) => setTsSSH(e.target.checked)}
                  className="accent-[var(--sg-accent)]"
                />
              </label>
            </div>

            <div>
              <label htmlFor="ts-routes" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                {t('广播子网路由（可选）')}
              </label>
              <SgInput
                id="ts-routes"
                dir="ltr"
                type="text"
                value={tsRoutes}
                onChange={(e) => setTsRoutes(e.target.value)}
                placeholder="10.0.0.0/24, 192.168.1.0/24"
                autoComplete="off"
                spellCheck={false}
                className="w-full"
                inputClassName="font-mono"
              />
            </div>
          </div>
        )}

        <div className="border-t border-[var(--sg-border)] pt-4 space-y-3">
          <div className="flex items-center justify-between gap-4">
            <div>
              <div className="text-sm font-semibold">{t('自建 DERP 中继服务')}</div>
              <p className="text-xs text-[var(--sg-text-secondary)]">{t('复用本机 HTTPS 证书，启用 Tailscale 时自动校验同网设备')}</p>
            </div>
            <TailscaleSwitch checked={tsDERPEnabled} label={t('自建 DERP 中继服务')} onChange={setTsDERPEnabled} />
          </div>

          {tsDERPEnabled && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label htmlFor="ts-derp-port" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('DERP HTTPS 端口')}
                </label>
                <SgInput
                  id="ts-derp-port"
                  dir="ltr"
                  type="text"
                  value={tsDERPPort}
                  onChange={(e) => setTsDERPPort(e.target.value)}
                  placeholder={t('留空随机端口')}
                  autoComplete="off"
                  spellCheck={false}
                  className="w-full"
                  inputClassName="font-mono"
                />
              </div>
              <div>
                <label htmlFor="ts-stun-port" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('STUN UDP 端口')}
                </label>
                <SgInput
                  id="ts-stun-port"
                  dir="ltr"
                  type="text"
                  value={tsDERPSTUN}
                  onChange={(e) => setTsDERPSTUN(e.target.value)}
                  placeholder={t('默认 3478，填 0 关闭')}
                  autoComplete="off"
                  spellCheck={false}
                  className="w-full"
                  inputClassName="font-mono"
                />
              </div>
            </div>
          )}
        </div>

        <div className="flex justify-end gap-2.5 pt-2">
          <SgButton tone="secondary" size="md" disabled={tsBusy} onClick={() => setTsOpen(false)}>
            {t('取消')}
          </SgButton>
          <SgButton
            tone="primary"
            size="md"
            disabled={tsBusy}
            icon={tsBusy ? <Spinner size={14} /> : undefined}
            onClick={() => void saveTailscale()}
          >
            {tsBusy ? t('保存中…') : t('保存并应用')}
          </SgButton>
        </div>
      </div>
    </Modal>
    </>
  )
}
