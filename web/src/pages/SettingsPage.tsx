import { copyText as copyToClipboard } from '../lib/clipboard'
import { useRef, useState } from 'react'
import { ChevronRight, Copy, RefreshCw } from 'lucide-react'
import { postApi } from '../lib/api'
import type { ClientState, ThemeMode } from '../lib/types'
import { Spinner } from '../components/Spinner'
import { SgButton, SgLinkButton } from '../components/AdaptiveControls'
import { GlassTabs } from '@/components/liquid-glass'
import { Switch as GlassSwitch } from '@/components/liquid-glass/controls/Switch'
import { useLiquidTheme } from '@/lib/theme-context'

interface SettingsPageProps {
  state: ClientState
  theme: ThemeMode
  busyKey: string
  upgrading: boolean
  t: (k: string, params?: Record<string, string | number>) => string
  tCode: (code: string) => string
  onOpenPasswordModal: () => void
  onChangeTheme: (next: ThemeMode) => void
  onSwitchChannel: (channel: 'stable' | 'test') => void
  onToggleAutoUpdate: (next: boolean) => void
  onUpdateCore: () => void
  onOpenAbout: () => void
  onStateChange: (next: ClientState) => void
  onNotify: (msg: string, ok?: boolean) => void
}

function Switch({
  checked,
  label,
  busy,
  onChange,
}: {
  checked: boolean
  label: string
  busy?: boolean
  onChange: (next: boolean) => void
}) {
  const liquid = useLiquidTheme()
  return liquid ? (
    <span className="inline-flex shrink-0" role="group" aria-label={label} title={label}>
      <GlassSwitch
        checked={checked}
        onChange={onChange}
        label=""
        size="sm"
        disabled={busy}
      />
    </span>
  ) : (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={busy}
      onClick={() => onChange(!checked)}
      className={`sg-switch shrink-0 ${checked ? 'is-on' : ''}`}
    >
      <span>{busy && <Spinner size={10} />}</span>
    </button>
  )
}

