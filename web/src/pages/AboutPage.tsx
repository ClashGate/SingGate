import miSansLicense from '@luzixu/mi-sans/LICENSE.pdf?url'
import { Panel } from '../components/GlassPanel'
import { SgButton } from '../components/AdaptiveControls'
import { ArrowLeft, ExternalLink, Globe, LayoutDashboard, Type } from 'lucide-react'
import type { ClientState, LangCode } from '../lib/types'

// About page (ClashGate 1.44 / 1.46): version, a short changelog and the projects it is built on.
// CHANGELOG: newest first, one line per version, at most 8 entries; it must start with the current
// version (internal/config/guard_test.go). Add the new version on every release.
const CHANGELOG: Array<{ v: string; zh: string; en: string }> = [
  {
    v: '0.63',
    zh: '同主機不同埠的集群節點可再一併匯入；證書任務、不相容清單、備份與設定失敗會指出原因。Cloudflare Tunnel Token 與 Tailscale Auth Key 預設隱藏，點眼睛可查看並複製。',
    en: 'Cluster nodes on the same host and different ports can be imported together again, and certificate, inventory, backup, and settings failures now name the reason. Cloudflare Tunnel Token and Tailscale Auth Key stay hidden until revealed and can be copied.',
  },
  {
    v: '0.62',
    zh: '添加或编辑 Cloudflared 节点时，明确标注 Cloudflare Tunnel Token 为必填项，留空或仅输入空格时禁用提交按钮。',
    en: 'When adding or editing a Cloudflared node, the form marks the Cloudflare Tunnel Token as required and disables submission if it is empty or contains only whitespace.',
  },
  {
    v: '0.61',
    zh: '添加节点时节点名称默认留空；不填写时后端自动以「协议名-端口号」命名（无端口协议仍沿用协议名并在重名时加后缀），避免默认同名冲突。',
    en: 'New node names now default to blank in AddNodeModal; when omitted, the backend auto-names port-based nodes as Protocol-Port (portless nodes keep their protocol name with suffix on collision) to avoid duplicate name conflicts.',
  },
  {
    v: '0.60',
    zh: '手动证书重构为弹窗流程：移除卡片内联预览与按钮，点击「识别证书」直接弹窗展示并选择证书域名；拦截相同证书与目录的重复切换；更换域名时二次弹窗并以独立行展示面板新地址，避免换行。',
    en: 'Streamlined manual certificate switching into modals: removed inline preview UI from the card, clicking Read Certificate now opens the domain modal directly, blocks switching to the exact same active certificate source, and shows a dedicated non-wrapping domain-change confirmation modal when the domain changes.',
  },
  {
    v: '0.59',
    zh: 'sing-box 内核增加 CAP_DAC_READ_SEARCH 只读权限，手动证书直接读取源路径不再拷贝或后台同步；放宽目录限制（允许 /etc/singgate/certs/ 等）；多证书目录新增仅展示域名/IP 的选择弹窗，并修正提示文案。',
    en: 'Granted sing-box CAP_DAC_READ_SEARCH so manual certificates are read directly from their source paths without copying or background sync; relaxed directory checks; added a domain/IP-only picker modal for multi-certificate directories and clarified manual cert error messages.',
  },
  {
    v: '0.58',
    zh: '修复添加 Tailscale 节点弹窗中第三个按钮（留空授权登录）被表单样式强制占满整行的问题，确保 3 个按钮单行等宽对齐。',
    en: 'Fixed a CSS rule in .sg-node-form that forced the third Tailscale Auth Key button to span the full row; all three buttons now sit equal-width on one row.',
  },
  {
    v: '0.57',
    zh: '添加 Tailscale 节点弹窗的 3 个 Auth Key 来源按钮固定单行等宽排布，并在下方恢复当前选项对应的说明提示。',
    en: 'The three Tailscale Auth Key mode buttons in AddNodeModal now stay equal-width on a single row, with the selected option’s hint restored underneath.',
  },
  {
    v: '0.56',
    zh: '精简添加 Tailscale 节点弹窗（移除冗余说明与出口节点卡片，改为单行紧凑选项避免滚动条）；面板更新期间仅显示进度弹窗，右上角提示仅在更新成功后弹出。',
    en: 'Compacted the Add Tailscale node dialog (removed redundant descriptions and exit node card, switched to a single-row selector to avoid scrolling); suppressed intermediate upgrade toasts so the top-right toast only appears once the update succeeds.',
  },
]

