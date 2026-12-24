import { Panel } from '../components/GlassPanel'
import { copyText as copyToClipboard } from '../lib/clipboard'
import { useRef, useState } from 'react'
import { Archive, ChartNoAxesColumn, Braces, Cable, ChevronRight, Copy, GitBranch, Globe, KeyRound, Palette, Radio, RotateCw } from 'lucide-react'
import { postApi } from '../lib/api'
import type { ClientState, ThemeMode } from '../lib/types'
import { Modal } from '../components/Modal'
import { Spinner } from '../components/Spinner'
import { SgButton, SgInput, SgLinkButton } from '../components/AdaptiveControls'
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
  onOpenAbout: () => void
  onStateChange: (next: ClientState) => void
  onNotify: (msg: string, ok?: boolean) => void
}

function Switch({
  checked,
  label,
  busy,
  disabled = false,
  onChange,
}: {
  checked: boolean
  label: string
  busy?: boolean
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
        disabled={disabled || busy}
      />
    </div>
  ) : (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled || busy}
      onClick={() => onChange(!checked)}
      className={`sg-switch shrink-0 ${checked ? 'is-on' : ''} ${busy ? 'is-busy' : ''}`}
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
  onOpenAbout,
  onStateChange,
  onNotify,
}: SettingsPageProps) {
  const liquid = useLiquidTheme()
  const testing = state.updates?.channel === 'test'
  const autoUpdate = !!state.settings.auto_update
  const mcpEnabled = !!state.settings.mcp_enabled
  const rcEnabled = !!state.settings.remote_control_enabled
  const customEnabled = !!(state.custom_active || state.custom_server_enabled || state.settings.custom_server_enabled)
  const tsCfg = state.settings.tailscale
  const autoBusy = busyKey === '/api/settings'
  const [mcpToken, setMcpToken] = useState('')
  const [confirmReset, setConfirmReset] = useState(false)
  const mcpURL = state.panel_url.replace(/\/$/, '') + '/mcp'
  const [mcpBusy, setMcpBusy] = useState(false)
  const [rcToken, setRcToken] = useState('')
  const [confirmRCReset, setConfirmRCReset] = useState(false)
  const rcURL = state.panel_url.replace(/\/$/, '') + '/singbox-api'
  const [rcBusy, setRcBusy] = useState(false)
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
  const [customBusy, setCustomBusy] = useState(false)
  const [restoreBusy, setRestoreBusy] = useState(false)
  const fileRef = useRef<HTMLInputElement>(null)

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
    setTsDERPSTUN(tsCfg?.derp_enabled ? String(tsCfg.derp_stun_port ?? 0) : '3478')
    setTsOpen(true)
  }

  async function saveTailscale() {
    if (tsBusy) return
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
        derp_port: tsDERPPort.trim() ? Number(tsDERPPort.trim()) || 0 : 0,
        derp_stun_port: tsDERPSTUN.trim() ? Number(tsDERPSTUN.trim()) || 0 : 0,
      }
      if (tsAuthKey.trim() !== '') {
        payload.auth_key = tsAuthKey.trim()
      }
      const res = await postApi('/api/tailscale', payload, state.csrf, 45000)
      if (res.state) onStateChange(res.state)
      if (!res.ok) {
        onNotify(res.code ? tCode(res.code) : t('操作失败'), false)
        return
      }
      setTsOpen(false)
      onNotify(t('Tailscale 配置已生效'), true)
    } catch {
      onNotify(t('操作失败'), false)
    } finally {
      setTsBusy(false)
    }
  }

  async function changeMCP(action: 'enable' | 'disable' | 'reset') {
    if (mcpBusy) return
    setMcpBusy(true)
    try {
      const res = action === 'reset'
        ? await postApi('/api/mcp/reset-token', {}, state.csrf)
        : await postApi('/api/settings', { mcp_enabled: action === 'enable' }, state.csrf)
      if (res.state) onStateChange(res.state)
      if (!res.ok) {
        onNotify(t('操作失败'), false)
        return
      }
      setConfirmReset(false)
      setMcpToken(res.mcp_token ?? '')
      if (!res.mcp_token) onNotify(t('操作成功'), true)
    } catch {
      onNotify(t('操作失败'), false)
    } finally {
      setMcpBusy(false)
    }
  }

  async function changeRemoteControl(action: 'enable' | 'disable' | 'reset') {
    if (rcBusy) return
    setRcBusy(true)
    try {
      const res = action === 'reset'
        ? await postApi('/api/remote-control/reset-token', {}, state.csrf)
        : await postApi('/api/settings', { remote_control_enabled: action === 'enable' }, state.csrf)
      if (res.state) onStateChange(res.state)
      if (!res.ok) {
        onNotify(t('操作失败'), false)
        return
      }
      setConfirmRCReset(false)
      setRcToken(res.remote_control_token ?? '')
      if (!res.remote_control_token) onNotify(t('操作成功'), true)
    } catch {
      onNotify(t('操作失败'), false)
    } finally {
      setRcBusy(false)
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

  async function handleRestoreFile(file: File | undefined) {
    if (!file) return
    if (!window.confirm(t('恢复备份会修改当前配置并重载内核，现有连接将中断。确认继续？'))) {
      if (fileRef.current) fileRef.current.value = ''
      return
    }
    setRestoreBusy(true)
    const ctrl = new AbortController()
    const timer = window.setTimeout(() => ctrl.abort(), 120000)
    try {
      const buf = await file.arrayBuffer()
      const resp = await fetch('/api/backup/restore', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'X-CSRF-Token': state.csrf, 'Content-Type': 'application/gzip' },
        body: buf,
        signal: ctrl.signal,
      })
      const data = await resp.json().catch(() => null)
      if (resp.status === 401) {
        onNotify(tCode('session_expired'), false)
        return
      }
      if (resp.ok && data?.ok && data.state) {
        onStateChange(data.state)
        onNotify(t('备份已恢复并生效'), true)
      } else if (data?.code && data.code !== 'bad_request') {
        onNotify(tCode(data.code), false)
      } else {
        onNotify(t('备份恢复失败，请检查文件格式与待应用草稿'), false)
      }
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        onNotify(t('请求超时，请稍后刷新查看状态'), false)
      } else {
        onNotify(t('备份恢复失败，请检查文件格式与待应用草稿'), false)
      }
    } finally {
      window.clearTimeout(timer)
      if (fileRef.current) fileRef.current.value = ''
      setRestoreBusy(false)
    }
  }

  async function copyText(val: string, msg: string) {
    const ok = await copyToClipboard(val)
    onNotify(ok ? msg : t('复制失败，请检查浏览器剪贴板权限'), ok)
  }

  const channel: 'stable' | 'test' = testing ? 'test' : 'stable'

  return (
    <div id="settings-grid" className="grid grid-cols-1 lg:grid-cols-2 gap-4 items-stretch">
      <Panel id="settings-password-card" className="sg-card flex min-h-[80px]">
        <button
          type="button"
          onClick={onOpenPasswordModal}
          className="w-full p-5 sm:p-6 text-start rounded-2xl transition-colors hover:bg-[var(--sg-surface-hover)] flex items-center justify-between gap-4"
        >
          <span className="min-w-0 block">
            <span className="block text-base font-bold tracking-tight">{liquid && <KeyRound aria-hidden className="sg-setting-icon" />}{t('修改面板密码')}</span>
            {!liquid && <span className="sg-setting-description">{t('更改当前账号的登录密码')}</span>}
          </span>
          <span className="sg-setting-link sg-btn-secondary sg-btn-sm shrink-0">
            {t('修改')}
            <ChevronRight size={14} />
          </span>
        </button>
      </Panel>

      <Panel id="settings-channel-card" className="sg-card p-5 sm:p-6 flex flex-wrap items-center justify-between gap-4 min-h-[80px]">
        <div className="sg-setting-copy">
          <h2 className="text-base font-bold tracking-tight">{liquid && <GitBranch aria-hidden className="sg-setting-icon" />}{t('更新通道')}</h2>
          {!liquid && <span className="sg-setting-description">{t('测试版包含新功能，可能不稳定')}</span>}
        </div>
        {liquid ? (
          <GlassTabs
            aria-label={t('更新通道')}
            value={channel}
            onValueChange={(next) => {
              if (next !== channel && !busyKey && !upgrading) onSwitchChannel(next)
            }}
            options={[
              { value: 'stable', label: t('正式') },
              { value: 'test', label: t('测试') },
            ]}
          />
        ) : (
          <div role="radiogroup" aria-label={t('更新通道')} className="sg-segmented">
            {(['stable', 'test'] as const).map((next) => (
              <button
                key={next}
                type="button"
                role="radio"
                aria-checked={channel === next}
                disabled={!!busyKey || upgrading}
                onClick={() => {
                  if (next !== channel) onSwitchChannel(next)
                }}
                className={channel === next ? 'is-active' : ''}
              >
                {next === 'test' ? t('测试') : t('正式')}
              </button>
            ))}
          </div>
        )}
      </Panel>

      <Panel className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[80px]">
        <div className="flex items-center justify-between gap-4">
          <div className="sg-setting-copy">
            <h2 className="text-base font-bold tracking-tight">{liquid && <RotateCw aria-hidden className="sg-setting-icon" />}{t('自动更新')}</h2>
            {!liquid && <span className="sg-setting-description">{t('每周自动更新面板和 sing-box 内核')}</span>}
          </div>
          <Switch checked={autoUpdate} label={t('自动更新')} busy={autoBusy} onChange={onToggleAutoUpdate} />
        </div>
      </Panel>

      <Panel className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[80px]">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="sg-setting-copy">
            <h2 className="text-base font-bold tracking-tight">{liquid && <Palette aria-hidden className="sg-setting-icon" />}{t('皮肤')}</h2>
            {!liquid && <span className="sg-setting-description">{t('外观偏好仅保存在当前浏览器')}</span>}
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
      </Panel>

      <Panel id="settings-custom-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[80px]">
        <div className="flex items-center justify-between gap-4">
          <div className="sg-setting-copy">
            <h2 className="text-base font-bold tracking-tight flex items-center gap-2 flex-wrap">
              {liquid && <Braces aria-hidden className="sg-setting-icon" />}{t('自定义服务端')}
              <span className="sg-pill is-warn">{t('高级功能')}</span>
            </h2>
            {!liquid && <span className="sg-setting-description">{t('直接编辑 sing-box 服务端配置')}</span>}
          </div>
          <Switch
            checked={customEnabled}
            label={t('自定义服务端')}
            busy={customBusy}
            onChange={(next) => void toggleCustomServer(next)}
          />
        </div>
      </Panel>

      <Panel id="settings-mcp-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center gap-3 min-h-[80px]">
        <div className="flex items-center justify-between gap-4">
          <div className="sg-setting-copy">
            <h2 className="text-base font-bold tracking-tight">{liquid && <Cable aria-hidden className="sg-setting-icon" />}{t('MCP 接口')}</h2>
            {!liquid && <span className="sg-setting-description">{t('允许 AI 客户端通过 /mcp 管理面板')}</span>}
          </div>
          <div className="flex items-center gap-4">
            {mcpEnabled && <SgButton disabled={mcpBusy} onClick={() => setConfirmReset(true)}>{t('重置密钥')}</SgButton>}
            <Switch checked={mcpEnabled} label={t('MCP 接口')} busy={mcpBusy} onChange={(next) => void changeMCP(next ? 'enable' : 'disable')} />
          </div>
        </div>
      </Panel>

      <Modal open={mcpEnabled && (confirmReset || !!mcpToken)} title={confirmReset ? t('重置 MCP 密钥？') : t('MCP 连接信息')}
        maxWidth={confirmReset ? 'max-w-md' : 'max-w-xl'} closeLabel={t('关闭')}
        onClose={() => {
          setMcpToken('')
          setConfirmReset(false)
        }}>
        {confirmReset ? (
          <>
            <p className="text-sm">{t('重置后旧密钥立即失效，请在客户端更新密钥。')}</p>
            <div className="mt-6 flex justify-end gap-3">
              <SgButton onClick={() => setConfirmReset(false)}>{t('取消')}</SgButton>
              <SgButton tone="danger" disabled={mcpBusy} onClick={() => void changeMCP('reset')}>{t('重置密钥')}</SgButton>
            </div>
          </>
        ) : mcpToken && (
          <div className="sg-mcp-credentials space-y-4">
            <p className="text-sm text-[var(--sg-text-secondary)]">{t('密钥仅在此显示一次，请在关闭前妥善保存。')}</p>
            {[
              [t('MCP 地址'), mcpURL, t('复制地址'), t('已复制 MCP 地址')],
              [t('密钥'), mcpToken, t('复制密钥'), t('已复制 MCP 密钥')],
            ].map(([label, value, copy, copied]) => (
              <div key={label} className="sg-mcp-field flex items-center justify-between gap-4">
                <div className="min-w-0 flex-1">
                  <span className="block text-sm font-semibold">{label}</span>
                  <code dir="ltr" className="block mt-1 select-all break-all text-sm leading-relaxed">{value}</code>
                </div>
                <SgButton className="shrink-0 whitespace-nowrap" onClick={() => void copyText(value, copied)} icon={<Copy size={13} />}>{copy}</SgButton>
              </div>
            ))}
            <div className="flex justify-end">
              <SgButton size="md" tone="primary" onClick={() => setMcpToken('')}>{t('关闭')}</SgButton>
            </div>
          </div>
        )}
      </Modal>

      <Panel id="settings-remote-control-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center gap-3 min-h-[80px]">
        <div className="flex items-center justify-between gap-4">
          <div className="sg-setting-copy">
            <h2 className="text-base font-bold tracking-tight">{liquid && <Radio aria-hidden className="sg-setting-icon" />}{t('客户端远程控制')}</h2>
            {!liquid && <span className="sg-setting-description">{t('允许官方 sing-box 客户端连接并远程控制内核')}</span>}
          </div>
          <div className="flex items-center gap-4">
            {rcEnabled && <SgButton disabled={rcBusy} onClick={() => setConfirmRCReset(true)}>{t('重置密钥')}</SgButton>}
            <Switch checked={rcEnabled} label={t('客户端远程控制')} busy={rcBusy} onChange={(next) => void changeRemoteControl(next ? 'enable' : 'disable')} />
          </div>
        </div>
      </Panel>

      <Modal open={rcEnabled && (confirmRCReset || !!rcToken)} title={confirmRCReset ? t('重置远程控制密钥？') : t('客户端远程控制连接信息')}
        maxWidth={confirmRCReset ? 'max-w-md' : 'max-w-xl'} closeLabel={t('关闭')}
        onClose={() => {
          setRcToken('')
          setConfirmRCReset(false)
        }}>
        {confirmRCReset ? (
          <>
            <p className="text-sm">{t('重置后旧密钥立即失效，请在官方 sing-box 客户端更新密钥。')}</p>
            <div className="mt-6 flex justify-end gap-3">
              <SgButton onClick={() => setConfirmRCReset(false)}>{t('取消')}</SgButton>
              <SgButton tone="danger" disabled={rcBusy} onClick={() => void changeRemoteControl('reset')}>{t('重置密钥')}</SgButton>
            </div>
          </>
        ) : rcToken && (
          <div className="sg-mcp-credentials space-y-4">
            <p className="text-sm text-[var(--sg-text-secondary)]">
              {t('在官方 sing-box 客户端的远程控制设置中填入以下地址与密钥。密钥仅在此显示一次，请在关闭前妥善保存。')}
            </p>
            {[
              [t('远程控制地址'), rcURL, t('复制地址'), t('已复制远程控制地址')],
              [t('密钥'), rcToken, t('复制密钥'), t('已复制远程控制密钥')],
            ].map(([label, value, copy, copied]) => (
              <div key={label} className="sg-mcp-field flex items-center justify-between gap-4">
                <div className="min-w-0 flex-1">
                  <span className="block text-sm font-semibold">{label}</span>
                  <code dir="ltr" className="block mt-1 select-all break-all text-sm leading-relaxed">{value}</code>
                </div>
                <SgButton className="shrink-0 whitespace-nowrap" onClick={() => void copyText(value, copied)} icon={<Copy size={13} />}>{copy}</SgButton>
              </div>
            ))}
            <div className="flex justify-end">
              <SgButton size="md" tone="primary" onClick={() => setRcToken('')}>{t('关闭')}</SgButton>
            </div>
          </div>
        )}
      </Modal>

      <Panel id="settings-tailscale-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center gap-3 min-h-[80px]">
        <div className="flex items-center justify-between gap-4">
          <div className="sg-setting-copy">
            <h2 className="text-base font-bold tracking-tight flex items-center gap-2 flex-wrap">
              {liquid && <Globe aria-hidden className="sg-setting-icon" />}{t('Tailscale 组网')}
              {tsCfg?.enabled && <span className="sg-pill is-live">{t('已启用')}</span>}
              {tsCfg?.derp_enabled && <span className="sg-pill">DERP</span>}
            </h2>
            {!liquid && <span className="sg-setting-description">{t('配置 Exit Node 出口节点、Tailscale SSH 与自建 DERP 中继')}</span>}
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

      <Modal
        open={tsOpen}
        title={t('Tailscale 组网配置')}
        maxWidth="max-w-xl"
        closeLabel={t('关闭')}
        onClose={() => {
          if (!tsBusy) setTsOpen(false)
        }}
      >
        <div className="space-y-4">
          <div className="flex items-center justify-between gap-4">
            <div>
              <div className="text-sm font-semibold">{t('启用 Tailscale 节点')}</div>
              <p className="text-xs text-[var(--sg-text-secondary)]">{t('由 sing-box 内置运行，可作为 Exit Node 或启用 Tailscale SSH')}</p>
            </div>
            <Switch checked={tsEnabled} label={t('启用 Tailscale 节点')} onChange={setTsEnabled} />
          </div>

          {tsEnabled && (
            <div className="space-y-3 pt-1">
              <div>
                <label htmlFor="ts-auth-key" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('Tailscale Auth Key')}
                </label>
                <SgInput
                  id="ts-auth-key"
                  dir="ltr"
                  type="text"
                  value={tsAuthKey}
                  onChange={(e) => setTsAuthKey(e.target.value)}
                  placeholder={tsCfg?.has_auth_key ? t('已保存（留空保持不变）') : 'tskey-auth-...'}
                  autoComplete="off"
                  spellCheck={false}
                  className="w-full"
                  inputClassName="font-mono"
                />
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
                    placeholder={t('留空使用默认主机名')}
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
              <Switch checked={tsDERPEnabled} label={t('自建 DERP 中继服务')} onChange={setTsDERPEnabled} />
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
            <SgButton tone="secondary" size="md" disabled={tsBusy} onClick={() => setTsOpen(false)}>
              {t('取消')}
            </SgButton>
            <SgButton
              tone="primary"
              size="md"
              disabled={tsBusy}
              icon={tsBusy ? <Spinner size={14} /> : undefined}
              onClick={() => void saveTailscale()}
            >
              {tsBusy ? t('保存中…') : t('保存并应用')}
            </SgButton>
          </div>
        </div>
      </Modal>

      <Panel id="settings-backup-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[80px]">
        <div className="flex items-center justify-between gap-3">
          <div className="sg-setting-copy">
            <h2 className="text-base font-bold tracking-tight">{liquid && <Archive aria-hidden className="sg-setting-icon" />}{t('备份与恢复')}</h2>
            {!liquid && <span className="sg-setting-description">{t('导出或恢复配置，不含证书和集群身份')}</span>}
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
      </Panel>

      <Panel id="settings-telemetry-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center">
        <div className="flex items-center justify-between gap-4">
          <div className="sg-setting-copy">
            <h2 className="text-base font-bold tracking-tight">{liquid && <ChartNoAxesColumn aria-hidden className="sg-setting-icon" />}{t('匿名统计')}</h2>
            {!liquid && <span className="sg-setting-description">{t('暂未开放，不收集数据')}</span>}
          </div>
          <Switch checked={false} label={t('匿名统计')} disabled onChange={() => {}} />
        </div>
      </Panel>

      <Panel id="settings-about-card" className="sg-card flex min-h-[80px]">
        <button
          type="button"
          onClick={onOpenAbout}
          className="w-full p-5 sm:p-6 text-start rounded-2xl transition-colors hover:bg-[var(--sg-surface-hover)] flex items-center justify-between gap-4"
        >
          <span className="min-w-0 flex items-center gap-3">
            <img src="/brand/singgate.svg?record3" alt="" className="w-9 h-9 shrink-0" />
            <span className="block text-base font-bold tracking-tight">{t('关于 SingGate')}</span>
          </span>
          <span className="sg-setting-link sg-btn-secondary sg-btn-sm shrink-0">
            <bdi dir="ltr">v{state.version}</bdi>
            <ChevronRight size={14} />
          </span>
        </button>
      </Panel>
    </div>
  )
}
