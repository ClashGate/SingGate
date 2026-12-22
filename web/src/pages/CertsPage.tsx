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
import { SgButton, SgInput, SgLinkButton, SgSelect } from '../components/AdaptiveControls'
import { Modal } from '../components/Modal'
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
  const currentTarget = (settings.domain || settings.server_ip || '').trim()

  const [selectedMode, setSelectedMode] = useState<CertMode>(settings.cert_mode)
  const [cfToken, setCfToken] = useState('')
  const [cfTokenDirty, setCfTokenDirty] = useState(false)
  const [showCfToken, setShowCfToken] = useState(false)
  const [busy, setBusy] = useState(false)
  const [hostModalOpen, setHostModalOpen] = useState(false)
  const [newDomain, setNewDomain] = useState('')
  const [newPanelUrl, setNewPanelUrl] = useState('')

  const [taskRunning, setTaskRunning] = useState(false)
  const [taskAction, setTaskAction] = useState('')
  const [taskElapsed, setTaskElapsed] = useState(0)
  const [failDetailOpen, setFailDetailOpen] = useState(false)
  const pollTimerRef = useRef<number | null>(null)

  useEffect(() => {
    setSelectedMode(settings.cert_mode)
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
        setHostModalOpen(false)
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

  const modeHostMismatch =
    (selectedMode === 'ip' && !currentHostIsIP) ||
    ((selectedMode === 'port' || selectedMode === 'dns') && currentHostIsIP)
  const hostTarget = newDomain.trim()
  const hostInputMissing = selectedMode !== 'ip' && hostTarget === ''
  const pendingBlocksChange = state.pending_count > 0

  const isTokenOnlyUpdate =
    !modeHostMismatch &&
    settings.cert_mode === 'dns' &&
    selectedMode === 'dns' &&
    cfTokenDirty &&
    cfToken.trim() !== ''

  const canSubmit =
    !taskRunning &&
    !busy &&
    (modeHostMismatch || isTokenOnlyUpdate || selectedMode !== settings.cert_mode || selectedMode === 'manual')

  const selectMode = (next: CertMode) => {
    setSelectedMode(next)
    const mismatch =
      (next === 'ip' && !currentHostIsIP) ||
      ((next === 'port' || next === 'dns') && currentHostIsIP)
    if (mismatch) {
      setNewDomain(next === 'ip' ? settings.server_ip || (currentHostIsIP ? currentTarget : '') : '')
    } else {
      setNewDomain('')
    }
  }

  const openHostChange = () => {
    if (selectedMode === 'ip') {
      setNewDomain(currentHostIsIP ? currentTarget : settings.server_ip || '')
    } else if (!modeHostMismatch) {
      setNewDomain(currentTarget)
    }
    setHostModalOpen(true)
  }

  const executeSubmit = async (changeTarget: boolean) => {
    setBusy(true)
    setNewPanelUrl('')
    try {
      if (!changeTarget && isTokenOnlyUpdate) {
        const res = await postApi('/api/cert/token', { cf_token: cfToken.trim() }, csrf)
        if (res.state) onStateUpdated(res.state)
        onShowToast(tCode(res.code || (res.ok ? 'ok' : 'internal_error'), res.params), res.ok, res.detail || '')
        setBusy(false)
        return
      }
      const res = changeTarget
        ? await postApi(
            '/api/cert/domain',
            {
              mode: selectedMode,
              domain: newDomain.trim(),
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
        startPolling(changeTarget ? 'domain' : 'mode')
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
    if (!modeHostMismatch) {
      void executeSubmit(false)
      return
    }
    openHostChange()
  }

  const confirmHostChange = () => {
    if (taskRunning || busy || hostInputMissing || pendingBlocksChange) return
    const target = newDomain.trim() || (selectedMode === 'ip' ? settings.server_ip || t('本机公网 IP') : '')
    onOpenConfirm({
      open: true,
      title: t('确认更换域名与证书'),
      message: t(
        '将尝试为「{target}」获取新证书（{mode}）。若失败，现有配置保持不变；若成功，节点将重置为 1 个默认 Hysteria2 节点并更换订阅链接（保留面板密码与端口）。',
        { target, mode: modeName(selectedMode) }
      ),
      confirmText: t('确认更换'),
      tone: 'warn',
      onConfirm: () => {
        setHostModalOpen(false)
        void executeSubmit(true)
      },
    })
  }

  const failureTimeText = failure?.at ? new Date(failure.at * 1000).toLocaleString() : ''
  const ipGuideTarget = settings.server_ip || t('本机公网 IP')
  const domainGuideTarget = (currentHostIsIP ? '' : domainDisplay) || t('你的域名')
  const manualGuideTarget = domainDisplay || t('当前目标地址')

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

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3.5">
          <div
            className="rounded-xl p-3.5 border min-w-0"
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
        <section id="cert-dns-form-card" className="sg-card p-5 sm:p-6 space-y-4 lg:col-span-6 min-w-0">
          <div>
            <h3 className="text-base font-bold tracking-tight">{t('切换证书模式')}</h3>
            <p className="text-xs leading-relaxed mt-1" style={{ color: 'var(--sg-text-muted)' }}>
              {t('切换自动证书模式后会立即重新申请；仅在 DNS 模式下更换 Token 不会重新申请证书。')}
            </p>
          </div>

          <div>
            <SgSelect
              id="cert-mode-select"
              name="cert_mode"
              label={t('目标续证模式')}
              value={selectedMode}
              disabled={taskRunning}
              onValueChange={(value) => selectMode(value as CertMode)}
              options={MODES.map((mode) => ({
                value: mode,
                label: `${modeName(mode)}${mode === settings.cert_mode ? ` · ${t('当前')}` : ''}`,
              }))}
            />
          </div>

          {!modeHostMismatch && (
            <SgButton
              tone="quiet"
              size="sm"
              onClick={openHostChange}
              icon={<ChevronDown size={13} />}
              iconPosition="end"
            >
              {t('更换目标地址')}
            </SgButton>
          )}

          {selectedMode === 'dns' && (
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
                  disabled={taskRunning}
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
              {settings.cert_mode === 'dns' && !modeHostMismatch && (
                <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                  {t('仅修改 Cloudflare API Token 不会重新签发证书，仅更新后续自动续期所用凭证。')}
                </p>
              )}
            </div>
          )}

          {taskRunning && (
            <p className="text-xs tabular-nums" style={{ color: 'var(--sg-text-muted)' }}>
              {taskAction === 'domain'
                ? t('正在为新目标签发证书（若失败将自动回滚）… 已耗时 {s} 秒', { s: taskElapsed })
                : t('正在签发并验证证书… 已耗时 {s} 秒', { s: taskElapsed })}
            </p>
          )}

          <SgButton
            tone="primary"
            size="md"
            className="w-full"
            disabled={!canSubmit}
            onClick={handleSubmit}
            icon={busy || taskRunning ? <Spinner size={14} /> : <RefreshCw size={14} />}
          >
            {busy || taskRunning
              ? t('处理中…')
              : isTokenOnlyUpdate
                ? t('更新 Cloudflare API Token')
                : selectedMode === 'manual'
                  ? settings.cert_mode === 'manual'
                    ? t('重新校验证书')
                    : t('校验并启用手动证书')
                  : modeHostMismatch
                    ? t('切换并签发证书')
                    : t('切换模式并签发证书')}
          </SgButton>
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
              <li>{t('上传至 /etc/singgate/certs/，命名为 fullchain.pem 与 privkey.pem（或 .crt / .key）。')}</li>
              <li>{t('点击左侧按钮校验并启用。到期前替换文件并点「重新校验证书」即可。')}</li>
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

      <Modal
        open={hostModalOpen}
        title={t('更换目标地址')}
        subtitle={
          modeHostMismatch
            ? t('填写新目标地址，与上方选择的证书模式一起切换。')
            : t('仅修改当前证书绑定的域名或公网 IP，证书模式保持不变。')
        }
        closeLabel={t('关闭')}
        onClose={() => { if (!taskRunning) setHostModalOpen(false) }}
      >
        <div className="space-y-4">
          {modeHostMismatch && (
            <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
              {selectedMode === 'ip'
                ? t('当前绑定的是域名，请填写要切换到的公网 IP。')
                : t('当前绑定的是 IP 地址，请填写要切换到的域名。')}
            </p>
          )}
          <div>
            <label
              htmlFor="cert-new-host"
              className="block text-xs font-semibold mb-1.5"
              style={{ color: 'var(--sg-text-secondary)' }}
            >
              {selectedMode === 'ip'
                ? t('目标公网 IP')
                : selectedMode === 'manual'
                  ? t('目标域名或公网 IP')
                  : t('目标域名')}
            </label>
            <SgInput
              id="cert-new-host"
              data-autofocus
              dir="ltr"
              type="text"
              value={newDomain}
              onChange={(event) => setNewDomain(event.target.value)}
              disabled={taskRunning}
              placeholder={
                selectedMode === 'ip'
                  ? settings.server_ip || t('输入服务器公网 IP')
                  : selectedMode === 'dns'
                    ? t('例如 node.example.com 或 *.example.com')
                    : t('例如 node.example.com')
              }
              className="w-full"
              inputClassName="font-mono"
            />
          </div>
          <p
            className="text-[11px] leading-relaxed"
            style={{ color: pendingBlocksChange ? 'var(--sg-danger)' : 'var(--sg-text-muted)' }}
          >
            {pendingBlocksChange
              ? t('存在未应用的节点草稿，请先点击顶部「应用配置」或「丢弃草稿」后再更换域名。')
              : t('会先获取并校验新证书（失败则原配置零变动）；成功后节点将重置为 1 个默认 Hysteria2 并更换订阅链接，面板密码与端口保持不变。')}
          </p>
          <div className="flex justify-end gap-2">
            <SgButton tone="secondary" size="md" disabled={taskRunning} onClick={() => setHostModalOpen(false)}>
              {t('取消')}
            </SgButton>
            <SgButton
              tone="primary"
              size="md"
              disabled={taskRunning || busy || hostInputMissing || pendingBlocksChange}
              onClick={confirmHostChange}
              icon={taskRunning ? <Spinner size={14} /> : <RefreshCw size={14} />}
            >
              {taskRunning ? t('处理中…') : t('切换并签发证书')}
            </SgButton>
          </div>
        </div>
      </Modal>
    </div>
  )
}