export function SettingsPage({
  state,
  theme,
  busyKey,
  upgrading,
  t,
  tCode,
  onOpenPasswordModal,
  onChangeTheme,
  onSwitchChannel,
  onToggleAutoUpdate,
  onUpdateCore,
  onOpenAbout,
  onStateChange,
  onNotify,
}: SettingsPageProps) {
  const liquid = useLiquidTheme()
  const testing = state.updates?.channel === 'test'
  const autoUpdate = !!state.settings.auto_update
  const mcpEnabled = !!state.settings.mcp_enabled
  const customEnabled = !!(state.custom_active || state.custom_server_enabled || state.settings.custom_server_enabled)
  const coreSlot = state.updates?.core
  const coreHasUpdate = !!coreSlot?.has_update && !upgrading
  const coreBusy = busyKey === 'core-update'
  const autoBusy = busyKey === '/api/settings'
  const [mcpBusy, setMcpBusy] = useState(false)
  const [customBusy, setCustomBusy] = useState(false)
  const [restoreBusy, setRestoreBusy] = useState(false)
  const fileRef = useRef<HTMLInputElement>(null)

  async function toggleMCP(next: boolean) {
    setMcpBusy(true)
    try {
      const res = await postApi('/api/settings', { mcp_enabled: next }, state.csrf)
      if (res.state) onStateChange(res.state)
      onNotify(res.ok ? t('操作成功') : t('操作失败'), res.ok)
    } catch {
      onNotify(t('操作失败'), false)
    } finally {
      setMcpBusy(false)
    }
  }

  async function toggleCustomServer(next: boolean) {
    setCustomBusy(true)
    try {
      const res = await postApi('/api/settings', { custom_server_enabled: next }, state.csrf)
      if (res.state) onStateChange(res.state)
      onNotify(res.ok ? t('操作成功') : t('操作失败'), res.ok)
    } catch {
      onNotify(t('操作失败'), false)
    } finally {
      setCustomBusy(false)
    }
  }

  async function resetMCPToken() {
    setMcpBusy(true)
    try {
      const res = await postApi('/api/mcp/reset-token', {}, state.csrf)
      if (res.state) onStateChange(res.state)
      onNotify(res.ok ? t('已重置 MCP 令牌') : t('操作失败'), res.ok)
    } catch {
      onNotify(t('操作失败'), false)
    } finally {
      setMcpBusy(false)
    }
  }

  async function handleRestoreFile(file: File | undefined) {
    if (!file) return
    if (!window.confirm(t('恢复备份会修改当前配置并重载内核，现有连接将中断。确认继续？'))) {
      if (fileRef.current) fileRef.current.value = ''
      return
    }
    setRestoreBusy(true)
    try {
      const buf = await file.arrayBuffer()
      const resp = await fetch('/api/backup/restore', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'X-CSRF-Token': state.csrf, 'Content-Type': 'application/gzip' },
        body: buf,
      })
      const data = await resp.json().catch(() => null)
      if (resp.ok && data?.ok && data.state) {
        onStateChange(data.state)
        onNotify(t('备份已恢复并生效'), true)
      } else if (data?.code && data.code !== 'bad_request') {
        onNotify(tCode(data.code), false)
      } else {
        onNotify(t('备份恢复失败，请检查文件格式与待应用草稿'), false)
      }
    } catch {
      onNotify(t('备份恢复失败，请检查文件格式与待应用草稿'), false)
    } finally {
      if (fileRef.current) fileRef.current.value = ''
      setRestoreBusy(false)
    }
  }

  async function copyText(val: string, msg: string) {
    const ok = await copyToClipboard(val)
    onNotify(ok ? msg : t('复制失败，请检查浏览器剪贴板权限'), ok)
  }

  return (
    <div id="settings-grid" className="grid grid-cols-1 lg:grid-cols-2 gap-4 items-stretch">
      <section id="settings-password-card" className="sg-card flex min-h-[104px]">
        <button
          type="button"
          onClick={onOpenPasswordModal}
          className="w-full p-5 sm:p-6 text-start rounded-2xl transition-colors hover:bg-[var(--sg-surface-hover)] flex items-center justify-between gap-4"
        >
          <span className="min-w-0 block">
            <span className="block text-base font-bold tracking-tight">{t('修改面板密码')}</span>
            <span className="block text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('更新管理员账号 admin 的登录密码，修改后当前会话保持有效')}
            </span>
          </span>
          <span className="sg-btn-secondary sg-btn-sm shrink-0">
            {t('修改')}
            <ChevronRight size={14} />
          </span>
        </button>
      </section>

      <section className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[104px]">
        <div className="flex items-center justify-between gap-4">
          <div className="min-w-0">
            <h2 className="text-base font-bold tracking-tight">{t('自动更新')}</h2>
            <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('打开后每周自动更新面板，同时更新 sing-box 内核')}
            </p>
          </div>
          <Switch checked={autoUpdate} label={t('自动更新')} busy={autoBusy} onChange={onToggleAutoUpdate} />
        </div>
      </section>

      <section id="settings-core-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[104px]">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="min-w-0">
            <h2 className="text-base font-bold tracking-tight flex items-center gap-2 flex-wrap">
              {t('内核版本')}
              {coreHasUpdate && coreSlot?.latest && <span className="sg-pill is-warn">{t('有新版本 {v}', { v: `v${coreSlot.latest}` })}</span>}
            </h2>
            <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              <bdi dir="ltr" className="font-mono font-semibold">{state.core_version ? `sing-box v${state.core_version}` : '—'}</bdi>
              {' · '}
              {t('更新时连接会短暂中断')}
            </p>
          </div>
          <SgButton
            tone={coreHasUpdate ? 'primary' : 'secondary'}
            size="sm"
            disabled={coreBusy || upgrading}
            onClick={onUpdateCore}
            className="shrink-0"
            icon={coreBusy ? <Spinner size={13} /> : <RefreshCw size={13} />}
          >
            {coreBusy ? t('更新内核中…') : t('更新内核')}
          </SgButton>
        </div>
      </section>

      <section className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[104px]">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="min-w-0">
            <h2 className="text-base font-bold tracking-tight">{t('皮肤')}</h2>
            <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('仅改变面板外观，保存在当前浏览器')}
            </p>
          </div>
          {liquid ? (
            <GlassTabs
              aria-label={t('皮肤')}
              value={theme}
              onValueChange={onChangeTheme}
              options={[
                { value: 'default', label: t('默认') },
                { value: 'dark', label: t('深色') },
                { value: 'liquid', label: t('玻璃') },
              ]}
            />
          ) : (
          <div role="radiogroup" aria-label={t('皮肤')} className="sg-segmented">
            {(['default', 'dark', 'liquid'] as ThemeMode[]).map((mode) => (
              <button
                key={mode}
                type="button"
                role="radio"
                aria-checked={theme === mode}
                onClick={() => onChangeTheme(mode)}
                className={theme === mode ? 'is-active' : ''}
              >
                {mode === 'dark' ? t('深色') : mode === 'liquid' ? t('玻璃') : t('默认')}
              </button>
            ))}
          </div>
          )}
        </div>
      </section>

      <section id="settings-custom-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[104px]">
        <div className="flex items-center justify-between gap-4">
          <div className="min-w-0">
            <h2 className="text-base font-bold tracking-tight flex items-center gap-2 flex-wrap">
              {t('自定义服务端')}
              <span className="sg-pill is-warn">{t('高级功能')}</span>
            </h2>
            <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('高级功能，打开后可自由编辑 sing-box 服务端配置')}
            </p>
          </div>
          <Switch
            checked={customEnabled}
            label={t('自定义服务端')}
            busy={customBusy}
            onChange={(next) => void toggleCustomServer(next)}
          />
        </div>
      </section>

      <section id="settings-mcp-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center gap-3 min-h-[104px]">
        <div className="flex items-center justify-between gap-4">
          <div className="min-w-0">
            <h2 className="text-base font-bold tracking-tight">{t('MCP 接口')}</h2>
            <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('通过 JSON-RPC（POST /mcp）让 AI 客户端管理面板，默认关闭')}
            </p>
          </div>
          <Switch checked={mcpEnabled} label={t('MCP 接口')} busy={mcpBusy} onChange={(next) => void toggleMCP(next)} />
        </div>
        {mcpEnabled && state.settings.mcp_token && (
          <div className="flex flex-wrap items-center gap-2 pt-1 text-xs">
            <code dir="ltr" className="sg-code px-2.5 py-1 rounded-lg font-mono truncate max-w-full">
              {state.panel_url}/mcp
            </code>
            <SgButton
              tone="secondary"
              size="sm"
              onClick={() => copyText(state.settings.mcp_token!, t('已复制 MCP 令牌'))}
              icon={<Copy size={12} />}
            >
              {t('复制令牌')}
            </SgButton>
            <SgButton
              tone="secondary"
              size="sm"
              disabled={mcpBusy}
              onClick={() => void resetMCPToken()}
              icon={<RefreshCw size={12} />}
            >
              {t('重置令牌')}
            </SgButton>
          </div>
        )}
      </section>

      <section id="settings-channel-card" className="sg-card p-5 sm:p-6 flex items-center justify-between gap-3 min-h-[104px]">
        <div className="min-w-0">
          <h2 className="text-base font-bold tracking-tight">{t('更新通道')}</h2>
          <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
            {testing ? t('测试版 · 面板与 sing-box') : t('正式版 · 面板与 sing-box')}
          </p>
        </div>
        <SgButton size="sm" disabled={!!busyKey || upgrading} onClick={() => onSwitchChannel(testing ? 'stable' : 'test')}>
          {testing ? t('切回正式版') : t('切换测试版')}
        </SgButton>
      </section>

      <section id="settings-backup-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[104px]">
        <div className="flex items-center justify-between gap-3">
          <div className="min-w-0">
            <h2 className="text-base font-bold tracking-tight">{t('备份与恢复')}</h2>
            <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('不含证书、密钥和集群身份')}
            </p>
          </div>
          <div className="flex gap-2 shrink-0">
            <SgLinkButton href="/api/backup" download="singgate-backup.json.gz" tone="secondary" size="sm">
              {t('导出')}
            </SgLinkButton>
            <input
              ref={fileRef}
              type="file"
              accept=".gz,.json.gz,application/gzip"
              className="hidden"
              onChange={(e) => void handleRestoreFile(e.target.files?.[0])}
            />
            <SgButton
              tone="secondary"
              size="sm"
              disabled={restoreBusy}
              onClick={() => fileRef.current?.click()}
              icon={restoreBusy ? <Spinner size={13} /> : undefined}
            >
              {restoreBusy ? t('恢复中…') : t('恢复')}
            </SgButton>
          </div>
        </div>
      </section>

      <section id="settings-about-card" className="sg-card lg:col-span-2 flex min-h-[104px]">
        <button
          type="button"
          onClick={onOpenAbout}
          className="w-full p-5 sm:p-6 text-start rounded-2xl transition-colors hover:bg-[var(--sg-surface-hover)] flex items-center justify-between gap-4"
        >
          <span className="min-w-0 flex items-center gap-3">
            <img src="/brand/singgate.svg" alt="" className="w-9 h-9 shrink-0" />
            <span className="block text-base font-bold tracking-tight">{t('关于 SingGate')}</span>
          </span>
          <span className="sg-btn-secondary sg-btn-sm shrink-0">
            <bdi dir="ltr">v{state.version}</bdi>
            <ChevronRight size={14} />
          </span>
        </button>
      </section>
    </div>
  )
}
