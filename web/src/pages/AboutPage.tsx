import { ArrowLeft, ExternalLink, History, Link2 } from 'lucide-react'
import type { ClientState, LangCode } from '../lib/types'

// About page (ClashGate 1.44 / 1.46): version, a short changelog and the projects it is built on.
// CHANGELOG: newest first, one line per version, at most 8 entries; it must start with the current
// version (internal/config/guard_test.go). Add the new version on every release.
const CHANGELOG: Array<{ v: string; zh: string; en: string }> = [
  {
    v: '0.23',
    zh: '全面重做界面并补齐可用性：轻量 ACL4SSR 订阅、iOS sing-box 二维码导入、修复 Zashboard、出站与分流，节点转换退出界面，自定义服务端默认关闭。',
    en: 'Reworked the UI and fixed core workflows: lightweight ACL4SSR subscriptions, native iOS sing-box QR import, Zashboard, outbounds and routing, with custom server mode now opt-in.',
  },
  {
    v: '0.22',
    zh: '修复双向互联、成员移除、订阅刷新和集群内的自定义模式。同项目同步需验证目标密码。',
    en: 'Fixed two-way links, removal, subscription refresh and custom mode in clusters. Config sync checks the destination password.',
  },
  {
    v: '0.21',
    zh: '复用「添加已有面板」，通过地址和密码双向入群、生成出站和免登。',
    en: 'Add an existing panel by address and password to join both ways with server outbounds and quick sign-in.',
  },
  {
    v: '0.20',
    zh: '一次对接，自动显示对方集群成员并支持免登。',
    en: 'Connect once to discover and open other members of the linked cluster.',
  },
  {
    v: '0.19',
    zh: '集群支持与 ClashGate 双向对接、免登录打开及兼容节点导入。',
    en: 'Added two-way ClashGate connections, quick sign-in, and import of compatible nodes.',
  },
  {
    v: '0.18',
    zh: '开放受保护的自定义服务端编辑，并自动同步已导入的集群成员节点。',
    en: 'Enabled guarded custom server editing and automatic synchronization of imported cluster nodes.',
  },
  {
    v: '0.17',
    zh: '普通模式支持编辑节点草稿，安装脚本与发布包版本一致。',
    en: 'Added managed node draft editing and aligned the installer with release archives.',
  },
  {
    v: '0.16',
    zh: '将 VMess + TLS + WS 替换为更轻量的 VMess + TLS + HTTPUpgrade（适合 CDN 中转），并新增原版 Shadowsocks（aes-256-gcm）入站协议。',
    en: 'Replaced VMess + TLS + WS with VMess + TLS + HTTPUpgrade (lighter CDN transport) and added classic Shadowsocks (aes-256-gcm).',
  },
]

const CREDITS = [
  {
    name: 'sing-box',
    mark: 'SB',
    repo: 'SagerNet/sing-box',
    url: 'https://github.com/SagerNet/sing-box',
  },
  {
    name: 'sing-geosite',
    mark: 'GS',
    repo: 'SagerNet/sing-geosite',
    url: 'https://github.com/SagerNet/sing-geosite',
  },
  {
    name: 'Zashboard',
    mark: 'ZB',
    repo: 'Zephyruso/zashboard',
    url: 'https://github.com/Zephyruso/zashboard',
  },
]

interface AboutPageProps {
  state: ClientState
  lang: LangCode
  t: (k: string, params?: Record<string, string | number>) => string
  onBack: () => void
}

