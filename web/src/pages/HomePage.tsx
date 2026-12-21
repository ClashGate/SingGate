import { useEffect, useRef, useState } from 'react'
import { Check, Copy, Eye, EyeOff, ExternalLink, QrCode, RefreshCw, Server, FileCode2 } from 'lucide-react'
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
  const subBoxRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    setSubRevealed(false)
  }, [state.sub_url])

  useEffect(() => {
    const onPointerDown = (ev: PointerEvent) => {
      if (subRevealed && subBoxRef.current && !subBoxRef.current.contains(ev.target as Node)) {
        setSubRevealed(false)
      }
    }
    const onVis = () => {
      if (document.hidden) setSubRevealed(false)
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

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-stretch">
      {/* Subscription card */}
      <section className="lg:col-span-7 sg-card p-5 sm:p-6 flex flex-col gap-4">
        <div className="flex items-center justify-between gap-3 flex-wrap">
          <div className="flex items-center gap-2.5 flex-wrap">
            <span className="w-2.5 h-2.5 rounded-full" style={{ background: 'var(--sg-live)' }} />
            <h2 className="text-[15px] font-semibold tracking-tight">{t('订阅链接')}</h2>
            <span
              className="px-2.5 py-0.5 text-[11px] font-semibold rounded-full border"
              style={{
                background: 'var(--sg-surface-muted)',
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-text-secondary)',
              }}
            >
              {t('sing-box 1.14 原生配置')}
            </span>
          </div>

          {state.sub_url && (
            <div className="flex items-center gap-2 flex-wrap">
              <button
                type="button"
                onClick={() => onCopy(state.sub_url, 'sub-url')}
                className="sg-btn-primary sg-btn-sm"
              >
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
            </div>
          )}
        </div>

        <div>
          <p className="text-xs mb-2" style={{ color: 'var(--sg-text-muted)' }}>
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
            className="sg-input px-3.5 py-2.5 font-mono text-xs flex items-center justify-between gap-3 cursor-pointer"
          >
            <span
              dir="ltr"
              className={`min-w-0 ${subRevealed ? 'break-all select-all' : 'truncate tracking-widest select-none'}`}
              style={{ color: subRevealed ? 'var(--sg-text)' : 'var(--sg-text-muted)' }}
            >
              {!state.sub_url
                ? '/etc/singgate/client/singbox.json'
                : subRevealed
                  ? state.sub_url
                  : '••••••••••••••••••••••••••••••••••••••••'}
            </span>
            {state.sub_url && (
              <span className="shrink-0" style={{ color: 'var(--sg-text-muted)' }}>
                {subRevealed ? <EyeOff size={15} /> : <Eye size={15} />}
              </span>
            )}
          </div>
        </div>

        <div className="mt-auto flex items-center justify-between gap-3 flex-wrap pt-1 text-xs" style={{ color: 'var(--sg-text-muted)' }}>
          <div className="flex items-center gap-1.5 min-w-0">
            <span className="shrink-0">{t('本地客户端备份：')}</span>
            <code
              dir="ltr"
              className="px-2 py-0.5 rounded-md font-mono text-[11.5px] truncate"
              style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
            >
              /etc/singgate/client/singbox.json
            </code>
          </div>
          <div className="flex items-center gap-2">
            {state.sub_url && (
              <a
                href={state.sub_url}
                target="_blank"
                rel="noopener noreferrer"
                className="sg-btn-secondary sg-btn-sm"
              >
                <ExternalLink size={12} />
                {t('查看配置')}
              </a>
            )}
            <a
              href="/config/server.json"
              target="_blank"
              rel="noopener noreferrer"
              className="sg-btn-secondary sg-btn-sm"
            >
              <FileCode2 size={12} />
              {t('服务端配置')}
            </a>
          </div>
        </div>
      </section>

      {/* Server info card */}
      <section className="lg:col-span-5 sg-card p-5 sm:p-6 flex flex-col gap-4">
        <div className="flex items-center justify-between gap-2 flex-wrap">
          <div className="flex items-center gap-2.5 min-w-0">
            <span
              className="w-7 h-7 rounded-lg flex items-center justify-center shrink-0"
              style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
            >
              <Server size={15} />
            </span>
            <h2 className="text-[15px] font-semibold tracking-tight">{t('服务器信息')}</h2>
            {stackLabel && (
              <span
                className="px-2 py-0.5 text-[11px] font-semibold rounded-full border"
                style={{
                  background: 'var(--sg-surface-muted)',
                  borderColor: 'var(--sg-border)',
                  color: 'var(--sg-text-secondary)',
                }}
              >
                {stackLabel}
              </span>
            )}
          </div>
          {(host.os_name || host.hostname) && (
            <span
              dir="ltr"
              className="text-xs truncate max-w-[200px]"
              style={{ color: 'var(--sg-text-muted)' }}
              title={host.os_name || host.hostname}
            >
              {host.os_name || host.hostname}
            </span>
          )}
        </div>

        <div className="space-y-2">
          {host.ipv4 && (
            <div
              className="flex items-center justify-between gap-3 px-3 py-2 rounded-xl border text-xs"
              style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
            >
              <span className="font-medium shrink-0" style={{ color: 'var(--sg-text-muted)' }}>
                IPv4
              </span>
              <span dir="ltr" className="font-mono font-semibold truncate">
                {host.ipv4}
              </span>
            </div>
          )}
          {host.ipv6 && (
            <div
              className="flex items-center justify-between gap-3 px-3 py-2 rounded-xl border text-xs"
              style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
            >
              <span className="font-medium shrink-0" style={{ color: 'var(--sg-text-muted)' }}>
                IPv6
              </span>
              <span dir="ltr" className="font-mono font-semibold truncate">
                {host.ipv6}
              </span>
            </div>
          )}
          <div
            className="flex items-center justify-between gap-3 px-3 py-2 rounded-xl border text-xs"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <span className="font-medium shrink-0" style={{ color: 'var(--sg-text-muted)' }}>
              {t('系统运行')}
            </span>
            <span className="font-semibold tabular-nums">{fmtSysUptime(host.sys_uptime_s, t)}</span>
          </div>
        </div>
      </section>

      {/* Zashboard card */}
      {state.zb_url && (
        <section className="lg:col-span-12 sg-card p-5 sm:p-6 flex flex-wrap items-center justify-between gap-4">
          <div className="min-w-0 space-y-1">
            <div className="flex items-center gap-2.5 flex-wrap">
              <h2 className="text-[15px] font-semibold tracking-tight">Zashboard</h2>
              <span
                className="px-2.5 py-0.5 text-[11px] font-semibold rounded-full border"
                style={{
                  background: 'var(--sg-surface-muted)',
                  borderColor: 'var(--sg-border)',
                  color: 'var(--sg-text-secondary)',
                }}
              >
                {t('运行状态面板')}
              </span>
            </div>
            <p className="text-xs" style={{ color: 'var(--sg-text-muted)' }}>
              {t('查看实时连接、内核日志、流量与分流规则（由 sing-box Clash API 提供）')}
            </p>
          </div>
          <div className="flex items-center gap-2 flex-wrap">
            <a
              href={state.zb_url}
              target="_blank"
              rel="noopener noreferrer"
              className="sg-btn-primary sg-btn-sm"
            >
              <ExternalLink size={13} />
              {t('打开 Zashboard')}
            </a>
            {state.clash_api_secret && (
              <button
                type="button"
                onClick={() => onCopy(state.clash_api_secret!, 'clash-secret')}
                className="sg-btn-secondary sg-btn-sm"
              >
                {copiedKey === 'clash-secret' ? <Check size={13} /> : <Copy size={13} />}
                {copiedKey === 'clash-secret' ? t('已复制') : t('复制 API 密钥')}
              </button>
            )}
          </div>
        </section>
      )}
    </div>
  )
}
