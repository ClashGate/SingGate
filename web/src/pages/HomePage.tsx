import { Panel } from '../components/GlassPanel'
import { useEffect, useRef, useState } from 'react'
import { Check, Eye, EyeOff, Server } from 'lucide-react'
import { SgButton, SgLinkButton, SgTabs } from '../components/AdaptiveControls'
import { Spinner } from '../components/Spinner'
import type { ClientState } from '../lib/types'

export type SubscriptionFormat = 'singbox' | 'clash'

interface HomePageProps {
  state: ClientState
  busyKey: string
  copiedKey: string
  t: (k: string, params?: Record<string, string | number>) => string
  onCopy: (text: string, key: string) => void
  onOpenSubQr: (format: SubscriptionFormat) => void
  onRotateSub: () => void
}

function fmtSysUptime(sec: number, t: HomePageProps['t']): string {
  if (!Number.isFinite(sec) || sec < 0) return '—'
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  if (d > 0) return t('{d} 天 {h} 小时', { d, h })
  if (h > 0) return t('{h} 小时 {m} 分钟', { h, m })
  return t('{m} 分钟', { m: Math.max(1, m) })
}

export function HomePage({
  state,
  busyKey,
  copiedKey,
  t,
  onCopy,
  onOpenSubQr,
  onRotateSub,
}: HomePageProps) {
  const [subFormat, setSubFormat] = useState<SubscriptionFormat>('singbox')
  const [subRevealed, setSubRevealed] = useState(false)
  const [zbRevealed, setZbRevealed] = useState(false)
  const [secretRevealed, setSecretRevealed] = useState(false)
  const subBoxRef = useRef<HTMLDivElement>(null)
  const zbBoxRef = useRef<HTMLDivElement>(null)
  const secretBoxRef = useRef<HTMLElement>(null)

  const activeSubURL =
    subFormat === 'clash'
      ? state.clash_sub_url || (state.sub_url ? state.sub_url.replace(/\/singbox\.json$/, '/clash.yaml') : '')
      : state.sub_url
  const activeBackupPath =
    subFormat === 'clash' ? '/etc/singgate/client/clash.yaml' : '/etc/singgate/client/singbox.json'

  useEffect(() => {
    setSubRevealed(false)
  }, [activeSubURL, subFormat])

  useEffect(() => {
    setZbRevealed(false)
  }, [state.zb_url])

  useEffect(() => {
    setSecretRevealed(false)
  }, [state.clash_api_secret])

  useEffect(() => {
    const onPointerDown = (ev: PointerEvent) => {
      const target = ev.target as Node
      if (subRevealed && subBoxRef.current && !subBoxRef.current.contains(target)) {
        setSubRevealed(false)
      }
      if (zbRevealed && zbBoxRef.current && !zbBoxRef.current.contains(target)) {
        setZbRevealed(false)
      }
      if (secretRevealed && secretBoxRef.current && !secretBoxRef.current.contains(target)) {
        setSecretRevealed(false)
      }
    }
    const onVis = () => {
      if (document.hidden) {
        setSubRevealed(false)
        setZbRevealed(false)
        setSecretRevealed(false)
      }
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('visibilitychange', onVis)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('visibilitychange', onVis)
    }
  }, [subRevealed, zbRevealed, secretRevealed])

  const host = state.host_info
  const stackLabel =
    host.ip_stack === 'dual'
      ? t('双栈 IPv4 / IPv6')
      : host.ip_stack === 'ipv6'
        ? t('纯 IPv6')
        : host.ip_stack === 'ipv4'
          ? 'IPv4'
          : ''
  const importName = state.settings.domain || 'SingGate'
  const activeImportURL =
    subFormat === 'clash'
      ? state.clash_import_url ||
        (activeSubURL
          ? `clash://install-config?url=${encodeURIComponent(activeSubURL)}&name=${encodeURIComponent(importName)}`
          : '')
      : state.sub_import_url ||
        (activeSubURL
          ? `sing-box://import-remote-profile?url=${encodeURIComponent(activeSubURL)}#${encodeURIComponent(importName)}`
          : '')

  const clashUnsupportedCount =
    state.inbounds.filter((item) => !item.pending_delete && item.clash_compatible === false).length +
    (state.imported_nodes || []).filter((item) => item.clash_compatible === false).length
  const copySubKey = subFormat === 'clash' ? 'sub-url-clash' : 'sub-url-singbox'

  return (
    <div className="sg-home">
      <div className="sg-home-col">
        <Panel
          id="sub-card"
          className="sg-home-sub sg-card sg-surface-emerald rounded-2xl p-5 sm:p-6 flex flex-col gap-3.5"
        >
          <div className="flex items-center justify-between gap-3 flex-wrap">
            <div className="flex items-center gap-2.5 min-w-0">
              <span className="sg-subscription-dot" />
              <h2 className="text-base font-bold">{t('订阅链接')}</h2>
              <span className="sg-pill is-live">{t('ACL4SSR 自动同步')}</span>
            </div>
            <SgTabs
              ariaLabel={t('客户端格式')}
              value={subFormat}
              onValueChange={(v) => setSubFormat(v as SubscriptionFormat)}
              options={[
                { value: 'singbox', label: 'sing-box' },
                { value: 'clash', label: 'Clash' },
              ]}
            />
          </div>

          <div className="space-y-2.5">
            <p className="sg-card-label">
              {subFormat === 'clash'
                ? t('导入 Clash / Mihomo 客户端（Clash Verge / FlClash / Mihomo Party 等）即可使用')
                : t('导入 sing-box 客户端（SFA / SFI / SFM 等）即可使用')}
            </p>
            <div
              id="sub-url"
              ref={subBoxRef}
              role="button"
              tabIndex={0}
              aria-expanded={subRevealed}
              aria-label={t('点击显示或隐藏链接')}
              onClick={() => {
                const sel = window.getSelection?.()?.toString()
                if (subRevealed && sel) return
                setSubRevealed((v) => !v)
              }}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault()
                  setSubRevealed((v) => !v)
                }
              }}
              className="sg-secret-field px-3.5 py-2.5 rounded-xl font-mono text-xs flex items-center justify-between gap-3 cursor-pointer"
            >
              <span
                dir="ltr"
                className={`min-w-0 ${subRevealed ? 'break-all select-all' : 'truncate tracking-widest select-none'}`}
              >
                {!activeSubURL
                  ? activeBackupPath
                  : subRevealed
                    ? activeSubURL
                    : '••••••••••••••••••••••••••••••••'}
              </span>
              {activeSubURL && (
                <span className="sg-secret-eye">{subRevealed ? <EyeOff size={14} /> : <Eye size={14} />}</span>
              )}
            </div>
            {activeSubURL && <span className="sr-only">{activeImportURL}</span>}
            {activeSubURL && (
              <div className="sg-btn-row">
                <SgButton
                  tone="primary"
                  size="sm"
                  onClick={() => onCopy(activeSubURL, copySubKey)}
                  icon={copiedKey === copySubKey ? <Check size={13} /> : undefined}
                >
                  {copiedKey === copySubKey ? t('已复制') : t('复制链接')}
                </SgButton>
                <SgButton
                  id="sub-qr-btn"
                  tone="secondary"
                  size="sm"
                  onClick={() => onOpenSubQr(subFormat)}
                >
                  {t('二维码')}
                </SgButton>
                <SgLinkButton
                  href={activeSubURL}
                  target="_blank"
                  rel="noopener noreferrer"
                  tone="secondary"
                  size="sm"
                >
                  {t('查看配置')}
                </SgLinkButton>
                <SgButton
                  tone="secondary"
                  size="sm"
                  disabled={state.custom_active || busyKey === '/api/reset-sub'}
                  onClick={onRotateSub}
                  icon={busyKey === '/api/reset-sub' ? <Spinner size={13} /> : undefined}
                >
                  {busyKey === '/api/reset-sub' ? t('更换中…') : t('更换链接')}
                </SgButton>
              </div>
            )}
            {subFormat === 'clash' && clashUnsupportedCount > 0 && (
              <p className="text-xs" style={{ color: 'var(--sg-warn)' }}>
                {t('Clash 订阅会自动忽略 {n} 个不兼容节点（已在节点页标红）', { n: clashUnsupportedCount })}
              </p>
            )}
          </div>

          <div className="sg-card-label mt-auto pt-0.5 min-h-[28px] flex items-center gap-1.5 min-w-0">
            <span className="shrink-0">{t('本地客户端备份：')}</span>
            <code
              dir="ltr"
              title={activeBackupPath}
              className="sg-code min-w-0 truncate px-2.5 py-1 rounded-lg font-mono text-xs"
            >
              {activeBackupPath}
            </code>
          </div>
        </Panel>
      </div>

      <div className="sg-home-col">
        <Panel
          id="dashboard-card"
          className="sg-home-zb sg-card rounded-2xl p-5 sm:p-6 flex flex-col gap-3.5"
        >
          <div className="flex items-center justify-between gap-3 flex-wrap">
            <div className="flex items-center gap-2.5 min-w-0">
              <span className={`sg-live-dot ${state.zb_url ? 'is-ok' : 'is-warn'}`} />
              <h2 className="text-base font-bold">{t('sing-box 控制面板')}</h2>
              <span
                className={`sg-pill ${state.zb_url ? 'is-live' : 'is-warn'}`}
                title={t('运行状态面板')}
              >
                {state.zb_url ? t('运行中') : t('未运行')}
              </span>
            </div>
            <div className="sg-btn-row">
              {state.zb_url && (
                <SgLinkButton
                  href={state.zb_url}
                  target="_blank"
                  rel="noopener noreferrer"
                  tone="primary"
                  size="sm"
                >
                  {t('打开 sing-box-dashboard')}
                </SgLinkButton>
              )}
              {state.zb_url && (
                <SgButton
                  tone="secondary"
                  size="sm"
                  onClick={() => onCopy(state.zb_url!, 'zb-url')}
                  icon={copiedKey === 'zb-url' ? <Check size={13} /> : undefined}
                >
                  {copiedKey === 'zb-url' ? t('已复制') : t('复制地址')}
                </SgButton>
              )}
              <SgLinkButton
                href="/config/server.json"
                target="_blank"
                rel="noopener noreferrer"
                tone="secondary"
                size="sm"
              >
                {t('服务端配置')}
              </SgLinkButton>
            </div>
          </div>

          <div>
            <p className="sg-card-label mb-1.5">{t('免填密钥直连地址 (HTTPS)')}</p>
            <div
              id="zb-url"
              ref={zbBoxRef}
              role="button"
              tabIndex={0}
              aria-expanded={zbRevealed}
              onClick={() => {
                if (!state.zb_url) return
                const sel = window.getSelection?.()?.toString()
                if (zbRevealed && sel) return
                setZbRevealed((v) => !v)
              }}
              onKeyDown={(e) => {
                if (state.zb_url && (e.key === 'Enter' || e.key === ' ')) {
                  e.preventDefault()
                  setZbRevealed((v) => !v)
                }
              }}
              className="sg-secret-field px-3.5 py-2.5 rounded-xl font-mono text-xs flex items-center justify-between gap-3 cursor-pointer"
            >
              <span
                dir="ltr"
                className={`min-w-0 ${zbRevealed ? 'break-all select-all' : 'truncate tracking-widest select-none'}`}
              >
                {!state.zb_url
                  ? '—'
                  : zbRevealed
                    ? state.zb_url
                    : '••••••••••••••••••••••••••••••••'}
              </span>
              {state.zb_url && (
                <span className="sg-secret-eye">{zbRevealed ? <EyeOff size={14} /> : <Eye size={14} />}</span>
              )}
            </div>
          </div>

          <div className="mt-auto pt-0.5 min-h-[28px] flex flex-col sm:flex-row sm:items-center justify-between gap-2">
            <div className="flex items-center gap-2 min-w-0">
              <span className="sg-card-label shrink-0">{t('API 密钥 (Secret)：')}</span>
              <code
                id="zb-secret"
                ref={secretBoxRef}
                role="button"
                tabIndex={0}
                aria-expanded={secretRevealed}
                onClick={() => {
                  if (!state.clash_api_secret) return
                  const sel = window.getSelection?.()?.toString()
                  if (secretRevealed && sel) return
                  setSecretRevealed((v) => !v)
                }}
                onKeyDown={(e) => {
                  if (state.clash_api_secret && (e.key === 'Enter' || e.key === ' ')) {
                    e.preventDefault()
                    setSecretRevealed((v) => !v)
                  }
                }}
                dir="ltr"
                className={`sg-secret-chip font-mono text-xs cursor-pointer ${
                  secretRevealed ? 'break-all select-all' : 'tracking-widest select-none'
                }`}
              >
                {!state.clash_api_secret
                  ? '—'
                  : secretRevealed
                    ? state.clash_api_secret
                    : '••••••••••••'}
              </code>
            </div>
            {state.clash_api_secret && (
              <div className="flex items-center gap-2 shrink-0">
                <SgButton
                  tone="secondary"
                  size="sm"
                  onClick={() => onCopy(state.clash_api_secret!, 'clash-secret')}
                  icon={copiedKey === 'clash-secret' ? <Check size={13} /> : undefined}
                >
                  {copiedKey === 'clash-secret' ? t('已复制') : t('复制密钥')}
                </SgButton>
              </div>
            )}
          </div>
        </Panel>
      </div>

      <Panel
        id="host-info-card"
        className="sg-home-host sg-card rounded-2xl p-5 sm:p-6 space-y-3.5"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2.5 min-w-0">
            <span className="sg-rail-icon is-blue">
              <Server size={15} />
            </span>
            <h2 className="text-base font-bold tracking-tight">{t('服务器信息')}</h2>
            {stackLabel && <span className="sg-pill is-compact">{stackLabel}</span>}
          </div>
          {(host.os_name || host.hostname) && (
            <span dir="ltr" className="sg-card-label text-xs truncate min-w-0">
              {host.os_name || host.hostname}
            </span>
          )}
        </div>
        <div className="space-y-2">
          {host.ipv4 && (
            <div className="sg-host-row">
              <span className="sg-host-key">IPv4</span>
              <span dir="ltr" className="sg-host-value font-mono truncate">
                {host.ipv4}
              </span>
            </div>
          )}
          {host.ipv6 && (
            <div className="sg-host-row">
              <span className="sg-host-key">IPv6</span>
              <span dir="ltr" className="sg-host-value font-mono truncate">
                {host.ipv6}
              </span>
            </div>
          )}
          <div className="sg-host-row">
            <span className="sg-host-key">{t('系统运行')}</span>
            <span className="sg-host-value tabular-nums">{fmtSysUptime(host.sys_uptime_s, t)}</span>
          </div>
        </div>
      </Panel>
    </div>
  )
}
