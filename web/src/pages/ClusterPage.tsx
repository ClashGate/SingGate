import { Panel } from '../components/GlassPanel'
import { useEffect, useRef, useState } from 'react'
import { copyText } from '../lib/clipboard'
import { CircleHelp } from 'lucide-react'
import { ApiError, fetchState, postApi } from '../lib/api'
import type { ClientState, ClusterView } from '../lib/types'
import { SgButton, SgInput, SgSelect, SgTabs } from '../components/AdaptiveControls'
import { TaskProgress, ClusterTarget } from '../components/TaskProgress'
import { Modal, TaskDialog } from '../components/Modal'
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
  | 'open'
  | 'upgrade'
  | 'sync-config'
  | 'add'
  | 'mesh-sync'
  | 'remove'
  | 'leave-all'
  | 'leave'
  | 'status'

const LOCAL_NODE_NAME_MAX = 15
const LOCAL_NODE_NAME_BAD = /[\x00-\x1f\x7f-\x9f\u200b-\u200f\u2028-\u202e\u2060-\u2064\u2066-\u2069\ufeff]/
const LOCAL_NODE_NAME_RESERVED = ['DIRECT', 'REJECT', 'REJECT-DROP', 'PASS', 'COMPATIBLE', 'GLOBAL']
const LOCAL_NODE_NAME_DNS = /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,13}[A-Za-z0-9])?$/

