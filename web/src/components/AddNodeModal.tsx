import { useEffect, useRef, useState, type FormEvent } from 'react'
import { KeyRound } from 'lucide-react'
import { Modal } from './Modal'
import { Spinner } from './Spinner'
import type { InboundView, ProtocolKind } from '../lib/types'

export interface AddNodePayload {
  [key: string]: string | undefined
  kind: ProtocolKind
  name: string
  port: string
  tuic_cc: string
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
  fingerprint: string
}

const PROTOCOLS: Array<{ kind: ProtocolKind; label: string; defaultName: string; legacy?: boolean }> = [
  { kind: 'hysteria2', label: 'Hysteria2', defaultName: 'Hysteria2' },
  { kind: 'tuic', label: 'TUIC', defaultName: 'TUIC' },
  { kind: 'anytls', label: 'AnyTLS', defaultName: 'AnyTLS' },
  { kind: 'naive', label: 'NaiveProxy', defaultName: 'NaiveProxy' },
  { kind: 'snell', label: 'Snell v6', defaultName: 'Snell' },
  { kind: 'shadowtls', label: 'ShadowTLS v3', defaultName: 'ShadowTLS' },
  { kind: 'vmess-httpupgrade', label: 'VMess + HTTPUpgrade', defaultName: 'VMess-HTTPUpgrade' },
  { kind: 'vmess-ws', label: 'VMess + WS (legacy)', defaultName: 'VMess-WS', legacy: true },
  { kind: 'shadowsocks', label: 'Shadowsocks', defaultName: 'Shadowsocks' },
  { kind: 'mixed', label: 'Mixed', defaultName: 'Mixed' },
]

const ADD_PROTOCOLS = PROTOCOLS.filter((protocol) => !protocol.legacy)
const FINGERPRINTS = ['chrome', 'safari', 'firefox', 'ios']

function credentialFields(node?: InboundView): CredentialFields {
  return {
    username: node?.username ?? '',
    primaryPassword: node?.['password'] ?? '',
    uuid: node?.uuid ?? '',
    psk: node?.psk ?? '',
    innerPassword: node?.['inner_password'] ?? '',
    obfs: node?.obfs === 'salamander' ? 'salamander' : 'off',
    obfsPassword: node?.['obfs_password'] ?? '',
    fingerprint: node?.client_fingerprint ?? '',
  }
}

function secretHelp(node: InboundView | undefined, t: AddNodeModalProps['t'], kind: 'password' | 'uuid' | 'psk' | 'username') {
  if (node) return t('已回填当前值；留空会在保存时重新生成，输入后以你的值为准。')
  if (kind === 'uuid') return t('留空自动生成随机 UUID')
  if (kind === 'psk') return t('留空自动生成随机预共享密钥')
  if (kind === 'username') return t('留空自动生成随机用户名')
  return t('留空自动生成随机密码')
}

