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
    v: '0.46',
    zh: '集群成员节点新增本地磁盘缓存（cluster-inventory.json），进入节点页直接从缓存秒开，仅在手动刷新、变更成员或冷缓存时拉取；登录页新增「服务条款与禁止用途」确认弹窗；服务端出站复刻 Cloudflare MASQUE（纯 Go 手动注册并编译为 sing-box 1.15 masque-client 端点）。',
    en: 'Added persistent local caching for cluster member nodes (cluster-inventory.json) so NodesPage opens instantly without refetching on every visit; added a login-page Terms of Use & Prohibited Uses confirmation modal; added manual Cloudflare MASQUE outbound registration in pure Go compiled as a sing-box 1.15 masque-client endpoint.',
  },
  {
    v: '0.45',
    zh: 'NaiveProxy 适配 Mihomo v1.19.36；取消 SingGate 与 ClashGate 之间的跨产品 AnyTLS 互联中继（各自保留同产品互联），节点页「添加节点」同步写入客户端订阅与服务端出站并即时显示成员节点卡片；修复默认主题下全局分割线变黑问题并统一语义配色、弹窗二次确认与全局 Toast 通知，移除「高级功能」标签、侧边栏版本号及冗余状态圆点；将「Tailscale 组网」移至集群页，统一液态玻璃控件与代码绘制壁纸并优化渲染开销。',
    en: 'Enabled Clash/Mihomo v1.19.36 NaiveProxy support; removed cross-product SingGate/ClashGate AnyTLS relays (keeping native same-product meshes) while NodesPage “Add node” adds cluster nodes to both client subscriptions and server outbounds with instant card rendering; fixed Tailwind v4 black divider borders globally in default theme, unified semantic theme tokens, centered confirmation modals, and toast notices, removed the “Advanced” badge, sidebar version footer, and redundant dots; moved Tailscale to Cluster, unified Liquid Glass controls, and switched to a procedural wallpaper.',
  },
  {
    v: '0.44',
    zh: '统一正式版与测试版同版本号发包流程（测试版使用 -test / -test.N 预发布标签，稳定后同步至 main 发同版本号正式包）；添加/编辑节点弹窗默认展开「连接与协议参数」，并为 Cloudflared 的 Cloudflare Tunnel Token 增加获取指引按钮。',
    en: 'Aligned stable and test releases to share base version numbers (-test / -test.N prerelease tags on test, promoted unchanged to main as vX.YY); expanded “Connection & protocol options” by default in the node modal and added an inline guide button for obtaining a Cloudflare Tunnel token.',
  },
  {
    v: '0.42',
    zh: '新增 7 种 sing-box 1.14/1.15 服务端协议（MASQUE、HTTPS 代理 H2/H3 + CONNECT-UDP、IKEv2、SSTP、WireGuard 服务端、OpenVPN 服务端、Cloudflared 隧道入站）与 Tailscale 组网（Exit Node / Tailscale SSH / 自建 DERP）；修复 sing-box 单节点流量统计；优化证书「切换模式域名」与「校验切换信息」、服务端「出站节点」、16 位 MCP/远程控制密钥与居中复制按钮，移除独立内核更新卡片并精简订阅链接卡片文案。',
    en: 'Added 7 sing-box 1.14/1.15 server protocols (MASQUE, HTTPS proxy H2/H3 + CONNECT-UDP, IKEv2, SSTP, WireGuard server, OpenVPN server, Cloudflared tunnel inbound) and Tailscale networking (Exit Node, Tailscale SSH, self-hosted DERP); fixed sing-box per-node traffic accounting; refined certificate switching, Server Outbounds naming, compact 16-char MCP/Remote Control keys with centered copy buttons, coupled core upgrades to panel releases, and trimmed subscription card hints.',
  },
  {
    v: '0.41',
    zh: '同步发布测试通道 v0.41 预发布版本（基于 v0.40 源码）。',
    en: 'Published v0.41 test prerelease metadata build based on v0.40 source.',
  },
  {
    v: '0.40',
    zh: '首页订阅卡片支持 sing-box 与 Clash（ACL4SSR 单文件）双格式切换并自动过滤不兼容节点；入站与集群节点新增 sing-box / Clash 兼容性标签与「刷新节点」；支持 Hysteria2 Gecko 混淆、BBR 配置与 HTTP/3 伪装、Cloudflare Origin CA 15 年证书、官方客户端远程控制、客户端原生 TUN 协议栈与乐观 DNS 缓存，以及自定义配置 JSON Schema 下载；统一正式版与测试版采用最新 sing-box 预览内核。',
    en: 'Added dual sing-box and Clash (single-file ACL4SSR) subscription switching with automatic filtering of Clash-incompatible nodes, sing-box/Clash compatibility badges and Refresh Nodes across local and cluster nodes, Hysteria2 Gecko obfuscation, BBR profiles and HTTP/3 masquerade, Cloudflare Origin CA 15-year certificates, official client remote control, native client TUN stack with optimistic DNS cache, custom config JSON Schema export, and unified latest sing-box preview core across both channels.',
  },
  {
    v: '0.38',
    zh: '重绘唱片标志配色（深曜石蓝盘面配品牌钴蓝圆心），优化默认主题视觉层级、顶栏对齐、首页全宽服务器信息条与分段控件；加固代理长连接、防火墙与安装脚本兼容性，支持触屏拖拽排序。',
    en: 'Redesigned the record logo in deep obsidian-indigo and cobalt blue, polished the default theme layout, toolbar alignment, full-width server info strip and segmented controls, and hardened API proxy streams, firewall checks, installer fallbacks and touch drag reordering.',
  },
  {
    v: '0.35',
    zh: '内置 MiSans 字体，调亮唱片标志，更换玻璃主题壁纸。设置页重新布局，通知移至顶部居中，修复侧栏和确认框多余的滚动条。',
    en: 'Bundled MiSans, a brighter record logo and new Glass wallpaper. Reorganized Settings, centered notifications at the top and removed unnecessary scrollbars from the sidebar and confirmation dialogs.',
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
            src="/brand/singgate.svg?record3"
            alt=""
            width="64"
            height="64"
            className="sg-about-logo w-16 h-16 shrink-0"
          />
          <div className="min-w-0">
            <h2 className="text-xl sm:text-2xl font-bold tracking-tight">SingGate</h2>
            <p className="text-sm mt-1" style={{ color: 'var(--sg-text-secondary)' }}>
              {t('主打全量安全的 sing-box 代理与 VPN 网关面板')}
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
              const baseVer = state.version.split('-')[0]
              const hasCurrent = CHANGELOG.some((entry) => entry.v === baseVer)
              const current = item.v === baseVer || (index === 0 && !hasCurrent)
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
                          ? t('为订阅配置提供域名分流规则集')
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
