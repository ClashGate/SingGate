import { useEffect, useRef, useState } from 'react'
import { Check, Copy, Eye, EyeOff, ExternalLink, FileCode2, QrCode, RefreshCw, Server } from 'lucide-react'
import { Spinner } from '../components/Spinner'
import type { ClientState } from '../lib/types'

interface HomePageProps {
  state: ClientState
  busyKey: string
  copiedKey: string
  t: (k: string, params?: Record<string, string | number>) => string
  onCopy: (text: string, key: string) => void
  onOpenSubQr: () => void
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
  const [subRevealed, setSubRevealed] = useState(false)
  const [zbRevealed, setZbRevealed] = useState(false)
  const [secretRevealed, setSecretRevealed] = useState(false)
  const subBoxRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    setSubRevealed(false)
  }, [state.sub_url])

  useEffect(() => {
    setZbRevealed(false)
  }, [state.zb_url])

  useEffect(() => {
    setSecretRevealed(false)
  }, [state.clash_api_secret])

  useEffect(() => {
    const onPointerDown = (ev: PointerEvent) => {
      if (subRevealed && subBoxRef.current && !subBoxRef.current.contains(ev.target as Node)) {
        setSubRevealed(false)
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
  }, [subRevealed])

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
  const importURL =
    state.sub_import_url ||
    (state.sub_url
      ? `sing-box://import-remote-profile?url=${encodeURIComponent(state.sub_url)}#${encodeURIComponent(importName)}`
      : '')

  return (
    <div className="sg-home">
      <section id="sub-card" className="sg-home-sub sg-card sg-feature p-5 sm:p-6 flex flex-col gap-4">
        <div className="flex items-center justify-between gap-3 flex-wrap">
          <div className="flex items-center gap-2.5 flex-wrap">
            <span className="w-2.5 h-2.5 rounded-full bg-[var(--sg-live)]" />
            <h2 className="text-base font-bold tracking-tight">{t('订阅链接')}</h2>
            <span className="sg-pill is-live">{t('ACL4SSR 自动同步')}</span>
          </div>
          {state.sub_url && (
            <div className="flex items-center gap-2 flex-wrap">
              <button type="button" onClick={() => onCopy(state.sub_url, 'sub-url')} className="sg-btn-primary sg-btn-sm">
                {copiedKey === 'sub-url' ? <Check size={13} /> : <Copy size={13} />}
                {copiedKey === 'sub-url' ? t('已复制') : t('复制链接')}
              </button>
              <button type="button" onClick={onOpenSubQr} className="sg-btn-secondary sg-btn-sm">
                <QrCode size={13} />
                {t('二维码')}
              </button>
              <button
                type="button"
                disabled={state.custom_active || busyKey === '/api/reset-sub'}
                onClick={onRotateSub}
                className="sg-btn-secondary sg-btn-sm"
              >
                {busyKey === '/api/reset-sub' ? <Spinner size={13} /> : <RefreshCw size={13} />}
                {busyKey === '/api/reset-sub' ? t('更换中…') : t('更换链接')}
              </button>
              <a href={state.sub_url} target="_blank" rel="noopener noreferrer" className="sg-btn-secondary sg-btn-sm">
                <ExternalLink size={12} />
                {t('查看配置')}
              </a>
            </div>
          )}
        </div>

        <div>
          <p className="text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-muted)' }}>
            {t('导入 sing-box 客户端（SFA / SFI / SFM 等）即可使用')}
          </p>
          <div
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
            className="sg-input sg-secret-field px-3.5 py-2.5 font-mono text-xs flex items-center justify-between gap-3 cursor-pointer"
          >
            <span
              dir="ltr"
              className={`min-w-0 ${subRevealed ? 'break-all select-all' : 'truncate tracking-widest select-none'}`}
            >
              {!state.sub_url
                ? '/etc/singgate/client/singbox.json'
                : subRevealed
                  ? state.sub_url
                  : '••••••••••••••••••••••••••••••••••••'}
            </span>
            {state.sub_url && <span className="shrink-0 opacity-60">{subRevealed ? <EyeOff size={15} /> : <Eye size={15} />}</span>}
          </div>
          {state.sub_url && <span className="sr-only">{importURL}</span>}
        </div>

        <div className="mt-auto flex items-center justify-between gap-3 flex-wrap pt-0.5 text-xs" style={{ color: 'var(--sg-text-muted)' }}>
          <div className="flex items-center gap-1.5 min-w-0">
            <span className="shrink-0">{t('本地客户端备份：')}</span>
            <code dir="ltr" className="px-2.5 py-1 rounded-lg font-mono text-[11.5px] truncate sg-code">
              /etc/singgate/client/singbox.json
            </code>
          </div>
          <a href="/config/server.json" target="_blank" rel="noopener noreferrer" className="sg-btn-secondary sg-btn-sm">
            <FileCode2 size={12} />
            {t('服务端配置')}
          </a>
        </div>
      </section>

      <section id="zashboard-card" className="sg-home-zb sg-card p-5 sm:p-6 flex flex-col gap-4">
        <div className="flex items-center justify-between gap-3 flex-wrap">
          <div className="flex items-center gap-2.5 flex-wrap">
            <span className={`sg-live-dot ${state.zb_url ? 'is-ok' : 'is-warn'}`} />
            <h2 className="text-base font-bold tracking-tight">{t('Zashboard 控制面板')}</h2>
            <span className={`sg-pill ${state.zb_url ? 'is-live' : 'is-warn'}`}>{t('运行状态面板')}</span>
          </div>
          <div className="flex items-center gap-2 flex-wrap">
            {state.zb_url && (
              <a href={state.zb_url} target="_blank" rel="noopener noreferrer" className="sg-btn-primary sg-btn-sm">
                <ExternalLink size={13} />
                {t('打开 Zashboard')}
              </a>
            )}
            {state.zb_url && (
              <button type="button" onClick={() => onCopy(state.zb_url!, 'zb-url')} className="sg-btn-secondary sg-btn-sm">
                {copiedKey === 'zb-url' ? <Check size={13} /> : <Copy size={13} />}
                {copiedKey === 'zb-url' ? t('已复制') : t('复制地址')}
              </button>
            )}
            <a href="/config/server.json" target="_blank" rel="noopener noreferrer" className="sg-btn-secondary sg-btn-sm">
              <FileCode2 size={12} />
              {t('服务端配置')}
            </a>
          </div>
        </div>

        <div>
          <p className="text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-muted)' }}>
            {t('免填密钥直连地址 (HTTPS)')}
          </p>
          <div
            role="button"
            tabIndex={0}
            aria-expanded={zbRevealed}
            onClick={() => state.zb_url && setZbRevealed((v) => !v)}
            onBlur={() => setZbRevealed(false)}
            onKeyDown={(e) => {
              if (state.zb_url && (e.key === 'Enter' || e.key === ' ')) {
                e.preventDefault()
                setZbRevealed((v) => !v)
              }
            }}
            className="sg-input sg-secret-field px-3.5 py-2.5 font-mono text-xs flex items-center justify-between gap-3 cursor-pointer"
          >
            <span dir="ltr" className={`min-w-0 ${zbRevealed ? 'break-all select-all' : 'truncate tracking-widest select-none'}`}>
              {!state.zb_url ? '—' : zbRevealed ? state.zb_url : '••••••••••••••••••••••••••••••••••••'}
            </span>
            {state.zb_url && <span className="shrink-0 opacity-60">{zbRevealed ? <EyeOff size={15} /> : <Eye size={15} />}</span>}
          </div>
        </div>

        <div className="mt-auto flex flex-col sm:flex-row sm:items-center justify-between gap-2.5 pt-0.5">
          <div className="flex items-center gap-2 min-w-0">
            <span className="text-xs font-medium shrink-0" style={{ color: 'var(--sg-text-muted)' }}>
              {t('API 密钥 (Secret)：')}
            </span>
            <code
              role="button"
              tabIndex={0}
              aria-expanded={secretRevealed}
              onClick={() => state.clash_api_secret && setSecretRevealed((v) => !v)}
              onBlur={() => setSecretRevealed(false)}
              onKeyDown={(e) => {
                if (state.clash_api_secret && (e.key === 'Enter' || e.key === ' ')) {
                  e.preventDefault()
                  setSecretRevealed((v) => !v)
                }
              }}
              dir="ltr"
              className={`sg-input px-2.5 py-1 rounded-lg font-mono text-xs cursor-pointer ${secretRevealed ? 'break-all select-all' : 'tracking-widest select-none'}`}
            >
              {!state.clash_api_secret ? '—' : secretRevealed ? state.clash_api_secret : '••••••••••••'}
            </code>
          </div>
          {state.clash_api_secret && (
            <button
              type="button"
              onClick={() => onCopy(state.clash_api_secret!, 'clash-secret')}
              className="sg-btn-secondary sg-btn-sm shrink-0"
            >
              {copiedKey === 'clash-secret' ? <Check size={13} /> : <Copy size={13} />}
              {copiedKey === 'clash-secret' ? t('已复制') : t('复制密钥')}
            </button>
          )}
        </div>
      </section>

      <section id="host-info-card" className="sg-home-host sg-card p-5 sm:p-6 space-y-3.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2.5 min-w-0">
            <span className="sg-rail-icon is-blue"><Server size={15} /></span>
            <h2 className="text-base font-bold tracking-tight">{t('服务器信息')}</h2>
            {stackLabel && <span className="sg-pill">{stackLabel}</span>}
          </div>
          {(host.os_name || host.hostname) && (
            <span dir="ltr" className="text-xs truncate max-w-[240px]" style={{ color: 'var(--sg-text-muted)' }}>
              {host.os_name || host.hostname}
            </span>
          )}
        </div>
        <div className="space-y-2">
          {host.ipv4 && (
            <div className="sg-host-row">
              <span className="sg-host-key">IPv4</span>
              <span dir="ltr" className="sg-host-value font-mono truncate">{host.ipv4}</span>
            </div>
          )}
          {host.ipv6 && (
            <div className="sg-host-row">
              <span className="sg-host-key">IPv6</span>
              <span dir="ltr" className="sg-host-value font-mono truncate">{host.ipv6}</span>
            </div>
          )}
          <div className="sg-host-row">
            <span className="sg-host-key">{t('系统运行')}</span>
            <span className="sg-host-value tabular-nums">{fmtSysUptime(host.sys_uptime_s, t)}</span>
          </div>
        </div>
      </section>
    </div>
  )
}
