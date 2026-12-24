import { useEffect, useRef, useState, type FormEvent } from 'react'
import { ChevronDown, CircleHelp, SlidersHorizontal } from 'lucide-react'
import { SgButton, SgInput, SgSelect } from './AdaptiveControls'
import { Modal } from './Modal'
import { Spinner } from './Spinner'
import type { InboundView, ProtocolKind } from '../lib/types'

export interface AddNodePayload {
  [key: string]: string | boolean | undefined
  kind: ProtocolKind
  name: string
  port: string
  tuic_cc: string
  bbr_profile?: string
  masquerade?: string
  sni: string
  ws_host: string
  ws_path: string
  username?: string
  password?: string
  uuid?: string
  psk?: string
  inner_password?: string
  obfs?: string
  obfs_password?: string
  client_fingerprint?: string
  network?: string
  tunnel_token?: string
  tunnel_protocol?: string
  post_quantum?: boolean
  req_id: string
}

interface AddNodeModalProps {
  open: boolean
  node?: InboundView
  busy: boolean
  t: (k: string, params?: Record<string, string | number>) => string
  onClose: () => void
  onSubmit: (payload: AddNodePayload) => Promise<boolean>
}

interface CredentialFields {
  username: string
  primaryPassword: string
  uuid: string
  psk: string
  innerPassword: string
  obfs: string
  obfsPassword: string
  bbrProfile: string
  masquerade: string
  fingerprint: string
  network: string
  tunnelToken: string
  tunnelProtocol: string
  postQuantum: boolean
}

function protocols(t: AddNodeModalProps['t']): Array<{ kind: ProtocolKind; label: string; defaultName: string; description: string; legacy?: boolean }> {
  return [
    { kind: 'hysteria2', label: 'Hysteria2', defaultName: 'Hysteria2', description: t('QUIC / UDP，可选 Salamander / Gecko 混淆、BBR 与 HTTP/3 伪装') },
    { kind: 'tuic', label: 'TUIC', defaultName: 'TUIC', description: t('QUIC / UDP，原生转发 UDP，已关闭 0-RTT') },
    { kind: 'anytls', label: 'AnyTLS', defaultName: 'AnyTLS', description: t('TCP / TLS，支持随机填充和客户端指纹') },
    { kind: 'naive', label: 'NaiveProxy', defaultName: 'NaiveProxy', description: t('使用本机证书，支持 HTTP/2 和 HTTP/3') },
    { kind: 'snell', label: 'Snell v6', defaultName: 'Snell', description: t('使用预共享密钥（PSK），默认启用流量整形') },
    { kind: 'shadowtls', label: 'ShadowTLS v3', defaultName: 'ShadowTLS', description: t('TLS 握手伪装，自动配对本机 Shadowsocks') },
    { kind: 'vmess-httpupgrade', label: 'VMess + HTTPUpgrade', defaultName: 'VMess-HTTPUpgrade', description: t('TLS + HTTPUpgrade，支持 CDN 中转') },
    { kind: 'vmess-ws', label: 'VMess + WS (legacy)', defaultName: 'VMess-WS', legacy: true, description: t('TLS + WebSocket，仅兼容已有节点') },
    { kind: 'shadowsocks', label: 'Shadowsocks', defaultName: 'Shadowsocks', description: t('使用 aes-256-gcm 加密') },
    { kind: 'mixed', label: 'Mixed', defaultName: 'Mixed', description: t('HTTP / SOCKS5，使用独立账号密码，不含 TLS 加密') },
    { kind: 'masque', label: 'MASQUE (HTTP/3 VPN)', defaultName: 'MASQUE', description: t('HTTP/3 CONNECT-IP 隧道，使用本机证书与账号密码（仅 sing-box）') },
    { kind: 'http', label: 'HTTPS Proxy (H2/H3)', defaultName: 'HTTPS-Proxy', description: t('TLS 加密代理，支持 HTTP/2、HTTP/3 与 CONNECT-UDP') },
    { kind: 'ikev2', label: 'IKEv2 VPN', defaultName: 'IKEv2', description: t('IPSec / IKEv2 VPN（UDP NAT-T），预共享密钥与抗量子协商（仅 sing-box）') },
    { kind: 'sstp', label: 'SSTP VPN', defaultName: 'SSTP', description: t('TLS 封装 PPP VPN，使用本机证书与账号密码（仅 sing-box）') },
    { kind: 'wireguard', label: 'WireGuard', defaultName: 'WireGuard', description: t('自动生成 X25519 密钥对与预共享密钥，支持 sing-box 与 Clash') },
    { kind: 'openvpn', label: 'OpenVPN', defaultName: 'OpenVPN', description: t('内置固定 TLS 证书与账号密码认证，支持 UDP / TCP（仅 sing-box）') },
    { kind: 'cloudflared', label: 'Cloudflared', defaultName: 'Cloudflared', description: t('Cloudflare Zero Trust 隧道入站，无需开放本机端口（仅 sing-box）') },
  ]
}

