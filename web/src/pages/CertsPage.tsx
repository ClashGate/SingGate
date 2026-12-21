import { useCallback, useEffect, useRef, useState } from 'react'
import {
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

  // Mode switch & CF token state
  const [selectedMode, setSelectedMode] = useState<CertMode>(settings.cert_mode)
  const [cfToken, setCfToken] = useState(settings.cf_token || '')
  const [showCfToken, setShowCfToken] = useState(false)
  const [modeBusy, setModeBusy] = useState(false)

  // Domain / IP change state
  const [domainMode, setDomainMode] = useState<CertMode>(settings.cert_mode === 'ip' ? 'port' : 'ip')
  const [newDomain, setNewDomain] = useState(() => (settings.cert_mode === 'ip' ? '' : settings.server_ip || ''))
  const [domainCfToken, setDomainCfToken] = useState('')
  const [showDomainToken, setShowDomainToken] = useState(false)
  const [domainBusy, setDomainBusy] = useState(false)
  const [newPanelUrl, setNewPanelUrl] = useState('')

  // Async background task polling state
  const [taskRunning, setTaskRunning] = useState(false)
  const [taskAction, setTaskAction] = useState('')
  const [taskElapsed, setTaskElapsed] = useState(0)
  const [failDetailOpen, setFailDetailOpen] = useState(false)
  const pollTimerRef = useRef<number | null>(null)

  // Sync form defaults when settings change externally
  useEffect(() => {
    setSelectedMode(settings.cert_mode)
    setCfToken(settings.cf_token || '')
  }, [settings.cert_mode, settings.cf_token])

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
        return
      }
      stopPolling()
      setTaskRunning(false)
      setModeBusy(false)
      setDomainBusy(false)
      if (!snap.done) return
      if (snap.state) onStateUpdated(snap.state)
      const msg = snap.code ? tCode(snap.code, snap.params) : snap.ok ? t('操作成功') : t('操作失败')
      onShowToast(msg, snap.ok, snap.ok ? '' : snap.detail || '')
      if (snap.ok && snap.action === 'domain' && snap.params?.url) {
        setNewPanelUrl(String(snap.params.url))
        setNewDomain('')
        setDomainCfToken('')
      }
    },
    [onShowToast, onStateUpdated, stopPolling, t, tCode]
  )

  const startPolling = useCallback(
    (action: string) => {
      stopPolling()
      setTaskRunning(true)
      setTaskAction(action)
      setTaskElapsed(0)
      const tick = async () => {
        try {
          const snap = await fetchCertTask()
          handleTaskSnapshot(snap)
        } catch (err) {
          if (err instanceof ApiError && err.status === 401) {
            stopPolling()
            setTaskRunning(false)
            onUnauthorized()
          }
        }
      }
      pollTimerRef.current = window.setInterval(() => {
        void tick()
      }, 2000)
    },
    [handleTaskSnapshot, onUnauthorized, stopPolling]
  )

  // Resume any in-flight cert task if user refreshed the page
  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const snap = await fetchCertTask()
        if (!alive) return
        if (snap.running) {
          setTaskRunning(true)
          setTaskAction(snap.action || '')
          setTaskElapsed(snap.elapsed || 0)
          startPolling(snap.action || 'mode')
        }
      } catch {
        // ignore probe error
      }
    })()
    return () => {
      alive = false
      stopPolling()
    }
  }, [startPolling, stopPolling])

  const modeName = (m: CertMode) => {
    if (m === 'ip') return t('IP 证书')
    if (m === 'port') return t('端口模式')
    if (m === 'dns') return t('Cloudflare DNS')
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

  const isTokenOnlyUpdate =
    settings.cert_mode === 'dns' &&
    selectedMode === 'dns' &&
    cfToken.trim() !== '' &&
    cfToken.trim() !== (settings.cf_token || '')

  const needsDomainChangeForm =
    (selectedMode === 'ip' && !currentHostIsIP) ||
    ((selectedMode === 'port' || selectedMode === 'dns') && currentHostIsIP)

  const canSubmitMode =
    !taskRunning &&
    !modeBusy &&
    !domainBusy &&
    !needsDomainChangeForm &&
    (isTokenOnlyUpdate || selectedMode !== settings.cert_mode || selectedMode === 'manual')

  const handleModeSubmit = async () => {
    if (!canSubmitMode) return
    setModeBusy(true)
    try {
      if (isTokenOnlyUpdate) {
        const res = await postApi('/api/cert/token', { cf_token: cfToken.trim() }, csrf)
        if (res.state) onStateUpdated(res.state)
        onShowToast(tCode(res.code || (res.ok ? 'ok' : 'internal_error'), res.params), res.ok, res.detail || '')
        setModeBusy(false)
        return
      }
      const res = await postApi(
        '/api/cert/mode',
        { mode: selectedMode, cf_token: selectedMode === 'dns' ? cfToken.trim() : '' },
        csrf
      )
      if (res.ok && res.running) {
        startPolling('mode')
        return
      }
      if (res.state) onStateUpdated(res.state)
      onShowToast(tCode(res.code || (res.ok ? 'ok' : 'internal_error'), res.params), res.ok, res.detail || '')
      setModeBusy(false)
    } catch (err) {
      setModeBusy(false)
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized()
        return
      }
      onShowToast(t('网络请求失败，请检查面板连接状态'), false)
    }
  }

  const selectDomainMode = (next: CertMode) => {
    setDomainMode(next)
    if (next === 'ip' && !newDomain.trim() && settings.server_ip) {
      setNewDomain(settings.server_ip)
    }
    if (next !== 'ip' && newDomain.trim() === settings.server_ip) {
      setNewDomain('')
    }
  }

  const executeDomainChange = async () => {
    setDomainBusy(true)
    setNewPanelUrl('')
    try {
      const res = await postApi(
        '/api/cert/domain',
        {
          mode: domainMode,
          domain: newDomain.trim(),
          cf_token: domainMode === 'dns' ? domainCfToken.trim() : '',
        },
        csrf
      )
      if (res.ok && res.running) {
        startPolling('domain')
        return
      }
      if (res.state) onStateUpdated(res.state)
      onShowToast(tCode(res.code || (res.ok ? 'ok' : 'internal_error'), res.params), res.ok, res.detail || '')
      setDomainBusy(false)
    } catch (err) {
      setDomainBusy(false)
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized()
        return
      }
      onShowToast(t('网络请求失败，请检查面板连接状态'), false)
    }
  }

  const handleDomainSubmit = () => {
    if (taskRunning || modeBusy || domainBusy) return
    const targetDisplay = newDomain.trim() || (domainMode === 'ip' ? settings.server_ip : '')
    if (!targetDisplay) {
      onShowToast(t('请输入目标域名或公网 IP'), false)
      return
    }
    onOpenConfirm({
      open: true,
      title: t('确认更换域名与证书'),
      message: t(
        '将尝试为「{target}」获取新证书（{mode}）。若失败，现有配置保持不变；若成功，节点将重置为 1 个默认 Hysteria2 节点并更换订阅链接（保留面板密码与端口）。',
        { target: targetDisplay, mode: modeName(domainMode) }
      ),
      confirmText: t('确认更换'),
      tone: 'warn',
      onConfirm: () => void executeDomainChange(),
    })
  }

  const failureTimeText = failure?.at ? new Date(failure.at * 1000).toLocaleString() : ''

  return (
    <div id="certs-panel" className="space-y-6">
      <section id="cert-status-card" className="sg-card p-5 sm:p-6 space-y-4">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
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
        </div>

        {isMissing && (
          <div className="sg-callout is-warn">
            {t('当前未配置证书。可在下方选择 Cloudflare DNS、端口模式或手动证书。')}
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
                <button
                  type="button"
                  onClick={() => setFailDetailOpen((v) => !v)}
                  className="sg-btn-secondary sg-btn-sm shrink-0"
                >
                  {failDetailOpen ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
                  {failDetailOpen ? t('收起') : t('详情')}
                </button>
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
            style={{
              background: 'var(--sg-live-bg)',
              borderColor: 'var(--sg-live-border)',
            }}
          >
            <div className="space-y-0.5 min-w-0">
              <div className="font-semibold" style={{ color: 'var(--sg-live)' }}>
                {t('新证书已生效，请使用新地址访问面板')}
              </div>
              <div dir="ltr" className="font-mono break-all" style={{ color: 'var(--sg-text)' }}>
                {newPanelUrl}
              </div>
            </div>
            <a
              href={newPanelUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="sg-btn-primary sg-btn-sm shrink-0"
            >
              {t('打开新面板地址')}
              <ExternalLink size={13} />
            </a>
          </div>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3.5">
          <div
            className="rounded-xl p-3.5 border"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
              {cert.is_ip ? t('IP 地址') : t('域名')}
            </div>
            <div dir="ltr" className="mt-1.5 text-sm font-bold font-mono break-all text-start">
              {domainDisplay}
            </div>
          </div>

          <div
            className="rounded-xl p-3.5 border"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
              {t('当前模式')}
            </div>
            <div className="mt-1.5 text-sm font-bold">{modeLabel}</div>
          </div>

          <div
            className="rounded-xl p-3.5 border"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
              {t('颁发者')}
            </div>
            <div className="mt-1.5 text-sm font-bold break-all">{cert.issuer || '—'}</div>
          </div>

          <div
            className="rounded-xl p-3.5 border"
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
            className="rounded-xl p-3.5 border sm:col-span-2 lg:col-span-1"
            style={
              isExpiring
                ? {
                    background: 'var(--sg-warn-bg)',
                    borderColor: 'var(--sg-warn-border)',
                  }
                : {
                    background: 'var(--sg-surface-muted)',
                    borderColor: 'var(--sg-border)',
                  }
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
        <section id="cert-dns-form-card" className="sg-card p-5 sm:p-6 space-y-4 lg:col-span-6">
          <div className="space-y-4">
            <div>
              <h3 className="text-base font-bold tracking-tight">{t('切换证书模式')}</h3>
              <p className="text-xs leading-relaxed mt-1" style={{ color: 'var(--sg-text-muted)' }}>
                {t('切换自动证书模式后会立即重新申请；仅在 DNS 模式下更换 Token 不会重新申请证书。')}
              </p>
            </div>

            <div>
              <label htmlFor="cert-mode-select" className="block text-xs font-semibold mb-1.5">
                {t('目标续证模式')}
              </label>
              <select
                id="cert-mode-select"
                name="cert_mode"
                value={selectedMode}
                disabled={taskRunning}
                onChange={(event) => setSelectedMode(event.target.value as CertMode)}
                className="sg-input w-full h-10 px-3 text-sm"
              >
                {MODES.map((m) => (
                  <option key={m} value={m}>
                    {modeName(m)}{m === settings.cert_mode ? ` · ${t('当前')}` : ''}
                  </option>
                ))}
              </select>
            </div>

            {selectedMode === 'dns' && !currentHostIsIP && (
              <div className="space-y-1.5">
                <label
                  htmlFor="cert-cf-token"
                  className="block text-xs font-medium"
                  style={{ color: 'var(--sg-text-secondary)' }}
                >
                  {t('Cloudflare API Token')}
                </label>
                <div dir="ltr" className="relative">
                  <input
                    id="cert-cf-token"
                    type={showCfToken ? 'text' : 'password'}
                    value={cfToken}
                    onChange={(e) => setCfToken(e.target.value)}
                    disabled={taskRunning}
                    placeholder={t('输入具有 Zone DNS Edit 权限的 API Token')}
                    className="sg-input w-full h-10 pl-3.5 pr-10 text-sm font-mono"
                  />
                  <button
                    type="button"
                    onClick={() => setShowCfToken((v) => !v)}
                    aria-label={showCfToken ? t('隐藏密码') : t('显示密码')}
                    className="absolute inset-y-0 right-0 w-10 flex items-center justify-center rounded-r-xl"
                    style={{ color: 'var(--sg-text-muted)' }}
                  >
                    {showCfToken ? <EyeOff size={15} /> : <Eye size={15} />}
                  </button>
                </div>
                {settings.cert_mode === 'dns' && (
                  <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                    {t('仅修改 Cloudflare API Token 不会重新签发证书，仅更新后续自动续期所用凭证。')}
                  </p>
                )}
              </div>
            )}

            {needsDomainChangeForm && (
              <div
                className="rounded-xl p-3 text-xs border leading-relaxed"
                style={{
                  background: 'var(--sg-warn-bg)',
                  borderColor: 'var(--sg-warn-border)',
                  color: 'var(--sg-warn)',
                }}
              >
                {selectedMode === 'ip'
                  ? t('当前绑定的是域名；如需改为 IP 证书，请使用下方「更换域名 / 切换 IP」。')
                  : t('当前绑定的是 IP 地址；如需切换到域名证书模式，请使用下方「更换域名 / 切换 IP」。')}
              </div>
            )}
          </div>

          {taskRunning && taskAction === 'mode' && (
            <p className="text-xs tabular-nums" style={{ color: 'var(--sg-text-muted)' }}>
              {t('正在签发并验证证书… 已耗时 {s} 秒', { s: taskElapsed })}
            </p>
          )}
          <button
            type="button"
            disabled={!canSubmitMode}
            onClick={() => void handleModeSubmit()}
            className="sg-btn-primary w-full h-10"
          >
            {modeBusy || (taskRunning && taskAction === 'mode') ? (
              <Spinner size={14} />
            ) : (
              <RefreshCw size={14} />
            )}
            {modeBusy || (taskRunning && taskAction === 'mode')
              ? t('处理中…')
              : isTokenOnlyUpdate
                ? t('更新 Cloudflare API Token')
                : selectedMode === 'manual'
                  ? settings.cert_mode === 'manual'
                    ? t('重新校验证书')
                    : t('校验并启用手动证书')
                  : t('切换模式并签发证书')}
          </button>
        </section>

        <section
          id={
            selectedMode === 'manual'
              ? 'cert-manual-guide-card'
              : selectedMode === 'port'
                ? 'cert-port-guide-card'
                : 'cf-token-guide-card'
          }
          className="sg-card p-5 sm:p-6 space-y-3.5 lg:col-span-6"
        >
          <h3 className="text-base font-bold tracking-tight">
            {selectedMode === 'manual'
              ? t('如何使用自己的证书')
              : selectedMode === 'port'
                ? currentHostIsIP
                  ? t('IP 证书需要准备什么')
                  : t('端口模式需要准备什么')
                : selectedMode === 'ip'
                  ? t('IP 证书需要准备什么')
                  : t('如何获取 Cloudflare API Token')}
          </h3>

          {selectedMode === 'manual' && (
            <ol className="space-y-2 text-xs leading-relaxed list-decimal list-inside" style={{ color: 'var(--sg-text-secondary)' }}>
              <li>{t('准备包含 {domain} 的完整证书链与私钥（支持泛域名证书）。', { domain: domainDisplay })}</li>
              <li>{t('上传至 /etc/singgate/certs/，命名为 fullchain.pem 与 privkey.pem（或 .crt / .key）。')}</li>
              <li>{t('点击左侧按钮校验并启用。到期前替换文件并点「重新校验证书」即可。')}</li>
            </ol>
          )}

          {(selectedMode === 'port' || selectedMode === 'ip') && (
            <ol className="space-y-2 text-xs leading-relaxed list-decimal list-inside" style={{ color: 'var(--sg-text-secondary)' }}>
              {selectedMode === 'ip' || currentHostIsIP ? (
                <>
                  <li>{t("直接用本机公网 IP（{domain}）申请 Let's Encrypt 短期证书，无需域名或 Cloudflare。", { domain: domainDisplay })}</li>
                  <li>{t('证书有效期约 6 天，系统每 6 小时自动检查并通过 ARI 续期。')}</li>
                </>
              ) : (
                <>
                  <li>{t('{domain} 的 A / AAAA 记录需指向本机公网 IP（删除无关 AAAA 记录）。', { domain: domainDisplay })}</li>
                  <li>{t('Cloudflare 解析请设为灰云（DNS only）。')}</li>
                </>
              )}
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

      {/* Bottom Card: Change Domain / Switch IP <-> Domain */}
      <section className="sg-card p-5 sm:p-6 space-y-4">
        <div>
          <h3 className="text-base font-bold tracking-tight">{t('更换域名 / 切换 IP 与域名')}</h3>
          <p className="text-xs leading-relaxed mt-1" style={{ color: 'var(--sg-text-muted)' }}>
            {t('绑定域名后可获得 90 天 Let’s Encrypt 证书并支持 Cloudflare DNS；切换会重新生成节点与订阅链接。')}
          </p>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-12 gap-3.5 items-end">
          <div className="lg:col-span-4">
            <label htmlFor="domain-mode-select" className="block text-xs font-semibold mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
              {t('目标证书模式')}
            </label>
            <select
              id="domain-mode-select"
              value={domainMode}
              disabled={taskRunning}
              onChange={(e) => selectDomainMode(e.target.value as CertMode)}
              className="sg-input w-full h-10 px-3 text-sm"
            >
              {MODES.map((m) => (
                <option key={m} value={m}>{modeName(m)}</option>
              ))}
            </select>
          </div>

          <div className={domainMode === 'dns' ? 'lg:col-span-4' : 'lg:col-span-8'}>
            <label
              htmlFor="new-domain-input"
              className="block text-xs font-semibold mb-1.5"
              style={{ color: 'var(--sg-text-secondary)' }}
            >
              {domainMode === 'ip' ? t('目标公网 IP') : t('目标域名')}
            </label>
            <input
              id="new-domain-input"
              dir="ltr"
              type="text"
              value={newDomain}
              onChange={(e) => setNewDomain(e.target.value)}
              disabled={taskRunning}
              placeholder={
                domainMode === 'ip'
                  ? settings.server_ip || t('输入服务器公网 IP')
                  : domainMode === 'dns'
                    ? t('例如 node.example.com 或 *.example.com')
                    : t('例如 node.example.com')
              }
              className="sg-input w-full h-10 px-3.5 text-sm font-mono"
            />
          </div>

          {domainMode === 'dns' && (
            <div className="lg:col-span-4">
              <label
                htmlFor="domain-cf-token"
                className="block text-xs font-semibold mb-1.5"
                style={{ color: 'var(--sg-text-secondary)' }}
              >
                {t('Cloudflare API Token')}
              </label>
              <div dir="ltr" className="relative">
                <input
                  id="domain-cf-token"
                  type={showDomainToken ? 'text' : 'password'}
                  value={domainCfToken}
                  onChange={(e) => setDomainCfToken(e.target.value)}
                  disabled={taskRunning}
                  placeholder={
                    settings.has_cf_token
                      ? t('留空复用已保存的 Token')
                      : t('输入 Cloudflare API Token')
                  }
                  className="sg-input w-full h-10 pl-3.5 pr-10 text-sm font-mono"
                />
                <button
                  type="button"
                  onClick={() => setShowDomainToken((v) => !v)}
                  aria-label={showDomainToken ? t('隐藏密码') : t('显示密码')}
                  className="absolute inset-y-0 right-0 w-10 flex items-center justify-center rounded-r-xl"
                  style={{ color: 'var(--sg-text-muted)' }}
                >
                  {showDomainToken ? <EyeOff size={15} /> : <Eye size={15} />}
                </button>
              </div>
            </div>
          )}

        </div>

        <div className="flex items-center justify-between gap-3 flex-wrap pt-1">
          <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
            {state.pending_count > 0
              ? t('存在未应用的节点草稿，请先点击顶部「应用配置」或「丢弃草稿」后再更换域名。')
              : taskRunning && taskAction === 'domain'
                ? t('正在为新目标签发证书（若失败将自动回滚）… 已耗时 {s} 秒', { s: taskElapsed })
                : t(
                    '会先获取并校验新证书（失败则原配置零变动）；成功后节点将重置为 1 个默认 Hysteria2 并更换订阅链接，面板密码与端口保持不变。'
                  )}
          </p>

          <button
            type="button"
            disabled={taskRunning || modeBusy || domainBusy || state.pending_count > 0}
            onClick={handleDomainSubmit}
            className="sg-btn-primary sg-btn-md shrink-0"
          >
            {domainBusy || (taskRunning && taskAction === 'domain') ? (
              <Spinner size={14} />
            ) : (
              <RefreshCw size={14} />
            )}
            {domainBusy || (taskRunning && taskAction === 'domain') ? t('更换中…') : t('开始更换')}
          </button>
        </div>
      </section>
    </div>
  )
}
