import { ArrowLeft, Boxes, ExternalLink, History, Sparkles } from 'lucide-react'
import type { ClientState, LangCode } from '../lib/types'

// About page (ClashGate 1.44 / 1.46): version, a short changelog and the project it is built on.
// CHANGELOG: newest first, one line per version, at most 8 entries; it must start with the current
// version (internal/config/guard_test.go). Add the new version on every release.
const CHANGELOG: Array<{ v: string; zh: string; en: string }> = [
  {
    v: '0.08',
    zh: '集群新增单向授权的只读成员节点清单、手动刷新和对方登录页入口。',
    en: 'Opt-in read-only member inventory, manual refresh and a shortcut to the member login page.',
  },
  {
    v: '0.07',
    zh: '支持两个公网 HTTPS 面板手动配对、检查健康状态和撤销授权。备份恢复和自定义服务端施工中，已有自定义配置可退出。',
    en: 'Manual HTTPS panel pairing, health checks and revocation. Backup and custom mode are under construction. Existing custom installations can exit.',
  },
  {
    v: '0.06',
    zh: '新增自定义服务端模式，支持脱敏 JSON 编辑、校验、配置隔离及恢复默认配置。',
    en: 'Custom server mode with a redacted JSON editor, validation, isolated changes and restoration of the original configuration.',
  },
  {
    v: '0.05',
    zh: '新增服务端与客户端分流草稿，支持策略组排序、域名与 IP 规则、内联规则集及默认出站。',
    en: 'Server and client routing drafts with ordered groups, domain and IP matches, inline rule sets and fallback selection.',
  },
  {
    v: '0.04',
    zh: '项目更名为 SingGate，新增服务端出站草稿、外部 HTTPS 订阅与手动刷新、节点转换页面。',
    en: 'Renamed to SingGate. Added server outbound drafts, external HTTPS subscriptions with manual refresh, and a node converter.',
  },
  {
    v: '0.03',
    zh: '新增面板检查更新与一键升级、sing-box 内核一键更新（自动尝试其他构建，失败可回滚）、每周自动更新开关与关于页面；设置页按 ClashGate 调整顺序',
    en: 'Panel update check and one-click upgrade, one-click sing-box core update (tries other builds, rolls back on failure), weekly auto update and an About page; Settings reordered like ClashGate',
  },
  {
    v: '0.02',
    zh: '新增 NaiveProxy、Snell v6、ShadowTLS v3、VMess + WS、Mixed 入站；HTTPS 证书页支持切换证书模式、更换域名 / IP、单独更新 Cloudflare Token 并显示失败原因',
    en: 'NaiveProxy, Snell v6, ShadowTLS v3, VMess + WS and Mixed inbounds; the certificate page switches modes, changes the domain / IP, updates the Cloudflare token alone and shows failure reasons',
  },
  {
    v: '0.01',
    zh: '首个版本：一键安装（IP / 端口 / Cloudflare DNS / 手动证书）、Hysteria2 / TUIC / AnyTLS 节点、草稿与应用配置、sing-box 订阅与二维码、浅色 / 深色皮肤与中英双语',
    en: 'First release: one-click install (IP / port / Cloudflare DNS / manual certificates), Hysteria2 / TUIC / AnyTLS nodes, drafts with Apply, sing-box subscription and QR codes, light / dark skins, Chinese and English',
  },
]

interface AboutPageProps {
  state: ClientState
  lang: LangCode
  t: (k: string, params?: Record<string, string | number>) => string
  onBack: () => void
}

