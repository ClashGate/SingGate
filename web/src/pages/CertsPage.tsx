import { useCallback, useEffect, useRef, useState } from 'react'
import {
  Pencil,
  ChevronDown,
  ChevronUp,
  ExternalLink,
  Eye,
  EyeOff,
  RefreshCw,
} from 'lucide-react'
import { ApiError, fetchCertTask, postApi } from '../lib/api'
import type { CertMode, CertTaskStatus, ClientState } from '../lib/types'
import type { ConfirmState } from '../components/ConfirmDialog'
import { SgButton, SgInput, SgLinkButton, SgSelect } from '../components/AdaptiveControls'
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

const MODES: CertMode[] = ['ip', 'port', 'dns', 'manual']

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
  return mode === 'dns' || (mode === 'port' && !host.startsWith('*.'))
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
  const { cert, settings, cert_failure: failure } = state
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
  const formRef = useRef<HTMLElement>(null)
  const [editingHost, setEditingHost] = useState(false)
  const [newDomain, setNewDomain] = useState('')
  const [newPanelUrl, setNewPanelUrl] = useState('')

  const [taskRunning, setTaskRunning] = useState(false)
  const [taskAction, setTaskAction] = useState('')
  const [taskElapsed, setTaskElapsed] = useState(0)
  const [failDetailOpen, setFailDetailOpen] = useState(false)
  const pollTimerRef = useRef<number | null>(null)

  useEffect(() => {
    setEditingHost(false)
    setNewDomain('')
    setPreferredMode(settings.cert_mode)
    setCfToken('')
    setCfTokenDirty(false)
  }, [settings.cert_mode, settings.domain, settings.has_cf_token])

  const stopPolling = useCallback(() => {
    if (pollTimerRef.current !== null) {
      window.clearInterval(pollTimerRef.current)
      pollTimerRef.current = null
    }
  }, [])

  const handleTaskSnapshot = useCallback(
    (snap: CertTaskStatus) => {
      setTaskElapsed(snap.elapsed || 0)
      setTaskAction(snap.action || '')
      if (snap.running) {
        setTaskRunning(true)
        setBusy(true)
        return
      }
      stopPolling()
      setTaskRunning(false)
      setBusy(false)
      if (!snap.done) return
      if (snap.state) onStateUpdated(snap.state)
      const msg = snap.code ? tCode(snap.code, snap.params) : snap.ok ? t('操作成功') : t('操作失败')
      onShowToast(msg, snap.ok, snap.ok ? '' : snap.detail || '')
      if (snap.ok && snap.action === 'domain' && snap.params?.url) {
        setNewPanelUrl(String(snap.params.url))
        setNewDomain('')
        setEditingHost(false)
      }
    },
    [onShowToast, onStateUpdated, stopPolling, t, tCode]
  )

  const startPolling = useCallback(
    (action: string) => {
      stopPolling()
      setTaskRunning(true)
      setBusy(true)
      setTaskAction(action)
      setTaskElapsed(0)
      const tick = async () => {
        try {
          handleTaskSnapshot(await fetchCertTask())
        } catch (err) {
          if (err instanceof ApiError && err.status === 401) {
            stopPolling()
            setTaskRunning(false)
            setBusy(false)
            onUnauthorized()
          }
        }
      }
      pollTimerRef.current = window.setInterval(() => void tick(), 2000)
    },
    [handleTaskSnapshot, onUnauthorized, stopPolling]
  )

  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const snap = await fetchCertTask()
        if (!alive || !snap.running) return
        setTaskRunning(true)
        setBusy(true)
        setTaskAction(snap.action || '')
        setTaskElapsed(snap.elapsed || 0)
        startPolling(snap.action || 'mode')
      } catch {
        // The certificate task endpoint is optional until a task starts.
      }
    })()
    return () => {
      alive = false
      stopPolling()
    }
  }, [startPolling, stopPolling])

  const modeName = (mode: CertMode) => {
    if (mode === 'ip') return t('IP 证书')
    if (mode === 'port') return t('端口模式')
    if (mode === 'dns') return t('Cloudflare DNS')
    return t('手动证书')
  }

  const modeLabel =
    settings.cert_mode === 'ip'
      ? t('IP 证书（HTTP-01）')
      : settings.cert_mode === 'dns'
        ? t('Cloudflare DNS（DNS-01）')
        : settings.cert_mode === 'manual'
          ? t('手动证书')
          : t('端口模式（HTTP-01）')

  const domainDisplay = settings.domain || settings.server_ip || '—'
  const statusText = isMissing ? t('未检测到证书') : isExpiring ? t('即将过期') : t('有效')

  const publicIP = settings.server_ip || state.host_info?.ipv4 || state.host_info?.ipv6 || ''
  const hostTarget = certificateHost(newDomain)
  const targetIsIP = hostTarget.includes(':') || /^[0-9.]+$/.test(hostTarget)
  const sameHost = !!hostTarget && hostTarget === certificateHost(currentTarget)
  const availableModes = editingHost && hostTarget
    ? MODES.filter(mode => supportsHost(mode, hostTarget, targetIsIP))
    : MODES
  const selectedMode = availableModes.includes(preferredMode) ? preferredMode : availableModes[0]
  const needsAddress = !editingHost && !supportsHost(selectedMode, currentTarget, currentHostIsIP)
  const pendingBlocksChange = state.pending_count > 0
  const isTokenOnlyUpdate = !editingHost && settings.cert_mode === 'dns' && selectedMode === 'dns' &&
    cfTokenDirty && cfToken.trim() !== ''
  const requiresToken = selectedMode === 'dns' && !settings.has_cf_token && !cfToken.trim()
  const canSubmit = !taskRunning && !busy && !requiresToken && (editingHost
    ? !!hostTarget && !sameHost && !pendingBlocksChange
    : !needsAddress && (isTokenOnlyUpdate || selectedMode !== settings.cert_mode || selectedMode === 'manual'))

  const switchForm = (edit: boolean, mode: CertMode) => {
    setEditingHost(edit)
    setPreferredMode(mode)
    setNewDomain(edit && mode === 'ip' && !currentHostIsIP ? publicIP : '')
    if (!edit || mode !== 'dns') {
      setCfToken('')
      setCfTokenDirty(false)
    }
    setShowCfToken(false)
    requestAnimationFrame(() => {
      formRef.current?.focus({ preventScroll: true })
      formRef.current?.scrollIntoView({ block: 'nearest' })
    })
  }

  const executeSubmit = async () => {
    setBusy(true)
    setNewPanelUrl('')
    try {
      if (isTokenOnlyUpdate) {
        const res = await postApi('/api/cert/token', { cf_token: cfToken.trim() }, csrf)
        if (res.state) onStateUpdated(res.state)
        onShowToast(tCode(res.code || (res.ok ? 'ok' : 'internal_error'), res.params), res.ok, res.detail || '')
        setBusy(false)
        return
      }
      const res = editingHost
        ? await postApi(
            '/api/cert/domain',
            {
              mode: selectedMode,
              domain: hostTarget,
              cf_token: selectedMode === 'dns' ? cfToken.trim() : '',
            },
            csrf
          )
        : await postApi(
            '/api/cert/mode',
            { mode: selectedMode, cf_token: selectedMode === 'dns' ? cfToken.trim() : '' },
            csrf
          )
      if (res.ok && res.running) {
        startPolling(editingHost ? 'domain' : 'mode')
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

  const handleSubmit = () => {
    if (!canSubmit) return
    if (!editingHost) {
      void executeSubmit()
      return
    }
    onOpenConfirm({
      open: true,
      title: t('确认更换服务器地址？'),
      message: t(
        '从 {current} 更换到 {target}（{mode}）。成功后，所有入站节点将替换为一个使用新密码的 Hysteria2 节点，旧订阅链接失效。面板登录密码和端口不变。',
        { current: currentTarget, target: hostTarget, mode: modeName(selectedMode) }
      ),
      confirmText: t('确认更换'),
      tone: 'warn',
      onConfirm: () => {
        void executeSubmit()
      },
    })
  }

  const failureTimeText = failure?.at ? new Date(failure.at * 1000).toLocaleString() : ''
  const guideTarget = editingHost ? hostTarget : needsAddress ? '' : currentTarget
  const ipGuideTarget = guideTarget || publicIP || t('本机公网 IP')
  const domainGuideTarget = guideTarget || t('你的域名')
  const manualGuideTarget = guideTarget || t('当前目标地址')

  return (
    <div id="certs-panel" className="space-y-6">
      <section id="cert-status-card" className="sg-card p-5 sm:p-6 space-y-4">
        <div className="flex items-center gap-2.5 flex-wrap">
          <span
            className="w-2.5 h-2.5 rounded-full shrink-0"
            style={{
              background: isMissing ? 'var(--sg-text-muted)' : isExpiring ? 'var(--sg-warn)' : 'var(--sg-live)',
            }}
          />
          <h2 className="text-base font-bold tracking-tight">{t('HTTPS 证书管理')}</h2>
          <span className={isMissing ? 'sg-pill' : isExpiring ? 'sg-pill is-warn' : 'sg-pill is-live'}>
            {statusText}
          </span>
        </div>

        {isMissing && (
          <div className="sg-callout is-warn">
            {t('当前未检测到有效证书。请在下方选择证书模式并完成配置。')}
          </div>
        )}

        {!isMissing && settings.cert_mode === 'manual' && (
          <div
            className="rounded-xl border px-4 py-3 text-xs leading-relaxed"
            style={{
              background: 'var(--sg-live-bg)',
              borderColor: 'var(--sg-live-border)',
              color: 'var(--sg-text)',
            }}
          >
            {t('手动证书不会自动续期。更新文件后请点下方「重新校验证书」。')}
          </div>
        )}

        {failure && settings.cert_mode !== 'manual' && (
          <div role="alert" className="sg-callout is-danger space-y-2">
            <div className="flex items-start justify-between gap-3 flex-wrap">
              <div className="space-y-1 min-w-0">
                <div className="font-semibold">
                  {t('上次证书签发失败（累计 {n} 次）', { n: failure.fails })}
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

        <div className="flex items-center justify-between gap-3">
          <div className="min-w-0 flex-1">
            <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
              {cert.is_ip ? t('IP 地址') : t('域名')}
            </div>
            <div dir="ltr" className="mt-1 text-base font-bold font-mono break-all text-start">
              {domainDisplay}
            </div>
          </div>
          <div className="shrink-0">
            <SgButton size="sm" aria-label={t('更换服务器地址')} icon={<Pencil size={13} />} disabled={taskRunning || busy || editingHost}
              onClick={() => switchForm(true, selectedMode)}>
              {t('更换地址')}
            </SgButton>
          </div>
        </div>
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-2 sm:gap-3.5">
          <div
            className="rounded-xl p-3.5 border min-w-0"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
              {t('当前模式')}
            </div>
            <div className="mt-1.5 text-sm font-bold break-words">{modeLabel}</div>
          </div>

          <div
            className="rounded-xl p-3.5 border min-w-0"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
              {t('颁发者')}
            </div>
            <div className="mt-1.5 text-sm font-bold break-all">{cert.issuer || '—'}</div>
          </div>

          <div
            className="rounded-xl p-3.5 border min-w-0"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
              {t('过期时间')}
            </div>
            <div dir="ltr" className="mt-1.5 text-sm font-bold font-mono tabular-nums text-start">
              {cert.expires || '—'}
            </div>
          </div>

          <div
            className="rounded-xl p-3.5 border min-w-0 sm:col-span-2 lg:col-span-1"
            style={
              isExpiring
                ? { background: 'var(--sg-warn-bg)', borderColor: 'var(--sg-warn-border)' }
                : { background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }
            }
          >
            <div
              className="text-xs font-medium"
              style={{ color: isExpiring ? 'var(--sg-warn)' : 'var(--sg-text-muted)' }}
            >
              {t('剩余天数')}
            </div>
            <div
              className="mt-1.5 text-sm font-bold tabular-nums"
              style={{ color: isExpiring ? 'var(--sg-warn)' : 'var(--sg-text)' }}
            >
              {days !== null ? t('{n} 天', { n: days }) : '—'}
            </div>
          </div>
        </div>
      </section>

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        <section ref={formRef} tabIndex={-1} id="cert-dns-form-card" aria-labelledby="cert-form-heading"
          className="sg-card p-5 sm:p-6 space-y-4 lg:col-span-6 min-w-0 scroll-mt-40 outline-none">
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <h3 id="cert-form-heading" className="text-base font-bold tracking-tight">
                {editingHost ? t('更换服务器地址') : t('切换证书模式')}
              </h3>
              <p className="text-xs leading-relaxed mt-1 break-all" style={{ color: 'var(--sg-text-secondary)' }}>
                {editingHost ? t('原地址：{host}', { host: currentTarget }) : t('仅切换证书模式会保留原地址、节点和订阅链接。')}
              </p>
            </div>
            {editingHost && <SgButton size="sm" disabled={busy || taskRunning} onClick={() => switchForm(false, settings.cert_mode)}>
              {t('取消')}
            </SgButton>}
          </div>

          {editingHost && (
            <div className="space-y-2">
              <label htmlFor="cert-new-host" className="block text-xs font-semibold" style={{ color: 'var(--sg-text-secondary)' }}>
                {t('目标域名或公网 IP')}
              </label>
              <SgInput id="cert-new-host" dir="ltr" type="text" value={newDomain}
                onChange={(event) => setNewDomain(event.target.value)}
                disabled={busy || taskRunning} placeholder="node.example.com / 203.0.113.10"
                className="w-full" inputClassName="font-mono" spellCheck={false}
                aria-invalid={!!newDomain.trim() && !hostTarget} />
              {newDomain.trim() && (!hostTarget || sameHost) && (
                <p role="status" className="text-xs" style={{ color: 'var(--sg-text-secondary)' }}>
                  {sameHost ? t('地址未变化。只需换证时，请返回「切换证书模式」。') : tCode('cert_domain_invalid')}
                </p>
              )}
            </div>
          )}

          <div>
            <SgSelect
              id="cert-mode-select"
              name="cert_mode"
              label={editingHost ? t('新地址的证书模式') : t('证书方式')}
              value={selectedMode}
              disabled={busy || taskRunning}
              onValueChange={(value) => setPreferredMode(value as CertMode)}
              options={availableModes.map((mode) => ({
                value: mode,
                label: `${modeName(mode)}${mode === settings.cert_mode ? ` · ${t('当前')}` : ''}`,
              }))}
            />
          </div>

          {needsAddress && (
            <div className="sg-callout">
              {selectedMode === 'ip'
                ? t('IP 证书需要将访问地址改为公网 IP。请先核对换址影响。')
                : t('此模式需要更换为适用的域名。请先核对换址影响。')}
            </div>
          )}

          {selectedMode === 'dns' && !needsAddress && (
            <div className="space-y-1.5">
              <label
                htmlFor="cert-cf-token"
                className="block text-xs font-medium"
                style={{ color: 'var(--sg-text-secondary)' }}
              >
                {t('Cloudflare API Token')}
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
              {settings.cert_mode === 'dns' && !editingHost && (
                <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                  {t('仅修改 Cloudflare API Token 不会重新签发证书，仅更新后续自动续期所用凭证。')}
                </p>
              )}
            </div>
          )}

          {editingHost && (
            <div className="sg-callout is-warn" role="status">
              {pendingBlocksChange
                ? t('请先应用或丢弃草稿，再更换服务器地址。')
                : t('换址成功后，原节点和订阅链接失效，系统将生成新的默认 Hysteria2 节点、节点密码和订阅链接。面板登录密码和端口不变。')}
            </div>
          )}

          {taskRunning && (
            <p className="text-xs tabular-nums" style={{ color: 'var(--sg-text-muted)' }}>
              {taskAction === 'domain'
                ? t('正在为新目标签发证书（若失败将自动回滚）… 已耗时 {s} 秒', { s: taskElapsed })
                : t('正在签发并验证证书… 已耗时 {s} 秒', { s: taskElapsed })}
            </p>
          )}

          {needsAddress ? (
            <SgButton className="w-full" disabled={busy || taskRunning} onClick={() => switchForm(true, selectedMode)}>
              {t('前往更换服务器地址')}
            </SgButton>
          ) : (
            <SgButton tone="primary" size="md" className="w-full" disabled={!canSubmit} onClick={handleSubmit}
              icon={busy || taskRunning ? <Spinner size={14} /> : <RefreshCw size={14} />}>
              {busy || taskRunning ? t('处理中…')
                : editingHost ? t('核对换址信息')
                : isTokenOnlyUpdate ? t('更新 Cloudflare API Token')
                : selectedMode === 'manual'
                  ? settings.cert_mode === 'manual' ? t('重新校验证书') : t('校验并启用手动证书')
                  : t('切换模式并签发证书')}
            </SgButton>
          )}
        </section>

        <section
          id={
            selectedMode === 'manual'
              ? 'cert-manual-guide-card'
              : selectedMode === 'ip'
                ? 'cert-ip-guide-card'
                : selectedMode === 'port'
                  ? 'cert-port-guide-card'
                  : 'cf-token-guide-card'
          }
          className="sg-card p-5 sm:p-6 space-y-3.5 lg:col-span-6 min-w-0"
        >
          <h3 className="text-base font-bold tracking-tight">
            {selectedMode === 'manual'
              ? t('如何使用自己的证书')
              : selectedMode === 'ip'
                ? t('IP 证书需要准备什么')
                : selectedMode === 'port'
                  ? t('端口模式需要准备什么')
                  : t('如何获取 Cloudflare API Token')}
          </h3>

          {selectedMode === 'manual' && (
            <ol className="space-y-2 text-xs leading-relaxed list-decimal list-inside" style={{ color: 'var(--sg-text-secondary)' }}>
              <li>{t('准备包含 {domain} 的完整证书链与私钥（支持泛域名证书）。', { domain: manualGuideTarget })}</li>
              <li>{editingHost
                ? t('将新证书和私钥放到 /etc/singgate/certs.new/，命名为 fullchain.pem 和 privkey.pem。')
                : t('上传至 /etc/singgate/certs/，命名为 fullchain.pem 与 privkey.pem（或 .crt / .key）。')}</li>
              {!editingHost && <li>{t('点击左侧按钮校验并启用。到期前替换文件并点「重新校验证书」即可。')}</li>}
            </ol>
          )}

          {selectedMode === 'ip' && (
            <ol className="space-y-2 text-xs leading-relaxed list-decimal list-inside" style={{ color: 'var(--sg-text-secondary)' }}>
              <li>{t("直接用本机公网 IP（{domain}）申请 Let's Encrypt 短期证书，无需域名或 Cloudflare。", { domain: ipGuideTarget })}</li>
              <li>{t('证书有效期约 6 天，系统每 6 小时自动检查并通过 ARI 续期。')}</li>
              <li>{t('放行防火墙 / 安全组 TCP 80 端口，且本机 80 端口未被占用（到期自动续期同样需要）。')}</li>
            </ol>
          )}

          {selectedMode === 'port' && (
            <ol className="space-y-2 text-xs leading-relaxed list-decimal list-inside" style={{ color: 'var(--sg-text-secondary)' }}>
              <li>{t('{domain} 的 A / AAAA 记录需指向本机公网 IP（删除无关 AAAA 记录）。', { domain: domainGuideTarget })}</li>
              <li>{t('Cloudflare 解析请设为灰云（DNS only）。')}</li>
              <li>{t('放行防火墙 / 安全组 TCP 80 端口，且本机 80 端口未被占用（到期自动续期同样需要）。')}</li>
            </ol>
          )}

          {selectedMode === 'dns' && (
            <>
              <ol className="space-y-2 text-xs leading-relaxed list-decimal list-inside" style={{ color: 'var(--sg-text-secondary)' }}>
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
                <li>{t('复制生成的 Token（仅显示一次），粘贴到左侧并提交。')}</li>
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
        </section>
      </div>

    </div>
  )
}