export function ClusterPage({
  state,
  csrf,
  t,
  tCode,
  ingest,
  onNotify,
  onUnauthorized,
}: {
  onNotify: (message: string, ok: boolean) => void
  onUnauthorized?: () => void
  state: ClientState
  csrf: string
  ingest: (next: ClientState) => void
  t: (key: string, params?: Record<string, string | number>) => string
  tCode: (code: string, params?: Record<string, string | number>) => string
}) {
  const [view, setView] = useState<ClusterView>()
  const [origin, setOrigin] = useState('')
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [task, setTask] = useState<{ action: Action; target: string; name?: string }>()
  const actionLock = useRef(false)
  const [confirm, setConfirm] = useState<{ action: Action; target: string; name?: string }>()
  const [addMode, setAddMode] = useState<'deploy' | 'existing'>('existing')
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
    setTsDERPSTUN(tsCfg?.derp_enabled ? String(tsCfg.derp_stun_port ?? 3478) : '3478')
    setShowTsKeyGuide(false)
    setTsOpen(true)
  }

  const normRoutes = (raw: string) =>
    raw
      .split(/[\s,]+/)
      .map((s) => s.trim())
      .filter(Boolean)
      .join(',')

  const tsDirty =
    tsEnabled !== !!tsCfg?.enabled ||
    tsAuthKey.trim() !== '' ||
    tsControlURL.trim() !== (tsCfg?.control_url ?? '').trim() ||
    tsHostname.trim() !== (tsCfg?.hostname ?? '').trim() ||
    tsExitNode !== (tsCfg ? !!tsCfg.advertise_exit_node : true) ||
    normRoutes(tsRoutes) !== (tsCfg?.advertise_routes ?? []).join(',') ||
    tsSSH !== !!tsCfg?.ssh_server ||
    tsDERPEnabled !== !!tsCfg?.derp_enabled ||
    tsDERPPort.trim() !== (tsCfg?.derp_port ? String(tsCfg.derp_port) : '') ||
    tsDERPSTUN.trim() !== (tsCfg?.derp_enabled ? String(tsCfg.derp_stun_port ?? 3478) : '3478')

  async function saveTailscale() {
    if (tsBusy || !tsDirty) return
    const parsePort = (raw: string, fallback: number): number | null => {
      const s = raw.trim()
      if (!s) return fallback
      if (!/^\d+$/.test(s)) return null
      const n = Number(s)
      return n >= 0 && n <= 65535 ? n : null
    }
    const derpPort = parsePort(tsDERPPort, 0)
    const stunPort = parsePort(tsDERPSTUN, 3478)
    if (derpPort === null || stunPort === null) {
      onNotify(tCode('invalid_port'), false)
      return
    }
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
        derp_port: derpPort,
        derp_stun_port: stunPort,
      }
      if (tsAuthKey.trim() !== '') {
        payload.auth_key = tsAuthKey.trim()
      }
      const res = await postApi('/api/tailscale', payload, csrf, 45000)
      if (res.state) ingest(res.state)
      if (!res.ok) {
        const base = res.code ? tCode(res.code, res.params) : t('操作失败')
        onNotify(res.detail ? `${base}: ${res.detail}` : base, false)
        return
      }
      setTsOpen(false)
      onNotify(t('Tailscale 配置已生效'), true)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized?.()
        return
      }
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
        if (!result.ok) onNotify(t('操作失败，请检查双方 HTTPS、版本和面板地址。'), false)
      }
    }).catch(() => {
      if (current) onNotify(t('操作失败，请检查双方 HTTPS、版本和面板地址。'), false)
    })
    return () => { current = false }
  }, [csrf, onNotify, t])

  // Reuse the panel poll for background status changes without probing peers here.
  useEffect(() => {
    const inventory = state.cluster_inventory
    if (!inventory?.length) return
    setView(current => current && {
      ...current,
      members: current.members.map(member => {
        const fresh = inventory.find(item => item.origin === member.origin)
        return fresh ? { ...member, status: fresh.status } : member
      }),
    })
  }, [state.cluster_inventory])

  async function run(action: Action, targetOrigin = '', extra?: { node_name?: string }) {
    if (actionLock.current) return
    actionLock.current = true
    const target = action === 'add' ? origin.trim() : targetOrigin
    const loginWindow = action === 'open' ? window.open('', '_blank') : null
    if (loginWindow) {
      loginWindow.opener = null
      const doc = loginWindow.document
      doc.title = 'SingGate'
      doc.body.style.cssText = 'display:grid;place-content:center;justify-items:center;gap:16px;margin:0;height:100vh;font:16px system-ui;color-scheme:light dark;background:Canvas;color:CanvasText'
      const logo = doc.createElement('img')
      logo.src = '/brand/singgate.svg?record3'
      logo.width = 56
      doc.body.append(logo, t('正在获取免登录链接…'))
    }
    let opening = false
    setBusy(true)
    setTask({ action, target, name: confirm?.name || view?.members.find(m => m.origin === target)?.node_name })
    setConfirm(undefined)
    try {
      const response = await postApi('/api/cluster', {
        action,
        origin: target,
        password: action === 'add' ? code : undefined,
        node_name: extra?.node_name,
      }, csrf, action === 'add' || action === 'mesh-sync' ? 125000 : 65000)
      if (!response.ok || !response.cluster) {
        const msg = response.code === 'invalid_credentials'
          ? t('对方面板密码错误')
          : response.code === 'mesh_already'
            ? t('该面板已加入集群。')
            : response.code === 'mesh_version'
              ? t('请将对方升级到 SingGate 0.21 或 ClashGate test 1.68 及以上。')
              : t('操作失败，请检查双方 HTTPS、版本和面板地址。')
        onNotify(msg, false)
        return
      }
      const cluster = response.cluster
      setView(cluster)
      if (['add', 'remove', 'leave', 'leave-all', 'mesh-sync'].includes(action)) {
        if (response.state) ingest(response.state)
        else void fetchState().then(ingest).catch(() => {})
      }
      if (action === 'add') {
        setOrigin('')
        onNotify(t('已加入集群。'), true)
      }
      if (action === 'mesh-sync' && !cluster.pending_mesh) onNotify(t('已检查集群成员。'), true)
      if (cluster.pending_mesh) {
        onNotify(
          action === 'remove' || action === 'leave-all'
            ? t('本机已断开。部分成员未收到通知，恢复在线后请检查集群。')
            : t('部分成员未能互联，恢复在线后请点击「检查」重试。'),
          false,
        )
      }
      if (action === 'open' && response.url) {
        opening = true
        if (loginWindow && !loginWindow.closed) loginWindow.location.replace(response.url)
        else window.open(response.url, '_blank', 'noopener,noreferrer')
      }
      if (action === 'remove' || action === 'leave' || action === 'leave-all') {
        if (!cluster.pending_mesh) onNotify(action === 'leave-all' ? t('已退出集群') : t('已移除成员'), true)
      }
      if (action === 'upgrade') {
        onNotify(t('已向成员发送升级指令，稍后可刷新健康状态确认新版本。'), true)
      }
      if (action === 'sync-config') {
        onNotify(
          [t('配置已同步到成员并生效。'), ...(response.port_changes?.length ? [t('已自动调整冲突端口'), ...response.port_changes] : [])].join(' · '),
          true,
        )
      }
    } catch {
      onNotify(t('操作失败，请检查双方 HTTPS、版本和面板地址。'), false)
    } finally {
      actionLock.current = false
      setTask(undefined)
      if (loginWindow && !opening && !loginWindow.closed) loginWindow.close()
      if (action === 'add') {
        setCode('')
      }
      setBusy(false)
    }
  }

  const nodeNameTrimmed = nodeNameInput.trim()
  const nodeNameError =
    nodeNameTrimmed === ''
      ? t('本机名称不能为空')
      : Array.from(nodeNameTrimmed).length > LOCAL_NODE_NAME_MAX
        ? t('本机名称最多 {n} 个字符', { n: LOCAL_NODE_NAME_MAX })
        : LOCAL_NODE_NAME_BAD.test(nodeNameTrimmed)
          ? t('本机名称不能包含换行、控制字符或不可见字符')
          : !LOCAL_NODE_NAME_DNS.test(nodeNameTrimmed)
            ? t('本机名称仅支持英文字母、数字和连字符（-），且不能以连字符开头或结尾')
            : LOCAL_NODE_NAME_RESERVED.includes(nodeNameTrimmed.toUpperCase())
              ? t('「{name}」是内核保留名称，请换一个', { name: nodeNameTrimmed })
              : ''
  const showNameError = nameTouched && !!nodeNameError
  const nodeNameUnchanged = !!state.settings.node_name_set && nodeNameTrimmed === savedNodeName

  async function saveNodeName() {
    if (nameBusy || nodeNameError || nodeNameUnchanged) return
    setNameBusy(true)
    try {
      const result = await postApi('/api/settings', { node_name: nodeNameTrimmed }, csrf)
      if (!result.ok) {
        onNotify(tCode(result.code, result.params), false)
        return
      }
      await fetchState().then(ingest)
      onNotify(t('本机名称已保存为「{name}」，其他成员检查后会同步显示。', { name: nodeNameTrimmed }), true)
    } catch {
      onNotify(t('本机名称保存失败'), false)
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
  const [deployStatus, setDeployStatus] = useState<{ host?: string; running?: boolean; done?: boolean; ok?: boolean; log?: string; error?: string; joining?: boolean; panel_url?: string; panel_password?: string; pending_mesh?: number; elapsed?: number; remaining?: number }>()

  const [deployDialog, setDeployDialog] = useState<'confirm' | 'task'>()
  const [showPassword, setShowPassword] = useState(false)
  const submitting = useRef(false)
  const tracking = useRef(false)
  const [deployCheck, setDeployCheck] = useState(0)
  const [deployOffline, setDeployOffline] = useState(false)

  const deploying = !!deployStatus?.running || submitting.current
  function closeDeploy() {
    if (deploying && !deployOffline) return
    setDeployDialog(undefined)
    setShowPassword(false)
  }
  async function copyDeployment(value: string) {
    const ok = await copyText(value)
    onNotify(ok ? t('已复制') : t('复制失败，请检查浏览器剪贴板权限'), ok)
  }

  useEffect(() => {
    const controller = new AbortController()
    let timer = 0
    const poll = async () => {
      const request = new AbortController()
      const abort = () => request.abort()
      controller.signal.addEventListener('abort', abort)
      const timeout = window.setTimeout(abort, 15000)
      try {
        const r = await fetch('/api/cluster/deploy-task', {
          credentials: 'same-origin', cache: 'no-store', signal: request.signal,
        })
        if (!r.ok) throw new Error()
        const task = await r.json()
        if (controller.signal.aborted) return
        setDeployOffline(false)
        if (!task.running && !task.done && tracking.current) {
          tracking.current = false
          setShowPassword(false)
          setDeployDialog(undefined)
          onNotify(t('部署状态已丢失，请先在目标服务器运行 singgate info 确认安装结果。'), false)
        }
        setDeployStatus(task)
        if (task.running) {
          tracking.current = true
          setDeployDialog('task')
        }
        if (task.done && tracking.current) {
          tracking.current = false
          setShowPassword(false)
          setDeployDialog('task')
          if (task.ok) {
            void postApi('/api/cluster', { action: 'status' }, csrf).then(res => {
              if (res.cluster && !controller.signal.aborted) setView({ ...res.cluster, pending_mesh: task.pending_mesh })
            }).catch(() => {})
            void fetchState().then(ingest).catch(() => {})
          }
        }
        if (task.done && (task.ok || task.panel_url || task.error === 'deploy_result_missing')) {
          setSshPass('')
          setSshKey('')
          setSshCFToken('')
        }
        if (task.running) timer = window.setTimeout(poll, 2500)
        else if (task.remaining && (task.panel_password || task.log)) {
          timer = window.setTimeout(() => {
            setShowPassword(false)
            setCode(value => value === task.panel_password ? '' : value)
            setDeployStatus(current => current && { ...current, panel_password: '', log: '' })
          }, task.remaining)
        }
      } catch {
        if (controller.signal.aborted) return
        setDeployOffline(true)
        timer = window.setTimeout(poll, 5000)
      } finally {
        window.clearTimeout(timeout)
        controller.signal.removeEventListener('abort', abort)
      }
    }
    void poll()
    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [deployCheck, csrf])

  async function startSSHDeploy() {
    if (submitting.current || deployStatus?.running || deployOffline || deployDialog !== 'confirm') return
    submitting.current = true
    setBusy(true)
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
        setDeployDialog(undefined)
        onNotify(res.running ? t('已有部署任务正在进行，本次请求未启动') : t('操作失败，请检查双方 HTTPS、版本和面板地址。'), false)
        return
      }
      tracking.current = true
      setDeployDialog('task')
      setDeployStatus({ running: true, host: sshHost.trim() })
    } catch {
      setDeployDialog(undefined)
      onNotify(t('操作失败，请检查双方 HTTPS、版本和面板地址。'), false)
    } finally {
      submitting.current = false
      setDeployCheck(n => n + 1)
      setBusy(false)
    }
  }

  const operation = task || confirm
  const action = operation?.action
  const destructive = action === 'leave-all' || action === 'remove' || action === 'leave'
  const actionTitle = action === 'add' ? (task ? t('正在添加面板到集群') : t('添加到集群'))
    : action === 'mesh-sync' ? t('检查集群连接')
    : action === 'open' ? t('打开面板')
    : action === 'upgrade' ? t('远程升级成员')
    : action === 'leave-all' ? t('退出集群')
    : action === 'sync-config' ? t('同步配置') : t('移除成员')
  const progressMessage = action === 'add' ? t('正在和对方面板建立双向加密互联，请稍候…')
    : action === 'open' ? t('正在获取免登录链接…')
    : action === 'mesh-sync' ? t('正在检查成员连接并同步集群…')
    : action === 'upgrade' ? t('正在向成员发送升级请求…')
    : action === 'sync-config' ? t('正在同步配置…')
    : t('正在断开连接并同步成员列表…')
  const members = view?.members ?? []
  const onlineCount = members.filter(member => member.status !== 'unreachable').length
  const unreachableCount = members.filter(member => member.status === 'unreachable').length

  return (
    <>
    <fieldset disabled={busy || (deploying && !deployOffline)} className="space-y-4 min-w-0">
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5 items-start">
        <div className="contents lg:flex lg:flex-col lg:gap-5 min-w-0">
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
          <Panel
            className={`${addMode === 'existing' ? 'sg-card p-5 sm:p-6 space-y-4 min-w-0' : 'hidden'}`}
            data-cg-card="cluster-add"
          >
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <h2 className="text-base font-bold tracking-tight">{t('添加面板到集群')}</h2>
                <p className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                  {t('输入另一台面板的地址与密码，加入集群统一管理。')}
                </p>
              </div>
            </div>

            <SgTabs
              ariaLabel={t('添加方式')}
              value={addMode}
              onValueChange={(value) => setAddMode(value as 'deploy' | 'existing')}
              options={[
                { value: 'existing', label: t('添加已有面板') },
                { value: 'deploy', label: t('部署新服务器') },
              ]}
            />

            <form className="space-y-3.5" onSubmit={event => { event.preventDefault(); setConfirm({ action: 'add', target: origin.trim() }) }}>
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
                  size="sm"
                  disabled={!origin.trim() || !code}
                >
                  {t('添加到集群')}
                </SgButton>
              </div>
            </form>
          </Panel>

          <Panel
            className={`${addMode === 'deploy' ? 'sg-card p-5 sm:p-6 space-y-4 min-w-0' : 'hidden'}`}
            data-cg-card="cluster-deploy"
          >
            <div className="min-w-0">
              <h2 className="text-base font-bold tracking-tight">{t('添加面板到集群')}</h2>
              <p className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('通过 SSH 安装 SingGate，完成后自动加入集群。')}
              </p>
            </div>
            <SgTabs
              ariaLabel={t('添加方式')}
              value={addMode}
              onValueChange={(value) => setAddMode(value as 'deploy' | 'existing')}
              options={[
                { value: 'existing', label: t('添加已有面板') },
                { value: 'deploy', label: t('部署新服务器') },
              ]}
            />
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <label className="block text-xs font-semibold min-w-0">
                <span className="block mb-1.5">{t('服务器地址')}</span>
                <SgInput className="w-full" placeholder="203.0.113.10" value={sshHost} onChange={event => {
                  setSshHost(event.target.value)
                  setSshPass('')
                  setSshKey('')
                  setSshCFToken('')
                }} />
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
                  { value: 'port', label: t('端口模式') },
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
            <div className="flex flex-wrap items-center gap-2">
              <SgButton
                tone="primary"
                size="sm"
                disabled={!deployStatus || deployOffline || deploying || !sshHost.trim() || !/^\d{1,5}$/.test(sshPort) || Number(sshPort) < 1 || Number(sshPort) > 65535 ||
                  (sshCertMode !== 'ip' && !sshDomain.trim()) || (sshCertMode === 'dns' && !sshCFToken.trim()) || (sshAuth === 'password' ? !sshPass : !sshKey.trim())}
                onClick={() => setDeployDialog('confirm')}
                icon={deployStatus?.running ? <Spinner size={13} /> : undefined}
              >
                {deployStatus?.running ? t('正在远程部署…') : t('开始 SSH 部署')}
              </SgButton>
              {deployStatus?.done && (
                <SgButton size="sm" onClick={() => setDeployDialog('task')}>{t('查看部署结果')}</SgButton>
              )}
            </div>
            {deployOffline && <p role="status" className="sg-callout is-warn">{t('暂时无法获取部署状态，正在重试')}</p>}
          </Panel>

          <Panel id="cluster-tailscale-card" className="sg-card order-last lg:order-none p-5 sm:p-6 flex flex-col justify-center gap-3 min-h-[80px]">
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
        <div className="contents lg:flex lg:flex-col lg:gap-5 min-w-0">
          <Panel
            className="sg-card p-5 sm:p-6 space-y-4 min-w-0"
            data-cg-card="cluster-members"
          >
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="flex items-center gap-2.5 flex-wrap">
                  <h2 className="text-base font-bold tracking-tight">{t('集群成员')}</h2>
                  {members.length > 0 && (
                    <div className="sg-node-sum">
                      <span className={`sg-node-count is-live ${onlineCount ? '' : 'is-zero'}`}>
                        {t('在线')} <bdi dir="ltr">{onlineCount}</bdi>
                      </span>
                      {unreachableCount > 0 && (
                        <span className="sg-node-count is-warn">
                          {t('离线')} <bdi dir="ltr">{unreachableCount}</bdi>
                        </span>
                      )}
                    </div>
                  )}
                </div>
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
              <div className="divide-y divide-[var(--sg-border)] border rounded-2xl overflow-hidden" style={{ borderColor: 'var(--sg-border)' }}>
                {members.map(member => {
                  const status = member.status
                  const healthy = status !== 'unreachable'
                  return (
                    <div key={member.origin} className="p-4 space-y-3 hover:bg-[var(--sg-surface-hover)] transition-colors">
                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <div className="space-y-1 min-w-0 flex-[1_1_12rem]">
                          <div className="flex items-center gap-2 flex-wrap">
                            <strong className="break-all text-sm font-bold">
                              {member.node_name || member.origin}
                            </strong>
                            {member.product === 'clashgate' && (
                              <span
                                className="px-2 py-0.5 rounded-md text-[11px] font-semibold border"
                                style={
                                  healthy
                                    ? {
                                        background: 'var(--sg-live-bg)',
                                        borderColor: 'var(--sg-live-border)',
                                        color: 'var(--sg-live)',
                                      }
                                    : {
                                        background: 'var(--sg-warn-bg)',
                                        borderColor: 'var(--sg-warn-border)',
                                        color: 'var(--sg-warn)',
                                      }
                                }
                              >
                                ClashGate
                              </span>
                            )}
                            {!healthy && (
                              <span
                                className="px-2 py-0.5 rounded-md text-[11px] font-semibold border"
                                style={{ background: 'var(--sg-warn-bg)', borderColor: 'var(--sg-warn-border)', color: 'var(--sg-warn)' }}
                              >
                                {t('离线')}
                              </span>
                            )}
                          </div>
                          <p className="text-xs font-mono break-all" dir="ltr" style={{ color: 'var(--sg-text-muted)' }}>
                            {member.origin}
                          </p>
                        </div>
                        <div className="flex flex-wrap items-center gap-2 shrink-0 max-w-full">
                          <SgButton tone="secondary" size="sm" onClick={() => run('open', member.origin)}>
                            {t('打开面板')}
                          </SgButton>
                          <SgButton
                            tone="secondary"
                            size="sm"
                            onClick={() => setConfirm({ action: 'upgrade', target: member.origin, name: member.node_name || member.origin })}
                          >
                            {t('更新')}
                          </SgButton>
                          <SgButton
                            tone="danger"
                            size="sm"
                            onClick={() => setConfirm({ action: member.product ? 'remove' : 'leave', target: member.origin, name: member.node_name || member.origin })}
                          >
                            {t('移除')}
                          </SgButton>
                        </div>
                      </div>
                    </div>
                  )
                })}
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

        </div>
      </div>
    </fieldset>

    <Modal
      open={!!deployDialog}
      title={submitting.current ? t('正在远程部署…') : deployDialog === 'confirm' ? t('确认部署') : deploying
        ? deployStatus?.joining ? t('正在加入集群…') : t('正在远程部署…')
        : deployStatus?.ok ? t('已部署并加入集群') : deployStatus?.panel_url || deployStatus?.error === 'deploy_result_missing'
          ? t('安装完成，尚未加入集群') : t('SSH 部署失败')}
      closeLabel={t('关闭')}
      locked={deploying && !deployOffline}
      onClose={closeDeploy}
    >
      <div className="space-y-4 text-sm">
        <ClusterTarget label={t('部署目标')} address={deployDialog === 'confirm' ? `${sshUser.trim() || 'root'}@${sshHost.trim()} · SSH ${sshPort}` : deployStatus?.host} />
        {submitting.current ? (
          <TaskProgress message={t('正在提交 SSH 部署请求…')} />
        ) : deployDialog === 'confirm' ? (
          <>
            <p>{t('通过 SSH 安装 SingGate，完成后自动加入集群。')}</p>
            <div className="sg-dialog-actions">
              <SgButton disabled={busy} onClick={closeDeploy}>{t('取消')}</SgButton>
              <SgButton disabled={busy || deployOffline} tone="primary" onClick={() => void startSSHDeploy()}>{t('确认部署')}</SgButton>
            </div>
          </>
        ) : deploying ? (
          <TaskProgress elapsed={deployStatus?.elapsed} message={deployOffline
            ? t('暂时无法获取部署状态，正在重试')
            : deployStatus?.joining ? t('安装已完成，正在建立集群连接…') : t('正在通过 SSH 安装服务，首次下载可能需要几分钟。')} />
        ) : deployStatus?.done && (
          <>
            {deployStatus.error && <p className="sg-callout is-warn" role="status">
              {deployStatus.error === 'cert_ports_busy' ? t('80 和 443 端口均已被占用，建议使用 DNS API 模式。')
                : deployStatus.error === 'deploy_join_failed' ? t('请检查面板地址和防火墙，再通过「添加已有面板」重试，无需重新部署。')
                : deployStatus.error === 'deploy_result_missing' ? t('未能读取安装结果。请登录服务器运行 singgate info 查看地址，必要时执行 singgate reset-password。')
                : deployStatus.error}
            </p>}
            {deployStatus.panel_url && (
              <div className="space-y-3">
                <div className="flex items-center gap-2">
                  <a href={deployStatus.panel_url} target="_blank" rel="noopener noreferrer" dir="ltr" className="break-all flex-1 underline">{deployStatus.panel_url}</a>
                  <SgButton onClick={() => void copyDeployment(deployStatus.panel_url!)}>{t('复制地址')}</SgButton>
                </div>
                <div>{t('用户名')} · <strong>admin</strong></div>
                {deployStatus.panel_password ? (
                  <>
                    <div className="flex gap-2 flex-wrap items-center">
                      <code dir="ltr" className="flex-1 break-all">{showPassword ? deployStatus.panel_password : '••••••••••••'}</code>
                      <SgButton onClick={() => setShowPassword(v => !v)}>{showPassword ? t('隐藏密码') : t('显示密码')}</SgButton>
                      <SgButton onClick={() => void copyDeployment(deployStatus.panel_password!)}>{t('复制密码')}</SgButton>
                    </div>
                    <p className="text-xs" style={{ color: 'var(--sg-text-muted)' }}>{t('请保存初始密码。部署结果保留 15 分钟，新部署会覆盖本次结果。')}</p>
                  </>
                ) : <p>{t('如需重置密码，请在目标服务器执行 singgate reset-password。')}</p>}
              </div>
            )}
            {!!deployStatus.pending_mesh && <p className="sg-callout is-warn">{t('部分成员未能互联，恢复在线后请点击「检查」重试。')}</p>}
            {deployStatus.log && (
              <details>
                <summary className="text-xs cursor-pointer">{t('部署日志')}</summary>
                <pre dir="ltr" className="text-xs whitespace-pre-wrap break-all max-h-40 overflow-auto">{deployStatus.log}</pre>
              </details>
            )}
            <div className="sg-dialog-actions">
              <SgButton onClick={closeDeploy}>{t('关闭')}</SgButton>
              {deployStatus.error === 'deploy_join_failed' && (
                <SgButton tone="primary" onClick={() => {
                  setOrigin(deployStatus.panel_url || '')
                  setCode(deployStatus.panel_password || '')
                  setAddMode('existing')
                  closeDeploy()
                }}>{t('添加已有面板')}</SgButton>
              )}
            </div>
          </>
        )}
      </div>
    </Modal>
    <Modal
      open={tsOpen}
      locked={tsBusy}
      title={t('Tailscale 组网配置')}
      maxWidth="max-w-xl"
      closeLabel={t('关闭')}
      onClose={() => {
        if (!tsBusy) setTsOpen(false)
      }}
    >
      {tsBusy ? <TaskProgress message={t('正在应用 Tailscale 组网配置…')} /> : (
      <div className="space-y-4">
        <div className="flex items-center justify-between gap-4">
          <div>
            <div className="text-sm font-semibold">{t('启用 Tailscale 节点')}</div>
            <p className="text-xs text-[var(--sg-text-secondary)]">{t('由 singbox 内置运行，可作为 Exit Node 或启用 Tailscale SSH')}</p>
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
                  onClick={() => setShowTsKeyGuide(true)}
                >
                  {t('如何获取')}
                </SgButton>
              </div>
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
                  placeholder={t('留空使用本机名称（{name}）', { name: savedNodeName || 'SingGate' })}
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
          <SgButton tone="secondary" size="md" onClick={() => setTsOpen(false)}>
            {t('取消')}
          </SgButton>
          <SgButton
            tone="primary"
            size="md"
            disabled={tsBusy || !tsDirty}
            onClick={() => void saveTailscale()}
          >
            {t('保存并应用')}
          </SgButton>
        </div>
      </div>
      )}
    </Modal>

    <Modal
      open={showTsKeyGuide}
      title={t('获取 Tailscale Auth Key 步骤')}
      maxWidth="max-w-md"
      closeLabel={t('关闭')}
      onClose={() => setShowTsKeyGuide(false)}
    >
      <div className="space-y-4">
        <ol className="list-decimal pl-5 space-y-2 text-sm leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
          <li>{t('登录 Tailscale 后台（login.tailscale.com），进入「Settings → Keys（密钥）」。')}</li>
          <li>{t('在 Auth keys 区域点击「Generate auth key」，按需勾选 Reusable（可复用）或设置有效期后生成。')}</li>
          <li>{t('复制 tskey-auth-... 开头的密钥粘贴到 Auth Key 输入框；若使用自建 Headscale，请填写控制服务器地址并粘贴对应的 Pre-Auth Key。')}</li>
          <li>{t('若启用了 Exit Node 或广播子网路由，设备首次上线后需在 Tailscale 后台对应机器的「Edit route settings」中批准放行。')}</li>
        </ol>
        <div className="flex justify-end pt-1">
          <SgButton tone="primary" size="md" onClick={() => setShowTsKeyGuide(false)}>
            {t('关闭')}
          </SgButton>
        </div>
      </div>
    </Modal>
    <Modal
      open={!!operation}
      locked={!!task}
      title={actionTitle}
      closeLabel={t('关闭')}
      onClose={() => setConfirm(undefined)}
    >
      {operation && (
        <div className="space-y-4">
          {operation.target && <ClusterTarget label={operation.name || operation.target} address={operation.target} />}
          {task ? <TaskProgress message={progressMessage} /> : (
            <>
              <p className="text-sm leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
                {action === 'add' ? t('两台面板将建立双向连接，并同步集群成员。')
                  : action === 'leave-all' ? t('退出集群并断开本机与所有成员的互联？')
                  : action === 'upgrade' ? t('确认远程升级此成员的面板与内核？')
                  : t('确认从整个集群移除此成员？')}
              </p>
              {destructive && <p className="sg-callout is-warn text-xs">{t('关联的本地导入节点也会一并移除。')}</p>}
              <div className="sg-dialog-actions">
                <SgButton onClick={() => setConfirm(undefined)}>{t('取消')}</SgButton>
                <SgButton tone={destructive ? 'danger' : 'primary'} disabled={busy}
                  onClick={() => void run(operation.action, operation.target)}>
                  {action === 'add' ? t('确认添加') : action === 'upgrade' ? t('确认升级')
                    : action === 'leave-all' ? t('退出集群') : t('移除成员')}
                </SgButton>
              </div>
            </>
          )}
        </div>
      )}
    </Modal>
    <TaskDialog title={t('本机名称')} closeLabel={t('关闭')} message={nameBusy ? t('正在保存本机名称…') : ''} />
    </>
  )
}
