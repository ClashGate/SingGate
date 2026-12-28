import { Panel } from '../components/GlassPanel'
import { useEffect, useEffectEvent, useRef, useState } from 'react'
import {
  Shield,
  ChevronDown,
  ChevronUp,
  CircleHelp,
  ExternalLink,
  Eye,
  EyeOff,
  RefreshCw,
} from 'lucide-react'
import { ApiError, fetchCertTask, postApi } from '../lib/api'
import type { CertMode, CertTaskStatus, ClientState, ManualCandidate, ManualChoices } from '../lib/types'
import type { ConfirmState } from '../components/ConfirmDialog'
import { SgButton, SgInput, SgLinkButton, SgSelect } from '../components/AdaptiveControls'
import { Modal, TaskDialog } from '../components/Modal'
import { Spinner } from '../components/Spinner'

interface CertsPageProps {
  state: ClientState
  csrf?: string
  t: (k: string, params?: Record<string, string | number>) => string
  tCode: (code: string, params?: Record<string, string | number>) => string
  onStateUpdated: (next: ClientState) => void
  onShowToast: (msg: string, ok?: boolean, detail?: string) => void
  onOpenConfirm: (cfg: ConfirmState) => void
  onUnauthorized: () => void
}

const MODES: CertMode[] = ['ip', 'port', 'dns', 'cf-origin', 'manual']

// Use the same canonical host in the review step and the mutation.
function certificateHost(raw: string): string {
  const host = raw.trim().toLowerCase().replace(/\.$/, '')
  if (host.includes(':')) {
    const ip = host.replace(/^\[(.*)\]$/, '$1')
    if (!/^[a-f0-9:.]+$/.test(ip)) return ''
    try {
      return new URL(`https://[${ip}]/`).hostname.slice(1, -1)
    } catch {
      return ''
    }
  }
  if (/^[0-9.]+$/.test(host)) {
    const parts = host.split('.')
    return parts.length === 4 && parts.every(part => /^(0|[1-9]\d{0,2})$/.test(part) && Number(part) < 256) ? host : ''
  }
  const labels = host.replace(/^\*\./, '').split('.')
  const last = labels[labels.length - 1]
  return host.length <= 253 && labels.length > 1 && last.length >= 2 && !/^\d+$/.test(last) &&
    labels.every(label => /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(label)) ? host : ''
}

function supportsHost(mode: CertMode, host: string, isIP: boolean) {
  if (mode === 'manual') return true
  if (isIP) return mode === 'ip'
  return mode === 'dns' || mode === 'cf-origin' || (mode === 'port' && !host.startsWith('*.'))
}