export function AboutPage({ state, lang, t, onBack }: AboutPageProps) {
  return (
    <div id="about-page" className="sg-about space-y-4">
      <section className="sg-about-hero sg-card p-6 sm:p-8">
        <div className="flex items-center gap-4 sm:gap-5">
          <img
            src="/brand/singgate-96.png"
            alt=""
            width="64"
            height="64"
            className="sg-about-logo w-16 h-16 rounded-2xl object-cover shrink-0"
          />
          <div className="min-w-0">
            <h2 className="text-xl sm:text-2xl font-bold tracking-tight">SingGate</h2>
            <p className="text-sm mt-1" style={{ color: 'var(--sg-text-secondary)' }}>
              {t('面向新手的一键 sing-box 代理服务端')}
            </p>
            <div className="flex flex-wrap items-center gap-2 mt-3">
              <span dir="ltr" className="sg-about-pill is-main">v{state.version}</span>
              {state.core_version && (
                <span dir="ltr" className="sg-about-pill font-mono">sing-box {state.core_version}</span>
              )}
              {state.repo_url && (
                <a
                  href={state.repo_url}
                  target="_blank"
                  rel="noopener noreferrer"
                  dir="ltr"
                  className="sg-about-pill is-link"
                >
                  GitHub
                  <ExternalLink size={12} />
                </a>
              )}
            </div>
          </div>
        </div>
        <button type="button" onClick={onBack} className="sg-about-back">
          <ArrowLeft size={14} />
          {t('返回设置')}
        </button>
      </section>

      <div className="grid grid-cols-1 lg:grid-cols-5 gap-4 items-start">
        <section className="sg-card p-5 sm:p-6 lg:col-span-3">
          <div className="flex items-center gap-2.5">
            <History size={16} style={{ color: 'var(--sg-text-secondary)' }} />
            <h3 className="text-base font-bold tracking-tight">{t('更新日志')}</h3>
          </div>
          <p className="text-xs mt-1" style={{ color: 'var(--sg-text-muted)' }}>
            {t('最近的重要更新')}
          </p>
          <ol className="sg-timeline mt-5">
            {CHANGELOG.map((item) => {
              const current = item.v === state.version
              return (
                <li key={item.v} className={`sg-timeline-item ${current ? 'is-current' : ''}`}>
                  <span className="sg-timeline-dot" aria-hidden="true" />
                  <div className="flex items-center gap-2">
                    <span dir="ltr" className="sg-timeline-ver">v{item.v}</span>
                    {current && <span className="sg-about-tag">{t('当前版本')}</span>}
                  </div>
                  <p className="text-sm mt-1 leading-relaxed sg-wrap" style={{ color: 'var(--sg-text-secondary)' }}>
                    {lang === 'en' ? item.en : item.zh}
                  </p>
                </li>
              )
            })}
          </ol>
        </section>

        <div className="space-y-4 lg:col-span-2">
          <section id="about-friends" className="sg-card p-5 sm:p-6">
            <div className="flex items-center gap-2.5">
              <Link2 size={16} style={{ color: 'var(--sg-text-secondary)' }} />
              <h3 className="text-base font-bold tracking-tight">{t('友链')}</h3>
            </div>
            <a
              href="https://github.com/ClashGate/ClashGate"
              target="_blank"
              rel="noopener noreferrer"
              className="sg-credit mt-4"
            >
              <span className="sg-credit-mark">CG</span>
              <span className="min-w-0 flex-1">
                <span className="flex items-center gap-1.5 text-sm font-bold">ClashGate <ExternalLink size={13} /></span>
                <span dir="ltr" className="block text-xs font-mono mt-0.5" style={{ color: 'var(--sg-text-muted)' }}>
                  github.com/ClashGate/ClashGate
                </span>
                <span className="block text-xs mt-1.5 leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('SingGate 的姊妹项目，使用 Mihomo 内核')}
                </span>
              </span>
            </a>
          </section>

          <section className="sg-card p-5 sm:p-6">
            <h3 className="text-base font-bold tracking-tight">{t('鸣谢')}</h3>
            <p className="text-xs mt-1" style={{ color: 'var(--sg-text-muted)' }}>
              {t('建立在这些开源项目之上')}
            </p>
            <div className="mt-4 space-y-3">
              {CREDITS.map((credit) => (
                <a key={credit.name} href={credit.url} target="_blank" rel="noopener noreferrer" className="sg-credit">
                  <span className="sg-credit-mark">{credit.mark}</span>
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-1.5 text-sm font-bold">
                      {credit.name}
                      <ExternalLink size={13} />
                    </span>
                    <span dir="ltr" className="block text-xs font-mono mt-0.5" style={{ color: 'var(--sg-text-muted)' }}>
                      github.com/{credit.repo}
                    </span>
                    <span className="block text-xs mt-1.5 leading-relaxed sg-wrap" style={{ color: 'var(--sg-text-secondary)' }}>
                      {credit.name === 'sing-box'
                        ? t('SingGate 的代理内核：入站、出站、分流与 HTTPS 证书都由它运行')
                        : credit.name === 'sing-geosite'
                          ? t('为订阅配置提供轻量的域名规则集')
                          : t('SingGate 的实时连接、流量与规则控制面板')}
                    </span>
                  </span>
                </a>
              ))}
            </div>
          </section>
        </div>
      </div>
    </div>
  )
}
