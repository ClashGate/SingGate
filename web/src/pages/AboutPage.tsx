import miSansLicense from '@luzixu/mi-sans/LICENSE.pdf?url'
import { Panel } from '../components/GlassPanel'
import { SgButton } from '../components/AdaptiveControls'
import { ArrowLeft, ExternalLink } from 'lucide-react'
import type { ClientState, LangCode } from '../lib/types'

// About page (ClashGate 1.44 / 1.46): version, a short changelog and the projects it is built on.
// CHANGELOG: newest first, one line per version, at most 8 entries; it must start with the current
// version (internal/config/guard_test.go). Add the new version on every release.
const CHANGELOG: Array<{ v: string; zh: string; en: string }> = [
  {
    v: '0.34',
    zh: '换上旋转唱片标志，重做桌面液态玻璃主题，通知移至右上角。开启 MCP 或重置密钥时，可在弹窗中分别复制地址和密钥。服务端分流按优先级展示规则。',
    en: 'A spinning record logo, refreshed desktop Glass theme and top-right notifications. Copy the MCP address and key separately when enabling MCP or resetting the key. Server routing rules appear in priority order.',
  },
  {
    v: '0.33',
    zh: '服务端分流精简为六组默认规则，支持导入远程 SRS 并从本地加载。优化待生效明细与滚动条。正式版和测试版共用递增版号。',
    en: 'Six default server routing groups, local copies of external SRS files, refined pending changes and scrollbars, and one version sequence for both channels.',
  },
  {
    v: '0.32',
    zh: '重绘登录页与音乐盒标志，加入山谷飞行场景和密码输入互动。优化桌面玻璃导航、证书操作指引和节点编辑表单。',
    en: 'A new illustrated sign-in page with a musical box, an animated valley flight and password gestures. Refined desktop Glass navigation, certificate guidance and node forms.',
  },
  {
    v: '0.31',
    zh: '新增正式与测试通道切换，面板和 sing-box 内核一起切换。精简备份与恢复卡片，分开换证与换址，防止换证误重置节点。',
    en: 'Switch the panel and sing-box together between stable and test releases. Compact backup controls and separate certificate and address changes help prevent unintended node resets.',
  },
  {
    v: '0.30',
    zh: '优化玻璃主题和手机导航。服务端分流支持搜索、直接选择首选出站和草稿冲突提示，修复新增规则会改变默认出站的问题。入站节点只保留复制链接，HTTPS 目标地址改为行内编辑。',
    en: 'Refined Glass and mobile navigation. Search server rules, pick a primary outbound and see draft conflicts. Adding a rule now preserves the default outbound. Inbound cards keep only Copy link, and HTTPS targets can be edited inline.',
  },
  {
    v: '0.29',
    zh: '重做玻璃皮肤，使用官方 WebGL2 液态玻璃控件；修复右上角语言切换；证书目标地址改为按需弹窗；移除服务端出站中误导性的本机节点复制入口，并加强订阅抓取与集群地址校验。',
    en: 'Rebuilt the Glass skin with the official WebGL2 controls, fixed the header language menu, moved certificate target changes into an on-demand dialog, removed the misleading local-node copy section from Server outbounds, and hardened subscription and peer address validation.',
  },
  {
    v: '0.28',
    zh: '彻底移除液态玻璃，恢复简洁的默认/深色界面；服务端分流改为规则列表与独立编辑弹窗，支持规则集搜索、默认出站和未保存保护；修复面板访问控制、证书回滚及更新错误处理。',
    en: 'Removed Liquid Glass and restored the compact default/dark UI. Rebuilt server routing with a rule list and editing dialog, searchable rule sets, explicit default outbounds and unsaved-change protection. Hardened panel access, certificate rollback and update error handling.',
  },
  {
    v: '0.25',
    zh: '证书目标修改合并进模式卡片；集群新增本机名称；服务端分流加入本地托管的常用 .srs；服务端出站改为分享链接优先，并补齐 NaiveProxy、Snell 等链接往返。',
    en: 'Merged target changes into the certificate mode card, added the cluster local name, served common server-routing .srs sets locally, and made server outbounds share-link first with NaiveProxy and Snell round trips.',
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
    name: 'sing-box-dashboard',
    mark: 'DB',
    repo: 'SagerNet/sing-box-dashboard',
    url: 'https://github.com/SagerNet/sing-box-dashboard',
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
      <Panel className="sg-about-hero sg-card p-6 sm:p-8">
        <div className="flex items-center gap-4 sm:gap-5">
          <img
            src="/brand/singgate.svg?record2"
            alt=""
            width="64"
            height="64"
            className="sg-about-logo w-16 h-16 shrink-0"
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
        <SgButton onClick={onBack} className="sg-about-back" icon={<ArrowLeft size={14} />}>
          {t('返回设置')}
        </SgButton>
      </Panel>

      <div className="grid grid-cols-1 lg:grid-cols-5 gap-4 items-start">
        <Panel className="sg-card p-5 sm:p-6 lg:col-span-3">
          <h3 className="text-base font-bold tracking-tight">{t('更新日志')}</h3>
          <p className="text-xs mt-1" style={{ color: 'var(--sg-text-muted)' }}>
            {t('最近的重要更新')}
          </p>
          <ol className="sg-timeline mt-5">
            {CHANGELOG.map((item, index) => {
              const hasCurrent = CHANGELOG.some((entry) => entry.v === state.version)
              const current = item.v === state.version || (index === 0 && !hasCurrent)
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
        </Panel>

        <div className="space-y-4 lg:col-span-2">
          <Panel id="about-friends" className="sg-card p-5 sm:p-6">
            <h3 className="text-base font-bold tracking-tight">{t('友链')}</h3>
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
          </Panel>

          <Panel className="sg-card p-5 sm:p-6">
            <h3 className="text-base font-bold tracking-tight">{t('鸣谢')}</h3>
            <p className="text-xs mt-1" style={{ color: 'var(--sg-text-muted)' }}>
              {t('建立在这些开源项目之上')}
            </p>
            <div className="mt-4 space-y-3">
              <a className="sg-credit text-sm" href={miSansLicense} target="_blank" rel="noopener noreferrer">
                <span className="sg-credit-mark">Aa</span>
                <span>
                  <span className="flex items-center gap-1.5 font-bold">MiSans VF <ExternalLink size={13} /></span>
                  <span className="block text-xs mt-1">{t('面板字体')} · © Xiaomi Inc. · {t('许可协议')}</span>
                </span>
              </a>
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
                          : t('查看实时连接、流量和日志，切换已生效策略组的出站')}
                    </span>
                  </span>
                </a>
              ))}
            </div>
          </Panel>
        </div>
      </div>
    </div>
  )
}