const FINGERPRINTS = ['chrome', 'safari', 'firefox', 'ios']

function credentialFields(node?: InboundView): CredentialFields {
  const obfs = node?.obfs === 'salamander' || node?.obfs === 'gecko' ? node.obfs : 'off'
  return {
    username: node?.username ?? '',
    primaryPassword: node?.['password'] ?? '',
    uuid: node?.uuid ?? '',
    psk: node?.psk ?? '',
    innerPassword: node?.['inner_password'] ?? '',
    obfs,
    obfsPassword: node?.['obfs_password'] ?? '',
    bbrProfile: node?.bbr_profile ?? '',
    masquerade: node?.masquerade ?? '',
    fingerprint: node?.client_fingerprint ?? '',
    network: node?.network === 'tcp' ? 'tcp' : 'udp',
    tunnelToken: node?.tunnel_token ?? '',
    tunnelProtocol: node?.tunnel_protocol ?? 'auto',
    postQuantum: !!node?.post_quantum,
  }
}

function Field({
  id,
  label,
  value,
  onChange,
  placeholder,
  readOnly,
  mono = true,
}: {
  id: string
  label: string
  value: string
  onChange?: (value: string) => void
  placeholder?: string
  readOnly?: boolean
  mono?: boolean
}) {
  return (
    <div>
      <label htmlFor={id} className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
        {label}
      </label>
      <SgInput
        id={id}
        dir="ltr"
        type="text"
        value={value}
        readOnly={readOnly}
        onChange={(event) => onChange?.(event.target.value)}
        placeholder={placeholder}
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        clearable={false}
        className="w-full"
        inputClassName={`${mono ? 'font-mono' : ''} ${readOnly ? 'opacity-70' : ''}`}
      />
    </div>
  )
}