export function CertsPage({
  state,
  csrf,
  t,
  tCode,
  onStateUpdated,
  onShowToast,
  onOpenConfirm,
  onUnauthorized,
}: CertsPageProps) {
  const { cert, settings, cert_failure: failure, renewal_failure: renewal } = state
  const days = cert.days_left
  const isExpiring = cert.present && days !== null && days < cert.warn_days
  const isMissing = !cert.present || !cert.valid
  const currentHostIsIP = cert.is_ip
  const currentTarget = (settings.domain || settings.server_ip || '').trim()

  const [preferredMode, setPreferredMode] = useState<CertMode>(settings.cert_mode)
  const [cfToken, setCfToken] = useState('')
  const [cfTokenDirty, setCfTokenDirty] = useState(false)
  const [showCfToken, setShowCfToken] = useState(false)
  const [busy, setBusy] = useState(false)
  const [newDomain, setNewDomain] = useState('')
  const dirOf = (p?: string) => {
    const s = String(p || '').trim()
    const i = s.lastIndexOf('/')
    return i > 0 ? s.slice(0, i) : ''
  }
  const [sourceDir, setSourceDir] = useState(dirOf(settings.manual_source?.cert))
  const [manualPreview, setManualPreview] = useState<(ManualChoices & { fingerprint: string })>()
  const [manualSource, setManualSource] = useState<{ cert: string; key: string }>()
  const [manualSameSource, setManualSameSource] = useState(false)
  const [manualCandidates, setManualCandidates] = useState<ManualCandidate[]>()
  const [manualDomainConfirm, setManualDomainConfirm] = useState(false)
  const [manualError, setManualError] = useState('')
  const [reading, setReading] = useState(false)
  const resetPreview = () => {
    setManualPreview(undefined)
    setManualSource(undefined)
    setManualSameSource(false)
    setManualCandidates(undefined)
    setManualDomainConfirm(false)
    setManualError('')
    setNewDomain('')
  }
  const [syncNotice, setSyncNotice] = useState('')
  const [newPanelUrl, setNewPanelUrl] = useState('')

  const [taskRunning, setTaskRunning] = useState(false)
  const [taskAction, setTaskAction] = useState('')
  const [renewResult, setRenewResult] = useState('')
  const [showProgress, setShowProgress] = useState(false)
  const [taskElapsed, setTaskElapsed] = useState(0)
  const [failDetailOpen, setFailDetailOpen] = useState(false)
  const [guideOpen, setGuideOpen] = useState(false)
  const [guideMode, setGuideMode] = useState<CertMode>(settings.cert_mode)
  const [checkNeeded, setCheckNeeded] = useState(false)
  const submission = useRef(0)

  useEffect(() => {
    setNewDomain('')
    setManualPreview(undefined)
    setPreferredMode(settings.cert_mode)
    setSourceDir(dirOf(settings.manual_source?.cert))
    setCfToken('')
    setCfTokenDirty(false)
  }, [settings.cert_mode, settings.domain, settings.has_cf_token, settings.manual_source?.cert])

  const startPolling = (action: string, elapsed = 0) => {
    setCheckNeeded(false)
    setTaskRunning(true)
    setBusy(true)
    setTaskAction(action)
    setTaskElapsed(elapsed)
  }

  const pausePolling = () => {
    setTaskRunning(false)
    setBusy(false)
    setShowProgress(false)
    setCheckNeeded(true)
  }

  // Parent state refreshes recreate callbacks. Only a task transition should
  // tear down the polling loop, especially while a final response is in flight.
  const receiveTask = useEffectEvent((snap: CertTaskStatus) => {
    setTaskElapsed(snap.elapsed || 0)
    if (snap.action === 'domain' && snap.params?.total) {
      const done = Number(snap.params.synced || 0), total = Number(snap.params.total)
      setSyncNotice(snap.running ? t('正在同步集群成员 {done}/{total}', { done, total })
        : done < total ? t('集群已同步 {done}/{total}，未确认的成员将自动重试。', { done, total }) : '')
      if (snap.params.url) setNewPanelUrl(String(snap.params.url))
    }
    if (snap.running) {
      if (snap.action) setTaskAction(snap.action)
      if (snap.action?.endsWith('renew') && snap.elapsed >= 120) setShowProgress(false)
      return
    }
    setTaskRunning(false)
    setBusy(false)
    setShowProgress(false)
    if (!snap.done) {
      onShowToast(t('未找到证书任务，请刷新页面核对证书状态。'), false)
      return
    }
    if (snap.state) onStateUpdated(snap.state)
    if (snap.ok && snap.state?.settings.cert_mode === 'manual') {
      resetPreview()
    }
    const msg = snap.code ? tCode(snap.code, snap.params) : snap.ok ? t('操作成功') : t('操作失败')
    if (snap.action === 'renew' && !snap.ok) {
      setRenewResult(msg)
      return
    }
    if (snap.action === 'auto-renew') return
    onShowToast(msg, snap.ok, snap.ok ? '' : snap.detail || '')
    if (snap.ok && snap.action === 'domain' && snap.params?.url) {
      setNewPanelUrl(String(snap.params.url))
      setNewDomain('')
    }
  })
  const expireSession = useEffectEvent(onUnauthorized)

  useEffect(() => {
    let alive = true
    let failures = 0
    let timer: number | undefined
    const started = Date.now()
    const tick = async () => {
      try {
        const snap = await fetchCertTask()
        if (!alive) return
        if (snap.running && snap.action?.endsWith('renew') && Date.now() - started >= 180000) {
          pausePolling()
          return
        }
        failures = 0
        receiveTask(snap)
        if (!snap.running) return
      } catch (err) {
        if (!alive) return
        if (err instanceof ApiError && err.status === 401) {
          expireSession()
          return
        }
        if (++failures >= 3) {
          pausePolling()
          return
        }
      }
      timer = window.setTimeout(tick, 2000)
    }
    if (taskRunning) timer = window.setTimeout(tick, 2000)
    return () => {
      alive = false
      window.clearTimeout(timer)
    }
  }, [taskRunning])

  useEffect(() => {
    let alive = true
    const before = submission.current
    void fetchCertTask().then(snap => {
      if (alive && submission.current === before && snap.running) startPolling(snap.action, snap.elapsed)
    }).catch(() => { /* A page load does not submit a task. */ })
    return () => { alive = false }
  }, [])

  const modeName = (mode: CertMode) => {
    if (mode === 'ip') return t('IP 证书')
    if (mode === 'port') return t('端口模式')
    if (mode === 'dns') return t('Cloudflare DNS')
    if (mode === 'cf-origin') return t('Cloudflare Origin CA')
    return t('手动证书')
  }

  const modeLabel =
    settings.cert_mode === 'ip'
      ? t('IP 证书')
      : settings.cert_mode === 'dns'
        ? t('Cloudflare DNS（DNS-01）')
        : settings.cert_mode === 'cf-origin'
          ? t('Cloudflare Origin CA（15 年）')
          : settings.cert_mode === 'manual'
            ? t('手动证书')
            : t('端口模式')

  const domainDisplay = currentTarget
    ? `https://${currentTarget.includes(':') && !currentTarget.startsWith('[') ? `[${currentTarget}]` : currentTarget}`
    : '—'
  const statusText = isMissing ? t('未检测到证书') : renewal ? (renewal.manual && !renewal.attempts ? t('手动续期失败') : t('自动续期失败')) : isExpiring ? t('即将过期') : t('有效')

  const publicIP = (settings.server_ip || state.host_info?.ipv4 || state.host_info?.ipv6 || '').trim()
  const canonicalCurrent = certificateHost(currentTarget)
  const selectedMode = preferredMode
  const usesCFToken = selectedMode === 'dns' || selectedMode === 'cf-origin'

  const manual = selectedMode === 'manual'
  const ready = !!sourceDir.trim()
  const manualPayload = async () => ({ dir: sourceDir.trim() })
  const inspectManual = async (pickedSource?: { cert: string; key: string }) => {
    setReading(true)
    resetPreview()
    try {
      const payload = pickedSource ? { source: pickedSource } : await manualPayload()
      const res = await postApi('/api/cert/manual', payload, csrf, 15000)
      if (!res.ok) {
        setManualError(tCode(res.code || 'cert_manual_invalid'))
        return
      }
      if (res.need_pick && res.candidates && res.candidates.length > 0) {
        setManualCandidates(res.candidates)
        return
      }
      if (!res.choices || !res.fingerprint) {
        setManualError(tCode(res.code || 'cert_manual_invalid'))
        return
      }
      setManualPreview({ ...res.choices, fingerprint: res.fingerprint })
      setManualSource(res.source ?? pickedSource)
      setManualSameSource(!!res.same_source)
      setNewDomain(res.choices.host || res.choices.hosts?.[0] || '')
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) onUnauthorized()
      else setManualError(t('读取失败，请检查文件和网络连接。'))
    } finally {
      setReading(false)
    }
  }
  const rawDomain = newDomain.trim()
  const parsedInput = rawDomain ? certificateHost(rawDomain) : ''
  const inputInvalid = rawDomain !== '' && !parsedInput

  // Blank address keeps the current host when compatible, or auto-uses the server's public IP for IP certs.
  const currentCompatible = !!canonicalCurrent && supportsHost(selectedMode, canonicalCurrent, currentHostIsIP)
  const autoPulledIP = rawDomain === '' && selectedMode === 'ip' && !currentHostIsIP && !!publicIP
  const resolvedHost = manual ? parsedInput : rawDomain !== ''
    ? parsedInput
    : selectedMode === 'ip'
      ? (currentHostIsIP ? canonicalCurrent : certificateHost(publicIP))
      : currentCompatible
        ? canonicalCurrent
        : ''
  const resolvedIsIP = !!resolvedHost && (resolvedHost.includes(':') || /^[0-9.]+$/.test(resolvedHost))
  const hostIncompatible = !!resolvedHost && !supportsHost(selectedMode, resolvedHost, resolvedIsIP)
  const sameHost = !!resolvedHost && resolvedHost === canonicalCurrent
  const changingHost = !!resolvedHost && !hostIncompatible && !sameHost
  const missingRequiredHost = rawDomain === '' && !resolvedHost

  const pendingBlocksChange = state.pending_count > 0
  const isTokenOnlyUpdate = !changingHost && usesCFToken && selectedMode === settings.cert_mode &&
    cfTokenDirty && cfToken.trim() !== ''
  const requiresToken = usesCFToken && !settings.has_cf_token && !cfToken.trim()
  const hasEffectiveChange = changingHost || isTokenOnlyUpdate || selectedMode !== settings.cert_mode || selectedMode === 'manual'
  const manualUnchanged = manual && manualSameSource && !changingHost
  const canSubmit = (!manual || (!!manualPreview && !!parsedInput && !parsedInput.includes('*') && !manualUnchanged)) && !checkNeeded && !taskRunning && !busy && !inputInvalid && !hostIncompatible && !missingRequiredHost &&
    !requiresToken && hasEffectiveChange && !(changingHost && pendingBlocksChange)

  const hostFieldError = inputInvalid
    ? tCode('cert_domain_invalid')
    : hostIncompatible
      ? selectedMode === 'ip'
        ? t('IP 证书模式仅支持公网 IPv4 / IPv6 地址，留空将自动使用本机公网 IP。')
        : selectedMode === 'port' && resolvedHost.startsWith('*.')
          ? t('端口模式不支持泛域名 *.xxx，请改用 Cloudflare DNS、Cloudflare Origin CA 或手动证书。')
          : t('{mode} 模式仅支持域名，不支持 IP 地址。', { mode: modeName(selectedMode) })
      : ''

  const hostFieldHint = !hostFieldError
    ? rawDomain !== '' && sameHost
      ? t('与当前地址一致，将保留当前地址与节点（留空效果相同）。')
      : autoPulledIP
        ? t('留空将自动拉取本机公网 IP：{ip}（如需指定其他 IP 可手动输入）', { ip: publicIP })
        : missingRequiredHost
          ? selectedMode === 'ip'
            ? t('未自动检测到本机公网 IP，请手动输入公网 IP。')
            : t('当前地址不支持 {mode}，请输入目标域名。', { mode: modeName(selectedMode) })
          : ''
    : ''

  const hostPlaceholder = selectedMode === 'ip'
    ? currentHostIsIP && currentTarget
      ? t('留空保留当前地址（{host}）', { host: currentTarget })
      : publicIP
        ? t('留空自动使用本机公网 IP（{ip}）', { ip: publicIP })
        : '203.0.113.10'
    : currentCompatible && currentTarget
      ? t('留空保留当前地址（{host}）', { host: currentTarget })
      : 'node.example.com'

  const executeSubmit = async () => {
    submission.current++
    setTaskAction('')
    setShowProgress(true)
    setBusy(true)
    setNewPanelUrl('')
    setSyncNotice('')
    try {
      if (isTokenOnlyUpdate) {
        const res = await postApi('/api/cert/token', { cf_token: cfToken.trim() }, csrf)
        if (res.state) onStateUpdated(res.state)
        onShowToast(tCode(res.code || (res.ok ? 'ok' : 'internal_error'), res.params), res.ok, res.detail || '')
        setBusy(false)
        return
      }
      const res = manual
        ? await postApi('/api/cert/manual', { ...(manualSource ? { source: manualSource } : await manualPayload()), domain: resolvedHost, fingerprint: manualPreview?.fingerprint }, csrf, 15000)
        : changingHost
        ? await postApi(
            '/api/cert/domain',
            {
              mode: selectedMode,
              domain: resolvedHost,
              cf_token: usesCFToken ? cfToken.trim() : '',
            },
            csrf
          )
        : await postApi(
            '/api/cert/mode',
            { mode: selectedMode, cf_token: usesCFToken ? cfToken.trim() : '' },
            csrf
          )
      if (manual && !res.ok) {
        if (res.code === 'manual_changed') resetPreview()
        setManualError(tCode(res.code || 'cert_manual_invalid', res.params))
        setBusy(false)
        return
      }
      if (res.ok && res.running) {
        startPolling(changingHost ? 'domain' : 'mode')
        return
      }
      if (res.state) onStateUpdated(res.state)
      onShowToast(tCode(res.code || (res.ok ? 'ok' : 'internal_error'), res.params), res.ok, res.detail || '')
      setBusy(false)
    } catch (err) {
      setBusy(false)
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized()
        return
      }
      onShowToast(t('网络请求失败，请检查面板连接状态'), false)
    }
  }

  const requestRenewal = async () => {
    submission.current++
    setBusy(true)
    setShowProgress(true)
    setTaskAction('renew')
    try {
      const res = await postApi('/api/cert/renew', {}, csrf, 15000)
      if (res.ok && res.running) {
        startPolling('renew')
        return
      }
      if (res.state) onStateUpdated(res.state)
      setRenewResult(tCode(res.code || 'internal_error'))
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) onUnauthorized()
      else pausePolling()
    }
    setBusy(false)
  }

  const clusterNotice = changingHost && (state.cluster_member_count ?? 0) > 0
    ? t('换址后自动通知集群成员。离线成员将在恢复连接后同步。')
    : ''

  const panelURL = (host: string) => {
    const name = host.replace(/^\*\./, '').replace(/^\[|\]$/g, '')
    if (!name) return ''
    return 'https://' + (name.includes(':') ? '[' + name + ']' : name) + ':' + settings.panel_port
  }

  const confirmManualSelection = () => {
    if (!canSubmit) return
    if (changingHost) {
      setManualDomainConfirm(true)
      return
    }
    setManualPreview(undefined)
    void executeSubmit()
  }

  const handleSubmit = () => {
    if (!canSubmit) return
    if (manual) {
      confirmManualSelection()
      return
    }
    const cfSummary = usesCFToken
      ? cfToken.trim()
        ? t('使用新填写的 Cloudflare 凭证')
        : t('复用已保存的 Cloudflare 凭证')
      : ''

    if (changingHost) {
      const targetDisplay = autoPulledIP
        ? t('{host}（自动使用本机公网 IP）', { host: panelURL(resolvedHost) })
        : panelURL(resolvedHost)
      const message = usesCFToken
        ? t(
            '模式：{oldMode} → {newMode}；地址：{current} → {target}；凭证：{cred}。签发成功后保留节点、密码和订阅令牌。请在客户端更新订阅地址。',
            {
              oldMode: modeName(settings.cert_mode),
              newMode: modeName(selectedMode),
              current: panelURL(currentTarget),
              target: targetDisplay,
              cred: cfSummary,
            }
          )
        : t(
            '模式：{oldMode} → {newMode}；地址：{current} → {target}。签发成功后保留节点、密码和订阅令牌。请在客户端更新订阅地址。',
            {
              oldMode: modeName(settings.cert_mode),
              newMode: modeName(selectedMode),
              current: panelURL(currentTarget),
              target: targetDisplay,
            }
          )
      onOpenConfirm({
        open: true,
        title: t('确认切换信息'),
        message: clusterNotice ? message + ' ' + clusterNotice : message,
        confirmText: t('确认并校验切换'),
        tone: 'warn',
        onConfirm: () => {
          void executeSubmit()
        },
      })
      return
    }

    if (isTokenOnlyUpdate) {
      onOpenConfirm({
        open: true,
        title: t('确认切换信息'),
        message: t(
          '模式保持 {mode}，地址保留 {host}。确认后将先校验新填写的 Cloudflare 凭证并保存用于后续自动续期，不重新签发证书，现有节点与订阅不变。',
          { mode: modeName(selectedMode), host: panelURL(currentTarget) }
        ),
        confirmText: t('确认并校验更新'),
        tone: 'default',
        onConfirm: () => {
          void executeSubmit()
        },
      })
      return
    }

    const message = usesCFToken
        ? t(
            '模式：{oldMode} → {newMode}；地址保留 {host}；凭证：{cred}。确认后将先校验信息并签发证书，保留现有节点与订阅链接。',
            {
              oldMode: modeName(settings.cert_mode),
              newMode: modeName(selectedMode),
              host: panelURL(currentTarget),
              cred: cfSummary,
            }
          )
        : t(
            '模式：{oldMode} → {newMode}；地址保留 {host}。确认后将先校验信息并签发证书，保留现有节点与订阅链接。',
            {
              oldMode: modeName(settings.cert_mode),
              newMode: modeName(selectedMode),
              host: panelURL(currentTarget),
            }
          )

    onOpenConfirm({
      open: true,
      title: t('确认切换信息'),
      message,
      confirmText: t('确认并校验切换'),
      tone: 'default',
      onConfirm: () => {
        void executeSubmit()
      },
    })
  }

  const failureTimeText = failure?.at ? new Date(failure.at * 1000).toLocaleString() : ''
  const guideTarget = changingHost ? resolvedHost : currentTarget
  const ipGuideTarget = guideTarget || publicIP || t('本机公网 IP')
  const domainGuideTarget = guideTarget || t('你的域名')

  return (
    <div id="certs-panel" className="space-y-6">
      <Panel id="cert-status-card" aria-label={t('HTTPS 证书管理')} className="sg-card p-5 sm:p-6 space-y-4">
        <div className="flex items-center gap-3">
          <span className="hidden sm:grid size-11 shrink-0 place-items-center rounded-2xl bg-[var(--sg-accent-soft)] text-[var(--sg-accent-text)]">
            <Shield size={23} aria-hidden="true" />
          </span>
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2 flex-wrap">
              <h2 className="text-xs font-medium text-[var(--sg-text-secondary)]">
                {t('域名')}
              </h2>
              <span className={isMissing ? 'sg-pill' : renewal || isExpiring ? 'sg-pill is-warn' : 'sg-pill is-live'}>
                {statusText}
              </span>
            </div>
            <div dir="ltr" className="mt-1 text-lg sm:text-xl font-semibold tabular-nums break-all text-start">
              {domainDisplay}
            </div>
          </div>
        </div>
        {isMissing && (
          <div className="sg-callout is-warn">
            {t('当前未检测到有效证书。请在下方选择证书模式并完成配置。')}
          </div>
        )}

        {checkNeeded && (
          <div role="alert" className="sg-callout is-warn flex items-center justify-between gap-3 flex-wrap">
            <span className="flex-1">{t('无法确认任务结果。请检查网络和 HTTPS 地址，恢复连接后查询进度，无需重复申请。')}</span>
            <SgButton onClick={() => startPolling(taskAction)}>{t('查询进度')}</SgButton>
          </div>
        )}
        {taskRunning && taskAction.endsWith('renew') && taskElapsed >= 120 && (
          <div role="status" className="sg-callout is-warn">{t('服务器仍在处理续期，已转到后台。可以离开此页，无需重复申请。')}</div>
        )}
        {cert.renewal_due && (
          <div role={renewal ? 'alert' : 'status'} className={`sg-callout ${renewal ? 'is-danger' : 'is-warn'} flex items-center justify-between flex-wrap gap-3`}>
            <div className="space-y-1 flex-1 min-w-0">
              <div className="font-semibold">{renewal
                ? renewal.manual && !renewal.attempts ? t('手动续期失败') : t('HTTPS 证书自动续期失败')
                : t('已进入自动续期窗口')}</div>
              {renewal && <>
                <div>{renewal.manual && renewal.attempts > 0 && t('手动续期失败')} {tCode(renewal.code)}</div>
                <div className="text-xs opacity-80 tabular-nums">
                  {new Date(renewal.at * 1000).toLocaleString()} · {renewal.attempts >= 3 ? t('已自动尝试 3 次，自动续期已停止') : t('自动尝试 {n}/3 次', { n: renewal.attempts })}
                </div>
              </>}
            </div>
            <SgButton disabled={checkNeeded || busy || taskRunning} icon={<RefreshCw size={14} />}
              onClick={() => onOpenConfirm({
                open: true, title: t('手动续期'), confirmText: t('申请续期'), tone: 'warn',
                message: t('为 {host} 申请新证书，验证成功后自动替换当前证书。', { host: panelURL(currentTarget) }),
                onConfirm: () => void requestRenewal(),
              })}>
              {taskRunning && taskAction.endsWith('renew') ? t('正在续期…') : t('手动续期')}
            </SgButton>
          </div>
        )}

        {failure && (settings.cert_mode !== 'manual' || failure.mode === 'manual') && (
          <div role="alert" className="sg-callout is-danger space-y-2">
            <div className="flex items-start justify-between gap-3 flex-wrap">
              <div className="space-y-1 min-w-0">
                <div className="font-semibold">
                  {failure.mode === 'manual' ? t('手动证书同步失败，已保留原证书。') : t('上次证书签发失败（累计 {n} 次）', { n: failure.fails })}
                </div>
                <div>{tCode(failure.code)}</div>
                {failureTimeText && <div className="font-mono tabular-nums opacity-75">{failureTimeText}</div>}
              </div>
              {failure.detail && (
                <SgButton
                  tone="secondary"
                  size="sm"
                  onClick={() => setFailDetailOpen((value) => !value)}
                  className="shrink-0"
                  icon={failDetailOpen ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
                >
                  {failDetailOpen ? t('收起') : t('详情')}
                </SgButton>
              )}
            </div>
            {failDetailOpen && failure.detail && (
              <pre
                dir="ltr"
                className="p-3 rounded-xl text-[11px] font-mono overflow-x-auto whitespace-pre-wrap break-all border"
                style={{
                  background: 'var(--sg-surface)',
                  borderColor: 'var(--sg-danger-border)',
                  color: 'var(--sg-text-secondary)',
                }}
              >
                {failure.detail}
              </pre>
            )}
          </div>
        )}

        {syncNotice && <div role="status" className="sg-callout">{syncNotice}</div>}
        {newPanelUrl && (
          <div
            className="rounded-xl border p-3.5 flex items-center justify-between gap-3 flex-wrap text-xs"
            style={{ background: 'var(--sg-live-bg)', borderColor: 'var(--sg-live-border)' }}
          >
            <div className="space-y-0.5 min-w-0">
              <div className="font-semibold" style={{ color: 'var(--sg-live)' }}>
                {t('新证书已生效，请使用新地址访问面板')}
              </div>
              <div dir="ltr" className="font-mono break-all" style={{ color: 'var(--sg-text)' }}>
                {newPanelUrl}
              </div>
            </div>
            <SgLinkButton
              href={newPanelUrl}
              target="_blank"
              rel="noopener noreferrer"
              tone="primary"
              size="sm"
              className="shrink-0"
              icon={<ExternalLink size={13} />}
              iconPosition="end"
            >
              {t('打开新面板地址')}
            </SgLinkButton>
          </div>
        )}

        <dl className="grid grid-cols-2 lg:grid-cols-4 gap-4 border-t border-[var(--sg-border)] pt-4">
          {[
            { label: t('当前模式'), value: cert.acme_port ? `${modeLabel} · TCP ${cert.acme_port}` : modeLabel },
            { label: t('颁发者'), value: cert.issuer || '—' },
            { label: t('过期时间'), value: cert.expires || '—' },
            { label: t('剩余天数'), value: days === 0 && cert.valid ? t('不足 1 天') : days !== null ? t('{n} 天', { n: days }) : '—', warn: isExpiring },
          ].map(({ label, value, warn }) => (
            <div key={label} className="min-w-0">
              <dt className="text-xs text-[var(--sg-text-secondary)]">{label}</dt>
              <dd className="mt-1 text-sm font-semibold tabular-nums wrap-anywhere"
                style={{ color: warn ? 'var(--sg-warn)' : 'var(--sg-text)' }}>
                {value}
              </dd>
            </div>
          ))}
        </dl>
      </Panel>

      <div className="grid grid-cols-1 lg:grid-cols-2 items-start gap-5">
        <Panel id="cert-dns-form-card" aria-labelledby="cert-form-heading"
          className="sg-card p-5 sm:p-6 flex flex-col gap-4 min-w-0 scroll-mt-40 outline-none">
          <div className="min-w-0">
            <h3 id="cert-form-heading" className="text-base font-bold tracking-tight">
              {t('切换模式域名')}
            </h3>
            <p className="text-[13px] leading-relaxed mt-1 wrap-anywhere" style={{ color: 'var(--sg-text-secondary)' }}>
              {changingHost
                ? t('原地址：{host}（更换地址将保留现有节点、密码与订阅令牌）', { host: panelURL(currentTarget) })
                : t('留空则保留当前地址；仅切换模式不影响现有节点与订阅。')}
            </p>
          </div>

          <div className="flex items-end gap-2.5">
            <SgSelect
              id="cert-mode-select"
              name="cert_mode"
              label={t('证书方式')}
              value={selectedMode}
              disabled={busy || taskRunning || reading}
              onValueChange={(value) => { resetPreview(); setPreferredMode(value as CertMode) }}
              className="min-w-0 flex-1"
              options={MODES.map((mode) => ({
                value: mode,
                label: `${modeName(mode)}${mode === settings.cert_mode ? ` · ${t('当前')}` : ''}`,
              }))}
            />
            <SgButton
              tone="secondary"
              size="md"
              className="shrink-0 whitespace-nowrap"
              icon={<CircleHelp size={14} />}
              onClick={() => {
                setGuideMode(selectedMode)
                setGuideOpen(true)
              }}
            >
              {selectedMode === 'ip'
                ? t('IP 证书指引')
                : selectedMode === 'port'
                  ? t('端口模式指引')
                  : selectedMode === 'dns'
                    ? t('DNS 指引')
                    : selectedMode === 'cf-origin'
                      ? t('Origin CA 指引')
                      : t('手动证书指引')}
            </SgButton>
          </div>

          {manual ? (
            <fieldset disabled={busy || taskRunning || reading} className="min-w-0 space-y-3 text-xs">
              <label className="block space-y-1">{t('证书目录')}
                <SgInput dir="ltr" value={sourceDir} onChange={e => { resetPreview(); setSourceDir(e.target.value) }}
                  placeholder="/etc/letsencrypt/live/example.com" className="w-full" spellCheck={false} />
              </label>
              {manualError && <div role="alert" className="sg-callout is-danger">{manualError}</div>}
            </fieldset>
          ) : (
          <div className="space-y-2">
            <label htmlFor="cert-new-host" className="block text-xs font-semibold" style={{ color: 'var(--sg-text-secondary)' }}>
              {t('目标域名或公网 IP')}
            </label>
            <SgInput id="cert-new-host" dir="ltr" type="text" value={newDomain}
              onChange={(event) => setNewDomain(event.target.value)}
              disabled={busy || taskRunning}
              placeholder={hostPlaceholder}
              className="w-full" inputClassName="font-mono" spellCheck={false}
              aria-invalid={!!hostFieldError} />
            {hostFieldError && (
              <p role="alert" className="text-xs" style={{ color: 'var(--sg-danger)' }}>
                {hostFieldError}
              </p>
            )}
            {hostFieldHint && (
              <p role="status" className="text-xs" style={{ color: 'var(--sg-text-muted)' }}>
                {hostFieldHint}
              </p>
            )}
          </div>

          )}

          {usesCFToken && (
            <div className="space-y-1.5">
              <label
                htmlFor="cert-cf-token"
                className="block text-xs font-medium"
                style={{ color: 'var(--sg-text-secondary)' }}
              >
                {selectedMode === 'cf-origin' ? t('Cloudflare Origin CA Key / API Token') : t('Cloudflare API Token')}
              </label>
              <div dir="ltr">
                <SgInput
                  id="cert-cf-token"
                  type={showCfToken ? 'text' : 'password'}
                  value={cfToken}
                  onChange={(event) => {
                    setCfToken(event.target.value)
                    setCfTokenDirty(true)
                  }}
                  disabled={busy || taskRunning}
                  placeholder={
                    settings.has_cf_token
                      ? t('留空复用已保存的 Token')
                      : selectedMode === 'cf-origin'
                        ? t('输入 v1.0-... Origin CA Key 或 API Token')
                        : t('输入具有 Zone DNS Edit 权限的 API Token')
                  }
                  className="w-full"
                  inputClassName="font-mono"
                  end={
                    <button
                      type="button"
                      onClick={() => setShowCfToken((value) => !value)}
                      aria-label={showCfToken ? t('隐藏密码') : t('显示密码')}
                      className="flex size-8 items-center justify-center rounded-full"
                    >
                      {showCfToken ? <EyeOff size={15} /> : <Eye size={15} />}
                    </button>
                  }
                />
              </div>
              {isTokenOnlyUpdate && (
                <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                  {t('仅修改 Cloudflare 凭证不会重新签发证书，仅更新后续自动续期所用凭证。')}
                </p>
              )}
            </div>
          )}

          {!manual && changingHost && (
            <div className="sg-callout is-warn" role="status">
              {pendingBlocksChange
                ? t('请先应用或丢弃草稿，再更换服务器地址。')
                : t('节点、密码和订阅令牌保持不变。换址后请在客户端更新订阅地址。')}
            </div>
          )}

          {!manual && clusterNotice && !pendingBlocksChange && (
            <p className="text-xs leading-relaxed">{clusterNotice}</p>
          )}
          {taskRunning && !taskAction.endsWith('renew') && !showProgress && (
            <p className="text-xs tabular-nums" style={{ color: 'var(--sg-text-muted)' }}>
              {manual ? t('正在校验证书并应用配置…') : taskAction === 'domain'
                ? t('正在为新目标签发证书（若失败将自动回滚）… 已耗时 {s} 秒', { s: taskElapsed })
                : t('正在签发并验证证书… 已耗时 {s} 秒', { s: taskElapsed })}
            </p>
          )}

          <div className="mt-auto">
            <SgButton
              tone="primary"
              size="md"
              className="w-full"
              disabled={manual ? !ready || reading || busy || checkNeeded : !canSubmit}
              onClick={manual ? () => void inspectManual() : handleSubmit}
              icon={busy || reading || taskRunning ? <Spinner size={14} /> : <RefreshCw size={14} />}
            >
              {reading ? t('正在识别证书…') : busy || taskRunning ? t('处理中…') : manual ? t('识别证书') : t('校验切换信息')}
            </SgButton>
          </div>
        </Panel>

      </div>

      <Modal open={!!renewResult} title={t('手动续期失败')} closeLabel={t('关闭')} onClose={() => setRenewResult('')} maxWidth="max-w-md">
        <div className="space-y-4">
          <div className="sg-callout is-danger">{renewResult}</div>
          <div className="flex justify-end">
            <SgButton tone="secondary" size="sm" onClick={() => setRenewResult('')}>{t('关闭')}</SgButton>
          </div>
        </div>
      </Modal>
      <TaskDialog title={t('HTTPS 证书管理')} closeLabel={t('关闭')}
        elapsed={taskRunning ? taskElapsed : 0}
        onDismiss={taskRunning ? () => setShowProgress(false) : undefined}
        message={!busy || !showProgress ? '' : taskAction.endsWith('renew') ? t('正在申请并验证新证书，请稍候…') : !taskRunning ? t('正在提交证书设置…')
          : manual ? syncNotice || t('正在校验证书并应用配置…') : taskAction === 'domain' ? syncNotice || t('正在为新地址签发证书，失败时将自动回滚…') : t('正在签发并验证证书…')} />
      <Modal
        open={guideOpen}
        title={
          guideMode === 'manual'
            ? t('如何使用自己的证书')
            : guideMode === 'ip'
              ? t('IP 证书需要准备什么')
              : guideMode === 'port'
                ? t('端口模式需要准备什么')
                : guideMode === 'cf-origin'
                  ? t('如何使用 Cloudflare Origin CA 证书')
                  : t('如何获取 Cloudflare API Token')
        }
        maxWidth="max-w-lg"
        closeLabel={t('关闭')}
        onClose={() => setGuideOpen(false)}
      >
        <div className="space-y-4">
          <div className="flex flex-wrap gap-1.5" role="tablist" aria-label={t('证书方式')}>
            {MODES.map((mode) => {
              const active = guideMode === mode
              return (
                <button
                  key={mode}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  onClick={() => setGuideMode(mode)}
                  className="px-2.5 py-1 rounded-lg text-xs font-semibold border transition-colors"
                  style={
                    active
                      ? {
                          background: 'var(--sg-accent-soft)',
                          borderColor: 'var(--sg-accent-border)',
                          color: 'var(--sg-accent-text)',
                        }
                      : {
                          background: 'var(--sg-surface-muted)',
                          borderColor: 'var(--sg-border)',
                          color: 'var(--sg-text-secondary)',
                        }
                  }
                >
                  {modeName(mode)}
                </button>
              )
            })}
          </div>

          {guideMode === 'manual' && (
            <ol className="sg-cert-steps">
              <li>{t('填写服务器上的证书目录路径，自动识别证书链和私钥。')}</li>
              <li>{t('自动识别证书地址，多个地址时可自行选择。')}</li>
            </ol>
          )}

          {guideMode === 'ip' && (
            <ol className="sg-cert-steps">
              <li>{t('直接用本机公网 IP（{domain}）申请 Let\'s Encrypt 短期证书，无需域名或 Cloudflare。', { domain: ipGuideTarget })}</li>
              <li>{t('证书申请和续期需要放行选用的 TCP 端口（80 或 443）。')}</li>
            </ol>
          )}

          {guideMode === 'port' && (
            <ol className="sg-cert-steps">
              <li>{t('{domain} 的 A / AAAA 记录需指向本机公网 IP（删除无关 AAAA 记录）。', { domain: domainGuideTarget })}</li>
              <li>{t('Cloudflare 解析请设为灰云（DNS only）。')}</li>
              <li>{t('证书申请和续期需要放行选用的 TCP 端口（80 或 443）。')}</li>
            </ol>
          )}

          {guideMode === 'dns' && (
            <>
              <ol className="sg-cert-steps">
                <li>
                  {t('打开 Cloudflare Dashboard → My Profile →')}{' '}
                  <a
                    href="https://dash.cloudflare.com/profile/api-tokens"
                    target="_blank"
                    rel="noopener noreferrer"
                    className="underline underline-offset-2 font-mono break-all"
                    style={{ color: 'var(--sg-accent)' }}
                  >
                    API Tokens
                  </a>
                  。
                </li>
                <li>
                  {t('点击')} <b className="font-semibold">Create Token</b> → <b className="font-semibold">Edit zone DNS</b>
                  {t('，授权当前域名所在 Zone 的')}{' '}
                  <code className="px-1.5 py-0.5 rounded sg-code font-mono">Zone.DNS Edit</code>。
                </li>
                <li>{t('复制生成的 Token（仅显示一次），粘贴到表单并提交。')}</li>
              </ol>
              <div
                className="rounded-xl border px-3.5 py-2.5 text-xs leading-relaxed"
                style={{
                  background: 'var(--sg-live-bg)',
                  borderColor: 'var(--sg-live-border)',
                  color: 'var(--sg-text-secondary)',
                }}
              >
                {t('无需开放 80 端口；面板与订阅使用非标端口，DNS 记录仍需设为灰云（DNS only）。')}
              </div>
            </>
          )}

          {guideMode === 'cf-origin' && (
            <>
              <ol className="sg-cert-steps">
                <li>
                  {t('打开 Cloudflare Dashboard → My Profile →')}{' '}
                  <a
                    href="https://dash.cloudflare.com/profile/api-tokens"
                    target="_blank"
                    rel="noopener noreferrer"
                    className="underline underline-offset-2 font-mono break-all"
                    style={{ color: 'var(--sg-accent)' }}
                  >
                    API Tokens
                  </a>
                  {t('，复制 Origin CA Key（以 v1.0- 开头）或创建具备 Origin CA 权限的 API Token。')}
                </li>
                <li>{t('确保域名 {domain} 已托管在 Cloudflare 并开启代理（橙云）以启用 Full (Strict) TLS。', { domain: domainGuideTarget })}</li>
                <li>{t('singbox 将自动签发 15 年期 ECC 源站证书并自动维护，无需开放 80 端口。')}</li>
              </ol>
              <div
                className="rounded-xl border px-3.5 py-2.5 text-xs leading-relaxed"
                style={{
                  background: 'var(--sg-warn-bg)',
                  borderColor: 'var(--sg-warn-border)',
                  color: 'var(--sg-warn)',
                }}
              >
                {t('Origin CA 证书仅受 Cloudflare 边缘节点信任，适合 CDN 中转场景；直连客户端请使用端口模式或 Cloudflare DNS 模式。')}
              </div>
            </>
          )}

          <div className="flex justify-end pt-1">
            <SgButton tone="secondary" size="sm" onClick={() => setGuideOpen(false)}>
              {t('关闭')}
            </SgButton>
          </div>
        </div>
      </Modal>
      <Modal
        open={!!manualCandidates && manualCandidates.length > 0}
        title={t('选择证书')}
        closeLabel={t('关闭')}
        maxWidth="max-w-md"
        onClose={() => setManualCandidates(undefined)}
      >
        <div className="space-y-2.5">
          {(manualCandidates ?? []).map((cand, idx) => (
            <button
              key={`${cand.source.cert}:${cand.source.key}:${idx}`}
              type="button"
              className="w-full text-left rounded-xl border px-3.5 py-2.5 text-sm font-mono transition-colors hover:border-[var(--sg-accent)]"
              style={{ borderColor: 'var(--sg-border)', background: 'var(--sg-surface)', color: 'var(--sg-text)' }}
              onClick={() => void inspectManual(cand.source)}
            >
              {cand.labels.join(' · ')}
            </button>
          ))}
          <div className="flex justify-end pt-1">
            <SgButton tone="secondary" size="sm" onClick={() => setManualCandidates(undefined)}>
              {t('取消')}
            </SgButton>
          </div>
        </div>
      </Modal>
      <Modal
        open={manual && !!manualPreview && !manualDomainConfirm}
        title={t('证书域名')}
        closeLabel={t('关闭')}
        maxWidth="max-w-md"
        onClose={() => { setManualPreview(undefined); setManualSameSource(false) }}
      >
        <div className="space-y-3.5">
          {!!manualPreview?.hosts?.length && (
            <div className="space-y-2">
              {manualPreview.hosts.map((host) => {
                const active = host === newDomain
                const canPick = manualPreview.hosts!.length > 1 || !!manualPreview.wildcards?.length
                return (
                  <button
                    key={host}
                    type="button"
                    disabled={!canPick}
                    onClick={() => setNewDomain(host)}
                    className={`w-full text-left rounded-xl border px-3.5 py-2.5 text-sm font-mono transition-colors ${canPick ? 'cursor-pointer hover:border-[var(--sg-accent)]' : 'cursor-default'}`}
                    style={{
                      borderColor: active ? 'var(--sg-accent)' : 'var(--sg-border)',
                      background: active ? 'color-mix(in srgb, var(--sg-accent) 10%, transparent)' : 'var(--sg-surface)',
                      color: 'var(--sg-text)',
                    }}
                  >
                    <bdi dir="ltr">{host}</bdi>
                  </button>
                )
              })}
            </div>
          )}
          {!!manualPreview?.wildcards?.length && (
            <div className="space-y-2">
              <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
                {t('泛域名证书需要具体的访问地址。')} <span className="font-mono">{manualPreview.wildcards.join(', ')}</span>
              </p>
              <SgInput
                dir="ltr"
                value={newDomain}
                placeholder="panel.example.com"
                className="w-full"
                onChange={(e) => setNewDomain(e.target.value)}
                aria-invalid={rawDomain.includes('*') || inputInvalid}
              />
              {rawDomain.includes('*') && (
                <p role="alert" className="text-xs" style={{ color: 'var(--sg-danger)' }}>
                  {t('请输入具体的子域名，不能包含 *。')}
                </p>
              )}
            </div>
          )}
          {manualUnchanged && (
            <div className="sg-callout is-warn" role="status">
              {t('当前已在使用该证书，无需切换。')}
            </div>
          )}
          {changingHost && pendingBlocksChange && (
            <div className="sg-callout is-warn" role="status">
              {t('请先应用或丢弃草稿，再更换服务器地址。')}
            </div>
          )}
          <div className="flex justify-end gap-2 pt-1">
            <SgButton tone="secondary" size="sm" onClick={() => { setManualPreview(undefined); setManualSameSource(false) }}>
              {t('取消')}
            </SgButton>
            <SgButton tone="primary" size="sm" disabled={!canSubmit} onClick={confirmManualSelection}>
              {t('确定')}
            </SgButton>
          </div>
        </div>
      </Modal>
      <Modal
        open={manual && manualDomainConfirm}
        title={t('确认更换域名？')}
        closeLabel={t('关闭')}
        maxWidth="max-w-md"
        onClose={() => setManualDomainConfirm(false)}
      >
        <div className="space-y-3.5">
          <div className="space-y-1.5 text-sm" style={{ color: 'var(--sg-text-secondary)' }}>
            <p>{t('面板的新地址为：')}</p>
            <div
              dir="ltr"
              className="rounded-xl border px-3 py-2 font-mono text-xs whitespace-nowrap overflow-x-auto"
              style={{ borderColor: 'var(--sg-border)', background: 'var(--sg-surface-muted)', color: 'var(--sg-text)' }}
            >
              {panelURL(resolvedHost)}
            </div>
          </div>
          <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
            {t('节点、密码和订阅令牌保持不变。换址后请在客户端更新订阅地址。')}
          </p>
          <div className="flex justify-end gap-2 pt-1">
            <SgButton tone="secondary" size="sm" onClick={() => setManualDomainConfirm(false)}>
              {t('取消')}
            </SgButton>
            <SgButton
              tone="primary"
              size="sm"
              onClick={() => {
                setManualDomainConfirm(false)
                setManualPreview(undefined)
                void executeSubmit()
              }}
            >
              {t('确定')}
            </SgButton>
          </div>
        </div>
      </Modal>
    </div>
  )
}
