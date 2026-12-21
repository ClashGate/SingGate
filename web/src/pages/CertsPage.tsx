import { useCallback, useEffect, useRef, useState } from 'react'
import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  ExternalLink,
  Eye,
  EyeOff,
  Info,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  Terminal,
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
  const statusTone = isMissing ? 'danger' : isExpiring ? 'warn' : 'live'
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
    <div className="space-y-5">
      {/* Certificate status overview card */}
      <section className="sg-card p-5 sm:p-6 space-y-5">
        <div className="flex items-center justify-between gap-3 flex-wrap">
          <div className="flex items-center gap-2.5 flex-wrap">
            {statusTone === 'live' ? (
              <ShieldCheck size={18} style={{ color: 'var(--sg-live)' }} />
            ) : (
              <ShieldAlert
                size={18}
                style={{ color: statusTone === 'warn' ? 'var(--sg-warn)' : 'var(--sg-danger)' }}
              />
            )}
            <h2 className="text-[15px] font-semibold tracking-tight">{t('HTTPS 证书状态')}</h2>
            <span
              className="px-2.5 py-0.5 text-xs font-semibold rounded-full border"
              style={
                statusTone === 'live'
                  ? {
                      background: 'var(--sg-live-bg)',
                      borderColor: 'var(--sg-live-border)',
                      color: 'var(--sg-live)',
                    }
                  : statusTone === 'warn'
                    ? {
                        background: 'var(--sg-warn-bg)',
                        borderColor: 'var(--sg-warn-border)',
                        color: 'var(--sg-warn)',
                      }
                    : {
                        background: 'var(--sg-danger-bg)',
                        borderColor: 'var(--sg-danger-border)',
                        color: 'var(--sg-danger)',
                      }
              }
            >
              {statusText}
            </span>
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
          <div
            className="rounded-xl p-3.5 border"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
              {cert.is_ip ? t('IP 地址') : t('域名')}
            </div>
            <div dir="ltr" className="mt-1.5 text-sm font-semibold font-mono break-all">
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
            <div className="mt-1.5 text-sm font-semibold">{modeLabel}</div>
          </div>

          <div
            className="rounded-xl p-3.5 border"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
              {t('颁发者')}
            </div>
            <div className="mt-1.5 text-sm font-semibold break-all">{cert.issuer || '—'}</div>
          </div>

          <div
            className="rounded-xl p-3.5 border"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
              {t('过期时间')}
            </div>
            <div dir="ltr" className="mt-1.5 text-sm font-semibold font-mono tabular-nums">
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
              className="mt-1.5 text-sm font-semibold tabular-nums"
              style={{ color: isExpiring ? 'var(--sg-warn)' : 'var(--sg-text)' }}
            >
              {days !== null ? t('{n} 天', { n: days }) : '—'}
            </div>
          </div>
        </div>
      </section>

      {/* Latest certificate failure notice (never shown in manual mode) */}
      {failure && (
        <section
          role="alert"
          className="rounded-2xl border p-4 sm:p-5 space-y-2.5 text-xs"
          style={{
            background: 'var(--sg-danger-bg)',
            borderColor: 'var(--sg-danger-border)',
          }}
        >
          <div className="flex items-start justify-between gap-3 flex-wrap">
            <div className="flex items-start gap-2.5 min-w-0">
              <AlertTriangle size={16} className="shrink-0 mt-0.5" style={{ color: 'var(--sg-danger)' }} />
              <div className="space-y-1 min-w-0">
                <div className="font-semibold" style={{ color: 'var(--sg-danger)' }}>
                  {t('上次证书签发失败（累计 {n} 次）', { n: failure.fails })}
                </div>
                <div style={{ color: 'var(--sg-text)' }}>{tCode(failure.code)}</div>
                {failureTimeText && (
                  <div className="font-mono tabular-nums" style={{ color: 'var(--sg-text-muted)' }}>
                    {failureTimeText}
                  </div>
                )}
              </div>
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
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-text-secondary)',
              }}
            >
              {failure.detail}
            </pre>
          )}
        </section>
      )}

      {/* Post domain-change banner with clickable new panel URL */}
      {newPanelUrl && (
        <section
          className="rounded-2xl border p-4 sm:p-5 flex items-center justify-between gap-3 flex-wrap text-xs"
          style={{
            background: 'var(--sg-live-bg)',
            borderColor: 'var(--sg-live-border)',
          }}
        >
          <div className="flex items-center gap-2.5 min-w-0">
            <CheckCircle2 size={16} className="shrink-0" style={{ color: 'var(--sg-live)' }} />
            <div className="space-y-0.5 min-w-0">
              <div className="font-semibold" style={{ color: 'var(--sg-live)' }}>
                {t('新证书已生效，请使用新地址访问面板')}
              </div>
              <div dir="ltr" className="font-mono break-all" style={{ color: 'var(--sg-text)' }}>
                {newPanelUrl}
              </div>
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
        </section>
      )}

      {/* Symmetric 2-column grid: Mode switch + contextual mode guide */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
        <section className="sg-card p-5 sm:p-6 flex flex-col justify-between gap-5">
          <div className="space-y-4">
            <h3 className="text-[15px] font-semibold tracking-tight">{t('切换证书模式')}</h3>

            <div className="grid grid-cols-2 gap-2" role="radiogroup" aria-label={t('切换证书模式')}>
              {MODES.map((m) => {
                const active = selectedMode === m
                return (
                  <button
                    key={m}
                    type="button"
                    role="radio"
                    aria-checked={active}
                    disabled={taskRunning}
                    onClick={() => setSelectedMode(m)}
                    className="h-10 px-3 rounded-xl text-xs font-semibold border transition-all flex items-center justify-between gap-1.5"
                    style={
                      active
                        ? {
                            background: 'var(--sg-accent)',
                            color: 'var(--sg-accent-fg)',
                            borderColor: 'transparent',
                          }
                        : {
                            background: 'var(--sg-surface-muted)',
                            color: 'var(--sg-text)',
                            borderColor: 'var(--sg-border)',
                          }
                    }
                  >
                    <span className="truncate">{modeName(m)}</span>
                    {m === settings.cert_mode && (
                      <span
                        className="text-[10px] px-1.5 py-0.5 rounded-full shrink-0"
                        style={
                          active
                            ? { background: 'rgba(255,255,255,0.2)', color: 'var(--sg-accent-fg)' }
                            : { background: 'var(--sg-surface)', color: 'var(--sg-text-muted)' }
                        }
                      >
                        {t('当前')}
                      </span>
                    )}
                  </button>
                )
              })}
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

          <div className="pt-2 flex items-center justify-between gap-3 flex-wrap">
            <span className="text-xs tabular-nums" style={{ color: 'var(--sg-text-muted)' }}>
              {taskRunning && taskAction === 'mode'
                ? t('正在签发并验证证书… 已耗时 {s} 秒', { s: taskElapsed })
                : ''}
            </span>
            <button
              type="button"
              disabled={!canSubmitMode}
              onClick={() => void handleModeSubmit()}
              className="sg-btn-primary sg-btn-md"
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
                    ? t('校验并启用手动证书')
                    : t('切换模式并签发证书')}
            </button>
          </div>
        </section>

        {/* Contextual mode guide card */}
        <section className="sg-card p-5 sm:p-6 space-y-3.5">
          <div className="flex items-center gap-2">
            <Info size={16} style={{ color: 'var(--sg-text-secondary)' }} />
            <h3 className="text-[15px] font-semibold tracking-tight">
              {t('{mode}说明', { mode: modeName(selectedMode) })}
            </h3>
          </div>

          <div className="space-y-2.5 text-xs leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
            {selectedMode === 'ip' && (
              <>
                <p>
                  {t(
                    '直接使用服务器公网 IP 向 Let’s Encrypt 申请 shortlived 短期证书（有效期约 6 天），无需购买域名。'
                  )}
                </p>
                <p>
                  {t(
                    '请确保云服务器安全组放行 TCP 80 端口且未被其他程序占用，sing-box 将全自动完成签发与续期。'
                  )}
                </p>
              </>
            )}

            {selectedMode === 'port' && (
              <>
                <p>
                  {t(
                    '通过 HTTP-01 验证单域名所有权（不支持 *.example.com 泛域名），证书有效期 90 天并自动续期。'
                  )}
                </p>
                <p>
                  {t('切换前请先将域名的 A / AAAA 记录解析到本机公网 IP，关闭 CDN 代理小云朵，并保持 TCP 80 放行。')}
                </p>
              </>
            )}

            {selectedMode === 'dns' && (
              <>
                <p>
                  {t(
                    '通过 Cloudflare DNS-01 接口自动验证域名，无需开放 80 端口，支持泛域名（*.example.com）及开启 CDN 代理的域名。'
                  )}
                </p>
                <ol className="list-decimal list-inside space-y-1">
                  <li>{t('登录 Cloudflare 控制台 → My Profile → API Tokens → Create Token')}</li>
                  <li>{t('选择「Edit zone DNS」模板，Zone Resources 指定目标域名')}</li>
                  <li>{t('复制生成的 Token 填入左侧输入框，保存前会自动校验权限')}</li>
                </ol>
              </>
            )}

            {selectedMode === 'manual' && (
              <>
                <p>
                  {t(
                    '当前为手动证书模式，不会自动续期。替换 /etc/singboxgate/certs/ 下的 fullchain.pem 与 privkey.pem 后面板将自动加载。'
                  )}
                </p>
                <p>
                  {t('请确保证书包含完整证书链、未过期，且与当前域名或 IP 匹配；更换新域名时可将新文件先放到 /etc/singboxgate/certs.new/。')}
                </p>
              </>
            )}

            <div
              className="pt-2.5 border-t text-xs"
              style={{ borderColor: 'var(--sg-border)', color: 'var(--sg-text-muted)' }}
            >
              {t(
                '证书由 sing-box 内核内置 ACME（certificate_providers）自动签发与续期，管理面板每 30 秒自动热加载最新证书，无需重启面板。'
              )}
            </div>
          </div>
        </section>
      </div>

      {/* Bottom Card: Change Domain / Switch IP <-> Domain */}
      <section className="sg-card p-5 sm:p-6 space-y-4">
        <div className="flex items-center justify-between gap-3 flex-wrap">
          <h3 className="text-[15px] font-semibold tracking-tight">{t('更换域名 / 切换 IP 与域名')}</h3>
          <span
            dir="ltr"
            className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg text-[11px] font-mono border"
            style={{
              background: 'var(--sg-surface-muted)',
              borderColor: 'var(--sg-border)',
              color: 'var(--sg-text-muted)',
            }}
          >
            <Terminal size={12} />
            singboxgate cert &lt;domain&gt;
          </span>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-12 gap-3.5 items-end">
          <div className="lg:col-span-4">
            <label className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
              {t('目标证书模式')}
            </label>
            <div className="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-2 gap-1.5">
              {MODES.map((m) => {
                const active = domainMode === m
                return (
                  <button
                    key={m}
                    type="button"
                    disabled={taskRunning}
                    onClick={() => selectDomainMode(m)}
                    className="h-9 px-2.5 rounded-xl text-xs font-semibold border transition-all truncate"
                    style={
                      active
                        ? {
                            background: 'var(--sg-accent)',
                            color: 'var(--sg-accent-fg)',
                            borderColor: 'transparent',
                          }
                        : {
                            background: 'var(--sg-surface-muted)',
                            color: 'var(--sg-text)',
                            borderColor: 'var(--sg-border)',
                          }
                    }
                  >
                    {modeName(m)}
                  </button>
                )
              })}
            </div>
          </div>

          <div className={domainMode === 'dns' ? 'lg:col-span-4' : 'lg:col-span-6'}>
            <label
              htmlFor="new-domain-input"
              className="block text-xs font-medium mb-1.5"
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
                className="block text-xs font-medium mb-1.5"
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

          {domainMode !== 'dns' && (
            <div className="lg:col-span-2 flex justify-end">
              <button
                type="button"
                disabled={taskRunning || modeBusy || domainBusy || state.pending_count > 0}
                onClick={handleDomainSubmit}
                className="sg-btn-primary sg-btn-md w-full"
              >
                {domainBusy || (taskRunning && taskAction === 'domain') ? (
                  <Spinner size={14} />
                ) : (
                  <RefreshCw size={14} />
                )}
                {domainBusy || (taskRunning && taskAction === 'domain') ? t('更换中…') : t('开始更换')}
              </button>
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

          {domainMode === 'dns' && (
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
          )}
        </div>
      </section>
    </div>
  )
}