export function AddNodeModal({
  open,
  node,
  busy,
  t,
  onClose,
  onSubmit,
}: AddNodeModalProps) {
  const [kind, setKind] = useState<ProtocolKind>(node?.kind ?? 'hysteria2')
  const [name, setName] = useState(node?.name ?? 'Hysteria2')
  const [port, setPort] = useState(node && node.port > 0 ? String(node.port) : '')
  const [tuicCC, setTuicCC] = useState(node?.congestion_control ?? 'bbr')
  const [sni, setSni] = useState(node?.sni ?? '')
  const [wsHost, setWsHost] = useState(node?.ws_host ?? '')
  const [wsPath, setWsPath] = useState(node?.ws_path ?? '')
  const [credentials, setCredentials] = useState<CredentialFields>(() => credentialFields(node))
  const [optionsOpen, setOptionsOpen] = useState(true)
  const [showTunnelGuide, setShowTunnelGuide] = useState(false)
  const reqIdRef = useRef('')

  const choices = protocols(t)
  const current = choices.find((protocol) => protocol.kind === kind) ?? choices[0]
  useEffect(() => {
    reqIdRef.current = ''
  }, [kind, name, port, tuicCC, sni, wsHost, wsPath, credentials])

  const setCredential = <K extends keyof CredentialFields>(field: K, value: CredentialFields[K]) => {
    setCredentials((previous) => ({ ...previous, [field]: value }))
  }

  const selectKind = (next: ProtocolKind) => {
    const nextProtocol = choices.find((protocol) => protocol.kind === next) ?? choices[0]
    if (!name.trim() || name.trim() === current.defaultName) setName(nextProtocol.defaultName)
    setKind(next)
  }

  const handleClose = () => {
    if (!busy) onClose()
  }

  const credentialPayload = (): Partial<AddNodePayload> => {
    const payload: Partial<AddNodePayload> = {}
    const put = (key: string, value: string, always = false) => {
      if (always || node || value.trim() !== '') payload[key] = value
    }

    if (kind === 'naive' || kind === 'mixed' || kind === 'masque' || kind === 'http' || kind === 'sstp' || kind === 'openvpn') {
      put('username', credentials.username)
    }
    if (
      kind === 'hysteria2' ||
      kind === 'tuic' ||
      kind === 'anytls' ||
      kind === 'naive' ||
      kind === 'shadowtls' ||
      kind === 'shadowsocks' ||
      kind === 'mixed' ||
      kind === 'masque' ||
      kind === 'http' ||
      kind === 'sstp' ||
      kind === 'openvpn'
    ) {
      put('password', credentials.primaryPassword)
    }
    if (kind === 'tuic' || kind === 'vmess-httpupgrade' || kind === 'vmess-ws') put('uuid', credentials.uuid)
    if (kind === 'snell' || kind === 'ikev2' || kind === 'wireguard') put('psk', credentials.psk)
    if (kind === 'shadowtls') put('inner_password', credentials.innerPassword)
    if (kind === 'hysteria2') {
      const obfsValue = credentials.obfs === 'salamander' || credentials.obfs === 'gecko' ? credentials.obfs : 'off'
      put('obfs', obfsValue, true)
      if (obfsValue !== 'off') put('obfs_password', credentials.obfsPassword)
      put('bbr_profile', credentials.bbrProfile, !!node)
      put('masquerade', obfsValue === 'off' ? credentials.masquerade.trim() : '', !!node)
    }
    if (kind === 'anytls' || kind === 'shadowtls' || kind === 'vmess-httpupgrade' || kind === 'vmess-ws') {
      put('client_fingerprint', credentials.fingerprint)
    }
    if (kind === 'openvpn') {
      put('network', credentials.network === 'tcp' ? 'tcp' : 'udp', true)
    }
    if (kind === 'cloudflared') {
      put('tunnel_token', credentials.tunnelToken.trim(), true)
      put('tunnel_protocol', credentials.tunnelProtocol || 'auto', true)
      payload.post_quantum = credentials.postQuantum
    }
    return payload
  }

  const customOptions = !!((kind === 'shadowtls' && sni.trim()) ||
    (kind.startsWith('vmess-') && (wsHost.trim() || wsPath.trim())) ||
    (kind === 'tuic' && tuicCC !== 'bbr') ||
    Object.entries(credentialPayload()).some(([key, value]) => {
      if (key === 'obfs') return value !== 'off'
      if (key === 'network') return value !== 'udp'
      if (key === 'tunnel_protocol') return value !== 'auto'
      return !!value
    }))

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault()
    if (!reqIdRef.current) {
      reqIdRef.current = `${Date.now()}-${Math.random().toString(36).slice(2, 10)}`
    }
    const ok = await onSubmit({
      kind,
      name: name.trim() || node?.name || current.defaultName,
      port: kind === 'cloudflared' ? '' : port.trim(),
      tuic_cc: tuicCC,
      sni: sni.trim(),
      ws_host: wsHost.trim(),
      ws_path: wsPath.trim(),
      ...credentialPayload(),
      req_id: reqIdRef.current,
    })
    if (ok) {
      reqIdRef.current = ''
      onClose()
    }
  }

  return (
    <Modal open={open} title={node ? t('编辑节点') : t('添加节点')} closeLabel={t('关闭')} maxWidth="max-w-xl" onClose={handleClose}>
      <form onSubmit={handleSubmit} className="sg-node-form space-y-4">
        {node ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/80 px-3.5 py-3">
            <div className="flex items-center gap-2 min-w-0">
              <span className="font-semibold text-sm text-slate-900 truncate">{node.name}</span>
              <span className="px-2 py-0.5 rounded-full text-[11px] font-semibold border border-slate-200 bg-white text-slate-600">
                {node.kind_label}
              </span>
            </div>
            <span className="text-xs tabular-nums text-slate-500">
              {node.kind === 'cloudflared' ? t('Cloudflare 隧道') : `${t('端口')} ${port.trim() || node.port}`}
            </span>
          </div>
        ) : (
          <div className="sg-node-protocol">
            <SgSelect
              id="node-kind"
              label={t('协议类型')}
              value={kind}
              onValueChange={(value) => selectKind(value as ProtocolKind)}
              options={choices.filter((protocol) => !protocol.legacy).map((protocol) => ({
                value: protocol.kind,
                label: protocol.label,
              }))}
            />
            <p className="mt-1.5 text-xs leading-relaxed text-[var(--sg-text-secondary)]">{current.description}</p>
          </div>
        )}

        <div className={`grid grid-cols-1 ${kind === 'cloudflared' ? '' : 'sm:grid-cols-2'} gap-3`}>
          <Field
            id="node-name"
            label={t('节点名称')}
            value={name}
            onChange={setName}
            placeholder={t('默认 {name}', { name: current.defaultName })}
            mono={false}
          />
          {kind !== 'cloudflared' && (
            <Field
              id="node-port"
              label={t('监听端口')}
              value={port}
              onChange={setPort}
              placeholder={node ? String(node.port) : t('留空随机端口')}
            />
          )}
        </div>

        <div className="sg-node-options">
          <button
            type="button"
            aria-expanded={optionsOpen}
            onClick={() => setOptionsOpen((prev) => !prev)}
            className="w-full flex cursor-pointer items-center gap-2 py-3 text-sm font-semibold text-left hover:text-[var(--sg-accent-text)] transition-colors"
          >
            <SlidersHorizontal size={16} className="text-[var(--sg-accent-text)]" />
            {t('连接与协议参数')}
            {!optionsOpen && !node && kind !== 'cloudflared' && (
              <span className="text-xs font-normal text-[var(--sg-text-secondary)]">
                {customOptions ? t('已自定义') : t('凭证自动生成')}
              </span>
            )}
            <ChevronDown size={16} className={`ml-auto shrink-0 transition-transform ${optionsOpen ? 'rotate-180' : ''}`} />
          </button>
          {optionsOpen && (
            <div className="pb-4">
              {kind !== 'cloudflared' && (
                <p className="mb-3 text-xs leading-relaxed text-[var(--sg-text-secondary)]">
                  {node
                    ? t('当前值已明文回填。只修改需要变化的字段；将某个凭证留空可单独重新生成。')
                    : t('凭证留空会自动生成安全随机值；填写后以你的输入为准。')}
                </p>
              )}

          {kind === 'hysteria2' && (
            <div className="space-y-3">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Field
                  id="node-password"
                  label={t('密码')}
                  value={credentials.primaryPassword}
                  onChange={(value) => setCredential('primaryPassword', value)}
                  placeholder={t('留空自动生成')}
                />
                <SgSelect
                  id="hy2-obfs"
                  label={t('UDP 混淆')}
                  value={credentials.obfs}
                  onValueChange={(value) => setCredential('obfs', value)}
                  options={[
                    { value: 'off', label: t('关闭') },
                    { value: 'salamander', label: 'Salamander' },
                    { value: 'gecko', label: t('Gecko（仅 sing-box）') },
                  ]}
                />
                {(credentials.obfs === 'salamander' || credentials.obfs === 'gecko') && (
                  <Field
                    id="hy2-obfs-password"
                    label={t('混淆密码')}
                    value={credentials.obfsPassword}
                    onChange={(value) => setCredential('obfsPassword', value)}
                    placeholder={t('留空自动生成')}
                  />
                )}
                <SgSelect
                  id="hy2-bbr"
                  label={t('BBR 拥塞配置')}
                  value={credentials.bbrProfile}
                  onValueChange={(value) => setCredential('bbrProfile', value)}
                  options={[
                    { value: '', label: t('默认（standard）') },
                    { value: 'conservative', label: t('保守（conservative）') },
                    { value: 'standard', label: t('标准（standard）') },
                    { value: 'aggressive', label: t('激进（aggressive）') },
                  ]}
                />
                {credentials.obfs === 'off' && (
                  <Field
                    id="hy2-masquerade"
                    label={t('HTTP/3 伪装地址（可选）')}
                    value={credentials.masquerade}
                    onChange={(value) => setCredential('masquerade', value)}
                    placeholder="https://example.com"
                  />
                )}
              </div>
              {credentials.obfs === 'gecko' && (
                <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-warn)' }}>
                  {t('Gecko 混淆为 sing-box 专属特性，Clash 订阅会自动忽略此节点。')}
                </p>
              )}
            </div>
          )}

          {kind === 'tuic' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="tuic-uuid" label="UUID" value={credentials.uuid} onChange={(value) => setCredential('uuid', value)} placeholder={t('留空自动生成')} />
              <Field id="tuic-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} placeholder={t('留空自动生成')} />
              <SgSelect
                id="tuic-cc"
                label={t('拥塞控制')}
                value={tuicCC}
                onValueChange={setTuicCC}
                options={[
                  { value: 'bbr', label: t('bbr（默认）') },
                  { value: 'cubic', label: 'cubic' },
                  { value: 'new_reno', label: 'new_reno' },
                ]}
              />
            </div>
          )}

          {kind === 'anytls' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="anytls-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} placeholder={t('留空自动生成')} />
              <SgSelect
                id="anytls-fingerprint"
                label={t('客户端 TLS 指纹')}
                value={credentials.fingerprint}
                onValueChange={(value) => setCredential('fingerprint', value)}
                options={[
                  { value: '', label: node ? t('留空自动重新选择') : t('留空自动选择') },
                  ...FINGERPRINTS.map((fingerprint) => ({ value: fingerprint, label: fingerprint })),
                ]}
              />
            </div>
          )}

          {(kind === 'naive' || kind === 'masque' || kind === 'http' || kind === 'sstp') && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="auth-username" label={t('用户名')} value={credentials.username} onChange={(value) => setCredential('username', value)} placeholder={t('留空自动生成')} />
              <Field id="auth-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} placeholder={t('留空自动生成')} />
            </div>
          )}

          {(kind === 'snell' || kind === 'ikev2') && (
            <Field id="psk-field" label={t('预共享密钥（PSK）')} value={credentials.psk} onChange={(value) => setCredential('psk', value)} placeholder={t('留空自动生成')} />
          )}

          {kind === 'wireguard' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="wg-psk" label={t('预共享密钥（PSK）')} value={credentials.psk} onChange={(value) => setCredential('psk', value)} placeholder={t('留空自动生成')} />
              {node?.public_key && (
                <Field id="wg-pub" label={t('服务端公钥')} value={node.public_key} readOnly />
              )}
            </div>
          )}

          {kind === 'openvpn' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="ovpn-username" label={t('用户名')} value={credentials.username} onChange={(value) => setCredential('username', value)} placeholder={t('留空自动生成')} />
              <Field id="ovpn-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} placeholder={t('留空自动生成')} />
              <SgSelect
                id="ovpn-network"
                label={t('传输协议')}
                value={credentials.network}
                onValueChange={(value) => setCredential('network', value)}
                options={[
                  { value: 'udp', label: 'UDP' },
                  { value: 'tcp', label: 'TCP' },
                ]}
              />
            </div>
          )}

          {kind === 'cloudflared' && (
            <div className="space-y-3">
              <div>
                <label htmlFor="cf-tunnel-token" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('Cloudflare Tunnel Token')}
                </label>
                <div className="flex items-stretch gap-2">
                  <SgInput
                    id="cf-tunnel-token"
                    dir="ltr"
                    type="text"
                    value={credentials.tunnelToken}
                    onChange={(event) => setCredential('tunnelToken', event.target.value)}
                    placeholder={t('粘贴 Cloudflare Zero Trust 隧道 Token')}
                    autoComplete="off"
                    autoCapitalize="none"
                    spellCheck={false}
                    clearable={false}
                    className="min-w-0 flex-1"
                    inputClassName="font-mono"
                  />
                  <SgButton
                    type="button"
                    tone="secondary"
                    size="md"
                    icon={<CircleHelp size={14} />}
                    className="shrink-0 whitespace-nowrap"
                    aria-expanded={showTunnelGuide}
                    onClick={() => setShowTunnelGuide((prev) => !prev)}
                  >
                    {t('如何获取')}
                  </SgButton>
                </div>
                {showTunnelGuide && (
                  <div
                    className="mt-2.5 rounded-xl border px-3.5 py-3 text-xs leading-relaxed space-y-1.5"
                    style={{
                      borderColor: 'var(--sg-border)',
                      backgroundColor: 'var(--sg-surface-muted)',
                      color: 'var(--sg-text-secondary)',
                    }}
                  >
                    <p className="font-semibold" style={{ color: 'var(--sg-text)' }}>
                      {t('获取 Cloudflare Tunnel Token 步骤')}
                    </p>
                    <ol className="list-decimal pl-4 space-y-1">
                      <li>{t('登录 Cloudflare Zero Trust 控制台（one.dash.cloudflare.com），进入「网络 → Tunnels（隧道）」。')}</li>
                      <li>{t('点击「创建隧道（Create a tunnel）」，类型选择 Cloudflared，输入名称并保存。')}</li>
                      <li>{t('在安装命令（如 cloudflared service install <token>）中复制 eyJ... 开头的长字符串，粘贴到上方输入框即可。')}</li>
                      <li>{t('无需在 VPS 上另行安装 cloudflared 客户端，sing-box 会直接使用此 Token 建立隧道连接。')}</li>
                    </ol>
                  </div>
                )}
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 items-end">
                <SgSelect
                  id="cf-tunnel-proto"
                  label={t('隧道传输协议')}
                  value={credentials.tunnelProtocol}
                  onValueChange={(value) => setCredential('tunnelProtocol', value)}
                  options={[
                    { value: 'auto', label: t('自动（auto）') },
                    { value: 'quic', label: 'QUIC' },
                    { value: 'http2', label: 'HTTP/2' },
                    { value: 'h2mux', label: 'H2Mux' },
                  ]}
                />
                <label className="flex items-center gap-2.5 h-10 px-3 rounded-xl border border-[var(--sg-border)] text-xs font-medium cursor-pointer select-none">
                  <input
                    type="checkbox"
                    checked={credentials.postQuantum}
                    onChange={(e) => setCredential('postQuantum', e.target.checked)}
                    className="accent-[var(--sg-accent)]"
                  />
                  <span>{t('启用抗量子加密')}</span>
                </label>
              </div>
            </div>
          )}

          {kind === 'shadowtls' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="st-password" label={t('外层密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} placeholder={t('留空自动生成')} />
              <Field id="st-inner-password" label={t('内部 Shadowsocks 密码')} value={credentials.innerPassword} onChange={(value) => setCredential('innerPassword', value)} placeholder={t('留空自动生成')} />
              <Field id="st-sni" label={t('握手伪装域名（SNI）')} value={sni} onChange={setSni} placeholder={node?.sni || t('留空随机选择域名')} />
              <SgSelect
                id="st-fingerprint"
                label={t('客户端 TLS 指纹')}
                value={credentials.fingerprint}
                onValueChange={(value) => setCredential('fingerprint', value)}
                options={[
                  { value: '', label: node ? t('留空自动重新选择') : t('留空自动选择') },
                  ...FINGERPRINTS.map((fingerprint) => ({ value: fingerprint, label: fingerprint })),
                ]}
              />
            </div>
          )}

          {(kind === 'vmess-httpupgrade' || kind === 'vmess-ws') && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="vmess-uuid" label="UUID" value={credentials.uuid} onChange={(value) => setCredential('uuid', value)} placeholder={t('留空自动生成')} />
              <Field id="ws-host" label={t('CDN / Host（可选）')} value={wsHost} onChange={setWsHost} placeholder={t('留空默认使用面板域名')} />
              <Field id="ws-path" label={kind === 'vmess-ws' ? 'WebSocket Path' : t('HTTPUpgrade 路径（可选）')} value={wsPath} onChange={setWsPath} placeholder={node?.ws_path || t('留空自动生成随机路径')} />
              <SgSelect
                id="vmess-fingerprint"
                label={t('客户端 TLS 指纹')}
                value={credentials.fingerprint}
                onValueChange={(value) => setCredential('fingerprint', value)}
                options={[
                  { value: '', label: node ? t('留空自动重新选择') : t('留空自动选择') },
                  ...FINGERPRINTS.map((fingerprint) => ({ value: fingerprint, label: fingerprint })),
                ]}
              />
            </div>
          )}

          {kind === 'shadowsocks' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="ss-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} placeholder={t('留空自动生成')} />
              <Field id="ss-method" label={t('加密方式')} value="aes-256-gcm" readOnly />
            </div>
          )}

          {kind === 'mixed' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="mixed-username" label={t('用户名')} value={credentials.username} onChange={(value) => setCredential('username', value)} placeholder={t('留空自动生成')} />
              <Field id="mixed-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} placeholder={t('留空自动生成')} />
            </div>
          )}
            </div>
          )}
        </div>

        <div className="flex items-center justify-end gap-2.5 pt-1">
          <SgButton tone="secondary" size="md" onClick={handleClose}>
            {t('取消')}
          </SgButton>
          <SgButton
            type="submit"
            tone="primary"
            size="md"
            disabled={busy}
            icon={busy ? <Spinner size={14} /> : undefined}
          >
            {node ? (busy ? t('保存中…') : t('保存节点草稿')) : (busy ? t('正在添加…') : t('添加入站节点'))}
          </SgButton>
        </div>
      </form>
    </Modal>
  )
}