function Field({
  id,
  label,
  value,
  onChange,
  placeholder,
  help,
  readOnly,
  mono = true,
}: {
  id: string
  label: string
  value: string
  onChange?: (value: string) => void
  placeholder?: string
  help?: string
  readOnly?: boolean
  mono?: boolean
}) {
  return (
    <div>
      <label htmlFor={id} className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
        {label}
      </label>
      <input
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
        className={`sg-input w-full h-10 px-3 text-sm ${mono ? 'font-mono' : ''} ${readOnly ? 'opacity-70' : ''}`}
      />
      {help && <p className="mt-1.5 text-[11px] leading-relaxed text-slate-500">{help}</p>}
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
  const [port, setPort] = useState(node ? String(node.port) : '')
  const [tuicCC, setTuicCC] = useState(node?.congestion_control ?? 'bbr')
  const [sni, setSni] = useState(node?.sni ?? '')
  const [wsHost, setWsHost] = useState(node?.ws_host ?? '')
  const [wsPath, setWsPath] = useState(node?.ws_path ?? '')
  const [credentials, setCredentials] = useState<CredentialFields>(() => credentialFields(node))
  const reqIdRef = useRef('')

  const current = PROTOCOLS.find((protocol) => protocol.kind === kind) ?? PROTOCOLS[0]
  const currentDesc =
    kind === 'hysteria2'
      ? t('高速 QUIC / UDP 协议，默认标准 HTTP/3 伪装，可选 Salamander 混淆')
      : kind === 'tuic'
        ? t('低延迟 QUIC / UDP 协议，原生 UDP 转发，关闭 0-RTT 重放风险')
        : kind === 'anytls'
          ? t('新一代 TCP TLS 协议，内置随机填充方案与客户端指纹伪装')
          : kind === 'naive'
            ? t('复用本机证书，同时支持 HTTP/2（TCP）与 HTTP/3（QUIC），高隐蔽流量特征')
            : kind === 'snell'
              ? t('sing-box 1.14 原生 Snell v6 协议，预共享密钥加密并启用默认流量整形')
              : kind === 'shadowtls'
                ? t('外层借用真实大站 TLS 握手伪装，内部自动配对本地 Shadowsocks（aes-256-gcm）')
                : kind === 'vmess-httpupgrade'
                  ? t('TLS + HTTPUpgrade 传输，无 WebSocket 帧头开销，适合 Cloudflare 等 CDN 中转')
                  : kind === 'vmess-ws'
                    ? t('旧版 TLS + WebSocket 传输，仅为兼容已有节点保留')
                    : kind === 'shadowsocks'
                      ? t('原版 Shadowsocks（aes-256-gcm），兼容全平台客户端，适合中转或落地机使用')
                      : t('基础 HTTP / SOCKS5 混合代理，带独立账号密码，不含 TLS 加密')

  useEffect(() => {
    reqIdRef.current = ''
  }, [kind, name, port, tuicCC, sni, wsHost, wsPath, credentials])

  const setCredential = (field: keyof CredentialFields, value: string) => {
    setCredentials((previous) => ({ ...previous, [field]: value }))
  }

  const selectKind = (next: ProtocolKind) => {
    const nextProtocol = PROTOCOLS.find((protocol) => protocol.kind === next) ?? PROTOCOLS[0]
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

    if (kind === 'naive' || kind === 'mixed') put('username', credentials.username)
    if (kind === 'hysteria2' || kind === 'tuic' || kind === 'anytls' || kind === 'naive' || kind === 'shadowtls' || kind === 'shadowsocks' || kind === 'mixed') {
      put('password', credentials.primaryPassword)
    }
    if (kind === 'tuic' || kind === 'vmess-httpupgrade' || kind === 'vmess-ws') put('uuid', credentials.uuid)
    if (kind === 'snell') put('psk', credentials.psk)
    if (kind === 'shadowtls') put('inner_password', credentials.innerPassword)
    if (kind === 'hysteria2') {
      put('obfs', credentials.obfs === 'salamander' ? 'salamander' : 'off', true)
      if (credentials.obfs === 'salamander') put('obfs_password', credentials.obfsPassword)
    }
    if (kind === 'anytls' || kind === 'shadowtls' || kind === 'vmess-httpupgrade' || kind === 'vmess-ws') {
      put('client_fingerprint', credentials.fingerprint)
    }
    return payload
  }

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault()
    if (!reqIdRef.current) {
      reqIdRef.current = `${Date.now()}-${Math.random().toString(36).slice(2, 10)}`
    }
    const ok = await onSubmit({
      kind,
      name: name.trim() || node?.name || current.defaultName,
      port: port.trim(),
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
      <form onSubmit={handleSubmit} className="space-y-4">
        {node ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/80 px-3.5 py-3">
            <div className="flex items-center gap-2 min-w-0">
              <span className="font-semibold text-sm text-slate-900 truncate">{node.name}</span>
              <span className="px-2 py-0.5 rounded-full text-[11px] font-semibold border border-slate-200 bg-white text-slate-600">
                {node.kind_label}
              </span>
            </div>
            <span className="text-xs tabular-nums text-slate-500">{t('端口')} {port.trim() || node.port}</span>
          </div>
        ) : (
          <div>
            <label htmlFor="node-kind" className="block text-xs font-semibold text-slate-700 mb-1.5">
              {t('协议类型')}
            </label>
            <select
              id="node-kind"
              value={kind}
              onChange={(event) => selectKind(event.target.value as ProtocolKind)}
              className="sg-input w-full h-10 px-3 text-sm"
            >
              {ADD_PROTOCOLS.map((protocol) => (
                <option key={protocol.kind} value={protocol.kind}>
                  {protocol.label}
                </option>
              ))}
            </select>
            <p className="mt-2 text-xs font-medium leading-relaxed text-slate-600 flex items-start gap-1.5">
              <span className="inline-block w-1.5 h-1.5 rounded-full bg-[var(--sg-live)] shrink-0 mt-1.5" />
              <span><bdi>{current.label}</bdi>：{currentDesc}</span>
            </p>
          </div>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field
            id="node-name"
            label={t('节点名称')}
            value={name}
            onChange={setName}
            placeholder={t('默认 {name}', { name: current.defaultName })}
            mono={false}
          />
          <Field
            id="node-port"
            label={t('监听端口')}
            value={port}
            onChange={setPort}
            placeholder={node ? String(node.port) : t('留空随机端口')}
          />
        </div>

        <section className="rounded-xl border border-slate-200 bg-slate-50/80 p-4 space-y-4">
          <div className="flex items-start gap-3">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg shrink-0 bg-sky-50 text-sky-700 border border-sky-100">
              <KeyRound size={15} />
            </span>
            <div className="min-w-0">
              <h4 className="text-sm font-bold text-slate-900">{t('连接与协议参数')}</h4>
              <p className="mt-0.5 text-xs leading-relaxed text-slate-500">
                {node
                  ? t('当前值已明文回填。只修改需要变化的字段；将某个凭证留空可单独重新生成。')
                  : t('凭证留空会自动生成安全随机值；填写后以你的输入为准。')}
              </p>
            </div>
          </div>

          {kind === 'hysteria2' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field
                id="node-password"
                label={t('密码')}
                value={credentials.primaryPassword}
                onChange={(value) => setCredential('primaryPassword', value)}
                placeholder={secretHelp(node, t, 'password')}
              />
              <div>
                <label htmlFor="hy2-obfs" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('UDP 混淆')}
                </label>
                <select
                  id="hy2-obfs"
                  value={credentials.obfs}
                  onChange={(event) => setCredential('obfs', event.target.value)}
                  className="sg-input w-full h-10 px-3 text-sm"
                >
                  <option value="off">{t('关闭')}</option>
                  <option value="salamander">Salamander</option>
                </select>
              </div>
              {credentials.obfs === 'salamander' && (
                <Field
                  id="hy2-obfs-password"
                  label={t('混淆密码')}
                  value={credentials.obfsPassword}
                  onChange={(value) => setCredential('obfsPassword', value)}
                  placeholder={node ? secretHelp(node, t, 'password') : t('留空自动生成')}
                />
              )}
            </div>
          )}

          {kind === 'tuic' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="tuic-uuid" label="UUID" value={credentials.uuid} onChange={(value) => setCredential('uuid', value)} help={secretHelp(node, t, 'uuid')} />
              <Field id="tuic-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} help={secretHelp(node, t, 'password')} />
              <div>
                <label htmlFor="tuic-cc" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('拥塞控制')}
                </label>
                <select id="tuic-cc" value={tuicCC} onChange={(event) => setTuicCC(event.target.value)} className="sg-input w-full h-10 px-3 text-sm">
                  <option value="bbr">{t('bbr（默认）')}</option>
                  <option value="cubic">cubic</option>
                  <option value="new_reno">new_reno</option>
                </select>
              </div>
            </div>
          )}

          {kind === 'anytls' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="anytls-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} help={secretHelp(node, t, 'password')} />
              <div>
                <label htmlFor="anytls-fingerprint" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('客户端 TLS 指纹')}
                </label>
                <select id="anytls-fingerprint" value={credentials.fingerprint} onChange={(event) => setCredential('fingerprint', event.target.value)} className="sg-input w-full h-10 px-3 text-sm">
                  <option value="">{node ? t('留空自动重新选择') : t('留空自动选择')}</option>
                  {FINGERPRINTS.map((fingerprint) => <option key={fingerprint} value={fingerprint}>{fingerprint}</option>)}
                </select>
              </div>
            </div>
          )}

          {kind === 'naive' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="naive-username" label={t('用户名')} value={credentials.username} onChange={(value) => setCredential('username', value)} help={secretHelp(node, t, 'username')} />
              <Field id="naive-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} help={secretHelp(node, t, 'password')} />
            </div>
          )}

          {kind === 'snell' && (
            <Field id="snell-psk" label={t('预共享密钥（PSK）')} value={credentials.psk} onChange={(value) => setCredential('psk', value)} help={secretHelp(node, t, 'psk')} />
          )}

          {kind === 'shadowtls' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="st-password" label={t('外层密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} help={secretHelp(node, t, 'password')} />
              <Field id="st-inner-password" label={t('内部 Shadowsocks 密码')} value={credentials.innerPassword} onChange={(value) => setCredential('innerPassword', value)} help={secretHelp(node, t, 'password')} />
              <Field id="st-sni" label={t('握手伪装域名（SNI）')} value={sni} onChange={setSni} placeholder={node?.sni || t('留空随机（如 www.microsoft.com）')} />
              <div>
                <label htmlFor="st-fingerprint" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('客户端 TLS 指纹')}
                </label>
                <select id="st-fingerprint" value={credentials.fingerprint} onChange={(event) => setCredential('fingerprint', event.target.value)} className="sg-input w-full h-10 px-3 text-sm">
                  <option value="">{node ? t('留空自动重新选择') : t('留空自动选择')}</option>
                  {FINGERPRINTS.map((fingerprint) => <option key={fingerprint} value={fingerprint}>{fingerprint}</option>)}
                </select>
              </div>
            </div>
          )}

          {(kind === 'vmess-httpupgrade' || kind === 'vmess-ws') && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="vmess-uuid" label="UUID" value={credentials.uuid} onChange={(value) => setCredential('uuid', value)} help={secretHelp(node, t, 'uuid')} />
              <Field id="ws-host" label={t('CDN / Host（可选）')} value={wsHost} onChange={setWsHost} placeholder={t('留空默认使用面板域名')} />
              <Field id="ws-path" label={kind === 'vmess-ws' ? 'WebSocket Path' : t('HTTPUpgrade 路径（可选）')} value={wsPath} onChange={setWsPath} placeholder={node?.ws_path || t('留空自动生成随机路径')} />
              <div>
                <label htmlFor="vmess-fingerprint" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                  {t('客户端 TLS 指纹')}
                </label>
                <select id="vmess-fingerprint" value={credentials.fingerprint} onChange={(event) => setCredential('fingerprint', event.target.value)} className="sg-input w-full h-10 px-3 text-sm">
                  <option value="">{node ? t('留空自动重新选择') : t('留空自动选择')}</option>
                  {FINGERPRINTS.map((fingerprint) => <option key={fingerprint} value={fingerprint}>{fingerprint}</option>)}
                </select>
              </div>
            </div>
          )}

          {kind === 'shadowsocks' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="ss-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} help={secretHelp(node, t, 'password')} />
              <Field id="ss-method" label={t('加密方式')} value="aes-256-gcm" readOnly />
            </div>
          )}

          {kind === 'mixed' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field id="mixed-username" label={t('用户名')} value={credentials.username} onChange={(value) => setCredential('username', value)} help={secretHelp(node, t, 'username')} />
              <Field id="mixed-password" label={t('密码')} value={credentials.primaryPassword} onChange={(value) => setCredential('primaryPassword', value)} help={secretHelp(node, t, 'password')} />
            </div>
          )}
        </section>

        <div className="flex items-center justify-end gap-2.5 pt-2">
          <button type="button" onClick={handleClose} className="sg-btn-secondary sg-btn-md">
            {t('取消')}
          </button>
          <button type="submit" disabled={busy} className="sg-btn-primary sg-btn-md">
            {busy && <Spinner size={14} />}
            {node ? (busy ? t('保存中…') : t('保存节点草稿')) : (busy ? t('正在添加…') : t('添加入站节点'))}
          </button>
        </div>
      </form>
    </Modal>
  )
}