export function AboutPage({ state, lang, t, onBack }: AboutPageProps) {
  const repoUrl = state.repo_url
  return (
    <div className="space-y-4">
      <section className="sg-card p-6 sm:p-8">
        <div className="flex items-start justify-between gap-4 flex-wrap">
          <div className="flex items-center gap-4 min-w-0">
            <div
              className="w-14 h-14 rounded-2xl flex items-center justify-center font-mono text-base font-bold shrink-0"
              style={{ background: 'var(--sg-accent)', color: 'var(--sg-accent-fg)' }}
            >
              SG
            </div>
            <div className="min-w-0">
              <h2 className="text-xl sm:text-2xl font-bold tracking-tight">SingGate</h2>
              <p className="text-sm mt-1" style={{ color: 'var(--sg-text-secondary)' }}>
                {t('面向新手的一键 sing-box 代理服务端')}
              </p>
              <div className="flex flex-wrap items-center gap-2 mt-3">
                <span
                  dir="ltr"
                  className="px-2.5 py-0.5 text-[11px] font-mono font-semibold rounded-full"
                  style={{ background: 'var(--sg-accent)', color: 'var(--sg-accent-fg)' }}
                >
                  v{state.version}
                </span>
                {state.core_version && (
                  <span
                    dir="ltr"
                    className="px-2.5 py-0.5 text-[11px] font-mono font-medium rounded-full border"
                    style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)', color: 'var(--sg-text-secondary)' }}
                  >
                    sing-box {state.core_version}
                  </span>
                )}
                {repoUrl && (
                  <a
                    href={repoUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                    dir="ltr"
                    className="inline-flex items-center gap-1 px-2.5 py-0.5 text-[11px] font-medium rounded-full border transition-colors hover:bg-[var(--sg-surface-hover)]"
                    style={{ borderColor: 'var(--sg-border)', color: 'var(--sg-text-secondary)' }}
                  >
                    GitHub
                    <ExternalLink size={11} />
                  </a>
                )}
              </div>
            </div>
          </div>
          <button type="button" onClick={onBack} className="sg-btn-secondary sg-btn-sm shrink-0">
            <ArrowLeft size={13} />
            {t('返回设置')}
          </button>
        </div>
      </section>

      <section className="sg-card p-5 sm:p-6">
        <div className="flex items-center gap-2.5 mb-1">
          <History size={16} style={{ color: 'var(--sg-text-secondary)' }} />
          <h2 className="text-[15px] font-semibold tracking-tight">{t('更新日志')}</h2>
        </div>
        <p className="text-xs mb-4" style={{ color: 'var(--sg-text-muted)' }}>
          {t('最近的重要更新')}
        </p>
        <ol className="space-y-2.5">
          {CHANGELOG.map((item) => {
            const current = item.v === state.version
            return (
              <li
                key={item.v}
                className="flex items-start gap-3 rounded-xl px-3.5 py-3 border"
                style={{
                  background: current ? 'var(--sg-accent-soft)' : 'var(--sg-surface-muted)',
                  borderColor: current ? 'var(--sg-accent)' : 'var(--sg-border)',
                }}
              >
                <span dir="ltr" className="font-mono text-xs font-bold tabular-nums shrink-0 pt-0.5 w-11">
                  v{item.v}
                </span>
                <span className="text-xs leading-relaxed sg-wrap flex-1" style={{ color: 'var(--sg-text-secondary)' }}>
                  {lang === 'en' ? item.en : item.zh}
                </span>
                {current && (
                  <span
                    className="shrink-0 inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-semibold"
                    style={{ background: 'var(--sg-accent)', color: 'var(--sg-accent-fg)' }}
                  >
                    <Sparkles size={10} />
                    {t('当前版本')}
                  </span>
                )}
              </li>
            )
          })}
        </ol>
      </section>

      <section className="sg-card p-5 sm:p-6">
        <div className="flex items-center gap-2.5 mb-1">
          <Boxes size={16} style={{ color: 'var(--sg-text-secondary)' }} />
          <h2 className="text-[15px] font-semibold tracking-tight">{t('鸣谢')}</h2>
        </div>
        <p className="text-xs mb-4" style={{ color: 'var(--sg-text-muted)' }}>
          {t('建立在这些开源项目之上')}
        </p>
        <a
          href="https://github.com/SagerNet/sing-box"
          target="_blank"
          rel="noopener noreferrer"
          className="flex items-center justify-between gap-3 rounded-xl px-4 py-3 border transition-colors hover:bg-[var(--sg-surface-hover)]"
          style={{ borderColor: 'var(--sg-border)' }}
        >
          <span className="min-w-0">
            <span className="flex items-center gap-2">
              <span className="text-sm font-semibold">sing-box</span>
              <span dir="ltr" className="text-[11px] font-mono" style={{ color: 'var(--sg-text-muted)' }}>
                SagerNet/sing-box
              </span>
            </span>
            <span className="block text-xs mt-1 sg-wrap" style={{ color: 'var(--sg-text-secondary)' }}>
              {t('SingGate 的代理内核：入站、出站、分流与 HTTPS 证书都由它运行')}
            </span>
          </span>
          <ExternalLink size={14} className="shrink-0" style={{ color: 'var(--sg-text-muted)' }} />
        </a>
      </section>
    </div>
  )
}