const CREDITS = [
  {
    name: 'singbox',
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
              {t('主打全量安全的 singbox 代理与 VPN 网关面板')}
            </p>
            <div className="flex flex-wrap items-center gap-2 mt-3">
              <span dir="ltr" className="sg-about-pill is-main">v{state.version}</span>
              {state.core_version && (
                <span dir="ltr" className="sg-about-pill font-mono">singbox {state.core_version}</span>
              )}
              {state.repo_url && (
                <a
                  href={state.repo_url}
                  target="_blank"
                  rel="noopener noreferrer"
                  dir="ltr"
                  className="sg-about-pill is-link"
                >
                  <svg viewBox="0 0 16 16" width="14" height="14" fill="currentColor" aria-hidden="true">
                    <path d="M8 0c4.42 0 8 3.58 8 8a8.013 8.013 0 0 1-5.45 7.59c-.4.08-.55-.17-.55-.38 0-.27.01-1.13.01-2.2 0-.75-.25-1.23-.54-1.48 1.78-.2 3.65-.88 3.65-3.95 0-.88-.31-1.59-.82-2.15.08-.2.36-1.02-.08-2.12 0 0-.67-.22-2.2.82-.64-.18-1.32-.27-2-.27-.68 0-1.36.09-2 .27-1.53-1.03-2.2-.82-2.2-.82-.44 1.1-.16 1.92-.08 2.12-.51.56-.82 1.28-.82 2.15 0 3.06 1.86 3.75 3.64 3.95-.23.2-.44.55-.51 1.07-.46.21-1.61.55-2.33-.66-.15-.24-.6-.83-1.23-.82-.67.01-.27.38.01.53.34.19.73.9.82 1.13.16.45.68 1.31 2.69.94 0 .67.01 1.3.01 1.49 0 .21-.15.45-.55.38A7.995 7.995 0 0 1 0 8c0-4.42 3.58-8 8-8Z" />
                  </svg>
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
              <img
                src="/brand/clashgate.png"
                alt=""
                width="40"
                height="40"
                loading="lazy"
                className="sg-credit-mark sg-credit-mark-img"
              />
              <span className="min-w-0 flex-1">
                <span className="flex items-center gap-1.5 text-sm font-bold">ClashGate <ExternalLink size={13} /></span>
                <span dir="ltr" className="block text-xs font-mono mt-0.5" style={{ color: 'var(--sg-text-muted)' }}>
                  github.com/ClashGate/ClashGate
                </span>
                <span className="block text-xs mt-1.5 leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('采用 Mihomo 核心简单安全的代理服务端')}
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
                <span className="sg-credit-mark" aria-hidden="true">
                  <Type size={18} strokeWidth={2} />
                </span>
                <span>
                  <span className="flex items-center gap-1.5 font-bold">MiSans VF <ExternalLink size={13} /></span>
                  <span className="block text-xs mt-1" style={{ color: 'var(--sg-text-secondary)' }}>{t('面板字体')} · © Xiaomi Inc. · {t('许可协议')}</span>
                </span>
              </a>
              {CREDITS.map((credit) => (
                <a key={credit.name} href={credit.url} target="_blank" rel="noopener noreferrer" className="sg-credit">
                  {credit.name === 'singbox' ? (
                    <img
                      src="/brand/sing-box.svg"
                      alt=""
                      width="40"
                      height="40"
                      loading="lazy"
                      className="sg-credit-mark sg-credit-mark-img"
                    />
                  ) : (
                    <span className="sg-credit-mark" aria-hidden="true">
                      {credit.name === 'sing-geosite' ? (
                        <Globe size={18} strokeWidth={1.9} />
                      ) : (
                        <LayoutDashboard size={18} strokeWidth={1.9} />
                      )}
                    </span>
                  )}
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-1.5 text-sm font-bold">
                      {credit.name}
                      <ExternalLink size={13} />
                    </span>
                    <span dir="ltr" className="block text-xs font-mono mt-0.5" style={{ color: 'var(--sg-text-muted)' }}>
                      github.com/{credit.repo}
                    </span>
                    <span className="block text-xs mt-1.5 leading-relaxed sg-wrap" style={{ color: 'var(--sg-text-secondary)' }}>
                      {credit.name === 'singbox'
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
