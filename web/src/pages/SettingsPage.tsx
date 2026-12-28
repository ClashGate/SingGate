import { Panel } from '../components/GlassPanel'
import { copyText as copyToClipboard } from '../lib/clipboard'
import { useRef, useState } from 'react'
import { Archive, ChartNoAxesColumn, Braces, Cable, ChevronRight, Copy, GitBranch, KeyRound, Palette, Radio, RotateCw } from 'lucide-react'
import { ApiError, postApi } from '../lib/api'
import type { ClientState, ThemeMode } from '../lib/types'
import { Modal, TaskDialog } from '../components/Modal'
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
  tCode: (code: string, params?: Record<string, string | number>) => string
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
  const autoBusy = busyKey === '/api/settings'
  const [mcpToken, setMcpToken] = useState('')
  const [confirmReset, setConfirmReset] = useState(false)
  const mcpURL = state.panel_url.replace(/\/$/, '') + '/mcp'
  const [mcpBusy, setMcpBusy] = useState(false)
  const [rcToken, setRcToken] = useState('')
  const [confirmRCReset, setConfirmRCReset] = useState(false)
  const rcURL = state.panel_url.replace(/\/$/, '') + '/singbox-api'
  const [rcBusy, setRcBusy] = useState(false)
  const [customBusy, setCustomBusy] = useState(false)
  const [restoreBusy, setRestoreBusy] = useState(false)
  const [pendingRestoreFile, setPendingRestoreFile] = useState<File | null>(null)
  const fileRef = useRef<HTMLInputElement>(null)

  function notifyFailure(error: unknown) {
    onNotify(error instanceof ApiError ? tCode(error.code, error.params) : t('请求失败，请刷新页面后重试'), false)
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
        onNotify(res.code ? tCode(res.code, res.params) : t('操作失败'), false)
        return
      }
      setConfirmReset(false)
      setMcpToken(action === 'disable' ? '' : (res.mcp_token ?? ''))
      if (!res.mcp_token) onNotify(t('操作成功'), true)
    } catch (error) {
      notifyFailure(error)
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
        onNotify(res.code ? tCode(res.code, res.params) : t('操作失败'), false)
        return
      }
      setConfirmRCReset(false)
      setRcToken(action === 'disable' ? '' : (res.remote_control_token ?? ''))
      if (!res.remote_control_token) onNotify(t('操作成功'), true)
    } catch (error) {
      notifyFailure(error)
    } finally {
      setRcBusy(false)
    }
  }

  async function toggleCustomServer(next: boolean) {
    setCustomBusy(true)
    try {
      const res = await postApi('/api/settings', { custom_server_enabled: next }, state.csrf)
      if (res.state) onStateChange(res.state)
      onNotify(res.ok ? t('操作成功') : res.code ? tCode(res.code, res.params) : t('操作失败'), res.ok)
    } catch (error) {
      notifyFailure(error)
    } finally {
      setCustomBusy(false)
    }
  }

  function handleRestoreFile(file: File | undefined) {
    if (!file) return
    setPendingRestoreFile(file)
  }

  function cancelRestoreFile() {
    setPendingRestoreFile(null)
    if (fileRef.current) fileRef.current.value = ''
  }

  async function confirmRestoreFile() {
    const file = pendingRestoreFile
    if (!file) return
    setPendingRestoreFile(null)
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
        onNotify(tCode(data.code, data.params), false)
      } else {
        onNotify(t('恢复失败，请核对配置模式、节点名称和端口，确认分流引用的出站在本机可用。'), false)
      }
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        onNotify(t('请求超时，请稍后刷新查看状态'), false)
      } else {
        onNotify(t('请求失败，请刷新页面后重试'), false)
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
      <TaskDialog title={t('设置')} closeLabel={t('关闭')} message={
        restoreBusy ? t('正在恢复备份…') : customBusy ? t('正在切换配置模式…')
          : mcpBusy && !confirmReset ? t('正在更新 MCP 设置…')
          : rcBusy && !confirmRCReset ? t('正在更新远程控制设置…') : ''
      } />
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
            {!liquid && <span className="sg-setting-description">{t('每周自动更新面板和 singbox 内核')}</span>}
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
            </h2>
            {!liquid && <span className="sg-setting-description">{t('开启后可直接编辑这份配置；关闭后由面板管理。切换不会改文件，也不会重载内核。')}</span>}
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
            {mcpEnabled && <SgButton size="sm" disabled={mcpBusy} onClick={() => setConfirmReset(true)}>{t('重置密钥')}</SgButton>}
            <Switch checked={mcpEnabled} label={t('MCP 接口')} busy={mcpBusy} onChange={(next) => void changeMCP(next ? 'enable' : 'disable')} />
          </div>
        </div>
      </Panel>

      <Modal progress={mcpBusy ? t('正在更新 MCP 设置…') : undefined} open={mcpEnabled && (confirmReset || !!mcpToken)} title={confirmReset ? t('重置 MCP 密钥？') : t('MCP 连接信息')}
        maxWidth={confirmReset ? 'max-w-md' : 'max-w-xl'} closeLabel={t('关闭')}
        onClose={() => {
          setMcpToken('')
          setConfirmReset(false)
        }}>
        {confirmReset ? (
          <>
            <p className="text-sm">{t('重置后旧密钥立即失效，请在客户端更新密钥。')}</p>
            <div className="mt-6 flex justify-end gap-3">
              <SgButton size="sm" onClick={() => setConfirmReset(false)}>{t('取消')}</SgButton>
              <SgButton size="sm" tone="danger" disabled={mcpBusy} onClick={() => void changeMCP('reset')}>{t('重置密钥')}</SgButton>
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
                <SgButton size="sm" className="shrink-0 whitespace-nowrap" onClick={() => void copyText(value, copied)} icon={<Copy size={13} />}>{copy}</SgButton>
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
            {!liquid && <span className="sg-setting-description">{t('允许官方 singbox 客户端连接并远程控制内核')}</span>}
          </div>
          <div className="flex items-center gap-4">
            {rcEnabled && <SgButton size="sm" disabled={rcBusy} onClick={() => setConfirmRCReset(true)}>{t('重置密钥')}</SgButton>}
            <Switch checked={rcEnabled} label={t('客户端远程控制')} busy={rcBusy} onChange={(next) => void changeRemoteControl(next ? 'enable' : 'disable')} />
          </div>
        </div>
      </Panel>

      <Modal progress={rcBusy ? t('正在更新远程控制设置…') : undefined} open={rcEnabled && (confirmRCReset || !!rcToken)} title={confirmRCReset ? t('重置远程控制密钥？') : t('客户端远程控制连接信息')}
        maxWidth={confirmRCReset ? 'max-w-md' : 'max-w-xl'} closeLabel={t('关闭')}
        onClose={() => {
          setRcToken('')
          setConfirmRCReset(false)
        }}>
        {confirmRCReset ? (
          <>
            <p className="text-sm">{t('重置后旧密钥立即失效，请在官方 singbox 客户端更新密钥。')}</p>
            <div className="mt-6 flex justify-end gap-3">
              <SgButton size="sm" onClick={() => setConfirmRCReset(false)}>{t('取消')}</SgButton>
              <SgButton size="sm" tone="danger" disabled={rcBusy} onClick={() => void changeRemoteControl('reset')}>{t('重置密钥')}</SgButton>
            </div>
          </>
        ) : rcToken && (
          <div className="sg-mcp-credentials space-y-4">
            <p className="text-sm text-[var(--sg-text-secondary)]">
              {t('在官方 singbox 客户端的远程控制设置中填入以下地址与密钥。密钥仅在此显示一次，请在关闭前妥善保存。')}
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
                <SgButton size="sm" className="shrink-0 whitespace-nowrap" onClick={() => void copyText(value, copied)} icon={<Copy size={13} />}>{copy}</SgButton>
              </div>
            ))}
            <div className="flex justify-end">
              <SgButton size="md" tone="primary" onClick={() => setRcToken('')}>{t('关闭')}</SgButton>
            </div>
          </div>
        )}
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
              onChange={(e) => handleRestoreFile(e.target.files?.[0])}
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

      <Modal
        open={!!pendingRestoreFile}
        title={t('备份与恢复')}
        maxWidth="max-w-sm"
        closeLabel={t('关闭')}
        onClose={cancelRestoreFile}
      >
        <div className="space-y-4">
          <p className="text-sm leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
            {t('恢复备份会修改当前配置并重载内核，现有连接将中断。确认继续？')}
          </p>
          <div className="flex justify-end gap-2 pt-1">
            <SgButton tone="secondary" size="sm" onClick={cancelRestoreFile}>
              {t('取消')}
            </SgButton>
            <SgButton tone="danger" size="sm" onClick={() => void confirmRestoreFile()}>
              {t('确认操作')}
            </SgButton>
          </div>
        </div>
      </Modal>

      <Panel id="settings-telemetry-card" className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[80px]">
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
