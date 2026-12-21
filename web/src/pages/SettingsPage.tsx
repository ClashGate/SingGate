import type { ReactNode } from 'react'
import { CalendarClock, ChevronRight, Cpu, Globe, Info, KeyRound, Moon, RefreshCw, Sun } from 'lucide-react'
import type { ClientState, LangCode, ThemeMode } from '../lib/types'
import { Spinner } from '../components/Spinner'

interface SettingsPageProps {
  state: ClientState
  theme: ThemeMode
  lang: LangCode
  busyKey: string
  upgrading: boolean
  t: (k: string, params?: Record<string, string | number>) => string
  onOpenPasswordModal: () => void
  onChangeTheme: (next: ThemeMode) => void
  onChangeLang: (next: LangCode) => void
  onToggleAutoUpdate: (next: boolean) => void
  onUpdateCore: () => void
  onOpenAbout: () => void
}

function CardIcon({ children }: { children: ReactNode }) {
  return (
    <span
      className="w-9 h-9 rounded-xl flex items-center justify-center shrink-0 mt-0.5"
      style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
    >
      {children}
    </span>
  )
}

// Card order follows ClashGate's Settings page: password, auto update, core version, skin, (language), about.
// ClashGate's update channel card is not copied: SingGate has one stable channel (no branch process yet).
export function SettingsPage({
  state,
  theme,
  lang,
  busyKey,
  upgrading,
  t,
  onOpenPasswordModal,
  onChangeTheme,
  onChangeLang,
  onToggleAutoUpdate,
  onUpdateCore,
  onOpenAbout,
}: SettingsPageProps) {
  const autoUpdate = !!state.settings.auto_update
  const coreSlot = state.updates?.core
  const coreHasUpdate = !!coreSlot?.has_update && !upgrading
  const coreBusy = busyKey === 'core-update'
  const autoBusy = busyKey === '/api/settings'

  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-4 items-stretch">
      {/* Password */}
      <section className="sg-card flex min-h-[100px]">
        <button
          type="button"
          onClick={onOpenPasswordModal}
          className="w-full p-5 sm:p-6 text-start rounded-2xl transition-colors hover:bg-[var(--sg-surface-hover)] flex items-center justify-between gap-4"
        >
          <span className="flex items-start gap-3 min-w-0">
            <CardIcon>
              <KeyRound size={16} />
            </CardIcon>
            <span className="min-w-0 block">
              <span className="block text-[15px] font-semibold tracking-tight">{t('修改面板密码')}</span>
              <span className="block text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('更新管理员账号 admin 的登录密码，修改后当前会话保持有效')}
              </span>
            </span>
          </span>
          <span className="sg-btn-secondary sg-btn-sm shrink-0">
            <span>{t('修改')}</span>
            <ChevronRight size={14} />
          </span>
        </button>
      </section>

      {/* Auto update (ClashGate: weekly, panel + core) */}
      <section className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[100px]">
        <div className="flex items-center justify-between gap-4">
          <div className="flex items-start gap-3 min-w-0">
            <CardIcon>
              <CalendarClock size={16} />
            </CardIcon>
            <div className="min-w-0">
              <h2 className="text-[15px] font-semibold tracking-tight">{t('自动更新')}</h2>
              <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('打开后每周自动更新面板，同时更新 sing-box 内核')}
              </p>
            </div>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={autoUpdate}
            aria-label={t('自动更新')}
            disabled={autoBusy}
            onClick={() => onToggleAutoUpdate(!autoUpdate)}
            className="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full border transition-colors disabled:opacity-60"
            style={{
              background: autoUpdate ? 'var(--sg-accent)' : 'var(--sg-surface-muted)',
              borderColor: autoUpdate ? 'transparent' : 'var(--sg-border-strong)',
            }}
          >
            <span
              className="inline-flex h-5 w-5 items-center justify-center rounded-full shadow transition-transform"
              style={{
                background: autoUpdate ? 'var(--sg-accent-fg)' : 'var(--sg-surface)',
                transform: autoUpdate ? 'translateX(21px)' : 'translateX(2px)',
              }}
            >
              {autoBusy && <Spinner size={11} />}
            </span>
          </button>
        </div>
      </section>

      {/* Core version */}
      <section className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[100px]">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-start gap-3 min-w-0">
            <CardIcon>
              <Cpu size={16} />
            </CardIcon>
            <div className="min-w-0">
              <h2 className="text-[15px] font-semibold tracking-tight flex items-center gap-2 flex-wrap">
                {t('内核版本')}
                <bdi dir="ltr" className="font-mono text-xs font-semibold" style={{ color: 'var(--sg-text-secondary)' }}>
                  {state.core_version ? `sing-box v${state.core_version}` : '—'}
                </bdi>
                {coreHasUpdate && coreSlot?.latest && (
                  <span
                    className="px-2 py-0.5 rounded-full text-[10px] font-semibold"
                    style={{ background: 'var(--sg-accent-soft)', color: 'var(--sg-accent)' }}
                  >
                    {t('有新版本 {v}', { v: `v${coreSlot.latest}` })}
                  </span>
                )}
              </h2>
              <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('更新时连接会短暂中断')}
              </p>
            </div>
          </div>
          <button
            type="button"
            disabled={coreBusy || upgrading}
            onClick={onUpdateCore}
            className={coreHasUpdate ? 'sg-btn-primary sg-btn-sm shrink-0' : 'sg-btn-secondary sg-btn-sm shrink-0'}
          >
            {coreBusy ? <Spinner size={13} /> : <RefreshCw size={13} />}
            {coreBusy ? t('更新内核中…') : t('更新内核')}
          </button>
        </div>
      </section>

      {/* Skin switcher: only 默认 (light) and 深色 (dark) */}
      <section className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[100px]">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-start gap-3 min-w-0">
            <CardIcon>{theme === 'dark' ? <Moon size={16} /> : <Sun size={16} />}</CardIcon>
            <div className="min-w-0">
              <h2 className="text-[15px] font-semibold tracking-tight">{t('外观皮肤')}</h2>
              <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('仅改变面板外观，保存在当前浏览器')}
              </p>
            </div>
          </div>

          <div
            role="radiogroup"
            aria-label={t('外观皮肤')}
            className="inline-flex rounded-xl p-1 border"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            {(['default', 'dark'] as ThemeMode[]).map((mode) => {
              const active = theme === mode
              return (
                <button
                  key={mode}
                  type="button"
                  role="radio"
                  aria-checked={active}
                  onClick={() => onChangeTheme(mode)}
                  className="px-3 py-1.5 rounded-lg text-xs font-semibold transition-all inline-flex items-center gap-1.5"
                  style={
                    active
                      ? { background: 'var(--sg-accent)', color: 'var(--sg-accent-fg)' }
                      : { color: 'var(--sg-text-secondary)' }
                  }
                >
                  {mode === 'dark' ? <Moon size={12} /> : <Sun size={12} />}
                  {mode === 'dark' ? t('深色') : t('默认')}
                </button>
              )
            })}
          </div>
        </div>
      </section>

      {/* Language switcher: 中文 / English */}
      <section className="sg-card p-5 sm:p-6 flex flex-col justify-center min-h-[100px]">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-start gap-3 min-w-0">
            <CardIcon>
              <Globe size={16} />
            </CardIcon>
            <div className="min-w-0">
              <h2 className="text-[15px] font-semibold tracking-tight">{t('界面语言')}</h2>
              <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('切换面板显示语言，保存在当前浏览器')}
              </p>
            </div>
          </div>

          <div
            role="radiogroup"
            aria-label={t('界面语言')}
            className="inline-flex rounded-xl p-1 border"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            {(
              [
                { code: 'zh' as LangCode, label: '中文' },
                { code: 'en' as LangCode, label: 'English' },
              ]
            ).map((opt) => {
              const active = lang === opt.code
              return (
                <button
                  key={opt.code}
                  type="button"
                  role="radio"
                  aria-checked={active}
                  onClick={() => onChangeLang(opt.code)}
                  className="px-3 py-1.5 rounded-lg text-xs font-semibold transition-all"
                  style={
                    active
                      ? { background: 'var(--sg-accent)', color: 'var(--sg-accent-fg)' }
                      : { color: 'var(--sg-text-secondary)' }
                  }
                >
                  {opt.label}
                </button>
              )
            })}
          </div>
        </div>
      </section>

      {/* Backup & MCP API (under construction) */}
      <section className="sg-card p-5 sm:p-6 flex items-center justify-between" aria-disabled="true">
        <h3 className="font-semibold">{t('备份与恢复')}</h3>
        <span className="text-sm opacity-70">{t('施工中')}</span>
      </section>
      <section className="sg-card p-5 sm:p-6 flex items-center justify-between" aria-disabled="true">
        <h3 className="font-semibold">{t('MCP API')}</h3>
        <span className="text-sm opacity-70">{t('施工中')}</span>
      </section>
      <section className="sg-card flex min-h-[100px]">
        <button
          type="button"
          onClick={onOpenAbout}
          className="w-full p-5 sm:p-6 text-start rounded-2xl transition-colors hover:bg-[var(--sg-surface-hover)] flex items-center justify-between gap-4"
        >
          <span className="flex items-start gap-3 min-w-0">
            <CardIcon>
              <Info size={16} />
            </CardIcon>
            <span className="min-w-0 block">
              <span className="block text-[15px] font-semibold tracking-tight">{t('关于 SingGate')}</span>
              <span className="block text-xs mt-1" dir="ltr" style={{ color: 'var(--sg-text-muted)' }}>
                v{state.version}
              </span>
            </span>
          </span>
          <ChevronRight size={16} className="shrink-0" style={{ color: 'var(--sg-text-muted)' }} />
        </button>
      </section>
    </div>
  )
}
