import { ArrowLeft, Boxes, ExternalLink, History, Sparkles } from 'lucide-react'
import type { ClientState, LangCode } from '../lib/types'

// About page (ClashGate 1.44 / 1.46): version, a short changelog and the project it is built on.
// CHANGELOG: newest first, one line per version, at most 8 entries; it must start with the current
// version (internal/config/guard_test.go). Add the new version on every release.
const CHANGELOG: Array<{ v: string; zh: string; en: string }> = [
  {
    v: '0.17',
    zh: '将 VMess + TLS + WS 替换为更轻量的 VMess + TLS + HTTPUpgrade（适合 CDN 中转），并新增原版 Shadowsocks（aes-256-gcm）入站协议。',
    en: 'Replaced VMess + TLS + WS with VMess + TLS + HTTPUpgrade (lighter CDN transport) and added classic Shadowsocks (aes-256-gcm).',
  },
  {
    v: '0.15',
    zh: '启用可移植配置备份与原子恢复（不含证书、密钥和集群身份），并新增默认关闭的 MCP JSON-RPC API（POST /mcp，支持 Bearer 令牌开关与重置）。',
    en: 'Enabled portable config backup & atomic restore (excluding certs, secrets and cluster identity), plus opt-in MCP JSON-RPC API (POST /mcp with Bearer token toggle and rotation).',
  },
  {
    v: '0.14',
    zh: '首页新增 Zashboard 运行状态面板卡片（经面板 /clash-api 反向代理访问 sing-box Clash API），设置页新增 MCP API 施工中占位，并按 ClashGate 风格重构中英文 README。',
    en: 'Added Home Zashboard runtime dashboard card (via /clash-api reverse proxy to sing-box Clash API), MCP API under-construction placeholder in Settings, and refreshed READMEs in ClashGate style.',
  },
  {
    v: '0.13',
    zh: '集群新增共享集群入站（防多跳直连）与 <host>|Cluster 分流出站、一键同步入站/出站/分流配置到成员，以及基于 SSH TOFU 的一键远程部署新服务器。',
    en: 'Shared cluster inbound (direct exit, no multi-hop loops), <host>|Cluster routing exits, one-click portable config sync to members, and SSH TOFU one-click remote VPS deployment.',
  },
  {
    v: '0.12',
    zh: '集群新增 SSO 免密快捷打开成员面板（退出/移除立即失效）、远程一键升级成员，以及成员节点分享链接复制与一键导入/移出本机客户端订阅。',
    en: 'Cluster SSO quick-open (revoked on leave/remove), remote member upgrade, share link copy, and one-click member node import/removal for local client subscriptions.',
  },
  {
    v: '0.11',
    zh: '集群支持手动配对多个成员面板（最多 32 个），支持按成员独立检查健康状态、刷新只读节点清单、开关共享授权与退出移除。',
    en: 'Multi-member manual cluster pairing (up to 32 peers) with per-member health checks, read-only inventory refresh, sharing toggles, and removal/leave.',
  },
  {
    v: '0.10',
    zh: '首次公开发布 Linux amd64 和 arm64 安装包，附校验和及安装说明。',
    en: 'First public Linux packages for amd64 and arm64 with checksums and installation instructions.',
  },
  {
    v: '0.09',
    zh: '新配对默认共享只读节点清单，已有授权保持不变。支持本地 Linux 安装包。',
    en: 'New pairs share read-only node summaries by default. Existing permissions stay unchanged. Added local Linux install kits.',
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
