import { useEffect, useRef, useState, type FormEvent } from 'react'
import { AlertTriangle, KeyRound } from 'lucide-react'
import { Modal } from './Modal'
import { Spinner } from './Spinner'
import type { InboundView, ProtocolKind } from '../lib/types'

export interface AddNodePayload {
  kind: ProtocolKind
  name: string
  port: string
  tuic_cc: string
  sni: string
  ws_host: string
  ws_path: string
  req_id: string
}

interface AddNodeModalProps {
  open: boolean
  node?: InboundView
  busy: boolean
  resetBusy?: boolean
  t: (k: string, params?: Record<string, string | number>) => string
  onClose: () => void
  onSubmit: (payload: AddNodePayload) => Promise<boolean>
  onResetPassword?: () => Promise<boolean>
}

const PROTOCOLS: Array<{ kind: ProtocolKind; label: string; defaultName: string }> = [
  { kind: 'hysteria2', label: 'Hysteria2', defaultName: 'Hysteria2' },
  { kind: 'tuic', label: 'TUIC', defaultName: 'TUIC' },
  { kind: 'anytls', label: 'AnyTLS', defaultName: 'AnyTLS' },
  { kind: 'naive', label: 'NaiveProxy', defaultName: 'NaiveProxy' },
  { kind: 'snell', label: 'Snell v6', defaultName: 'Snell' },
  { kind: 'shadowtls', label: 'ShadowTLS v3', defaultName: 'ShadowTLS' },
  { kind: 'vmess-httpupgrade', label: 'VMess + HTTPUpgrade', defaultName: 'VMess-HTTPUpgrade' },
  { kind: 'shadowsocks', label: 'Shadowsocks', defaultName: 'Shadowsocks' },
  { kind: 'mixed', label: 'Mixed', defaultName: 'Mixed' },
]

export function AddNodeModal({
  open,
  node,
  busy,
  resetBusy,
  t,
  onClose,
  onSubmit,
  onResetPassword,
}: AddNodeModalProps) {
  const [kind, setKind] = useState<ProtocolKind>(node?.kind ?? 'hysteria2')
  const [name, setName] = useState(node?.name ?? 'Hysteria2')
  const [port, setPort] = useState(node ? String(node.port) : '')
  const [tuicCC, setTuicCC] = useState(node?.congestion_control ?? 'bbr')
  const [sni, setSni] = useState(node?.sni ?? '')
  const [wsHost, setWsHost] = useState(node?.ws_host ?? '')
  const [wsPath, setWsPath] = useState(node?.ws_path ?? '')
  const [resetConfirm, setResetConfirm] = useState(false)
  const [resetting, setResetting] = useState(false)
  const reqIdRef = useRef('')

  const current = PROTOCOLS.find((p) => p.kind === kind) ?? PROTOCOLS[0]
  const currentDesc =
    kind === 'hysteria2'
      ? t('高速 QUIC / UDP 协议，默认标准 HTTP/3 伪装，无需混淆')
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
                  : kind === 'shadowsocks'
                    ? t('原版 Shadowsocks（aes-256-gcm），兼容全平台客户端，适合中转或落地机使用')
                    : t('基础 HTTP / SOCKS5 混合代理，带随机账号密码，不含 TLS 加密')

  useEffect(() => {
    reqIdRef.current = ''
  }, [kind, name, port, tuicCC, sni, wsHost, wsPath])

  const selectKind = (next: ProtocolKind) => {
    const prevDef = current.defaultName
    const nextProto = PROTOCOLS.find((p) => p.kind === next) ?? PROTOCOLS[0]
    if (!name.trim() || name.trim() === prevDef) {
      setName(nextProto.defaultName)
    }
    setKind(next)
  }

  const handleClose = () => {
    if (busy) return
    setResetConfirm(false)
    onClose()
  }

  const handleReset = async () => {
    if (!onResetPassword || resetting) return
    setResetting(true)
    try {
      const ok = await onResetPassword()
      if (ok) setResetConfirm(false)
    } finally {
      setResetting(false)
    }
  }

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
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
      req_id: reqIdRef.current,
    })
    if (ok) {
      reqIdRef.current = ''
      setPort('')
      setSni('')
      setWsHost('')
      setWsPath('')
      setName(current.defaultName)
      onClose()
    }
  }

  return (
    <Modal open={open} title={node ? t('编辑节点') : t('添加节点')} closeLabel={t('关闭')} maxWidth="max-w-xl" onClose={handleClose}>
      <form onSubmit={handleSubmit} className="space-y-4">
        {node ? (
          <div
            className="rounded-xl border px-3.5 py-3 flex flex-wrap items-center gap-2.5"
            style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
          >
            <span className="font-semibold text-sm">{node.name}</span>
            <span
              className="px-2 py-0.5 rounded-full text-[11px] font-semibold border"
              style={{
                background: 'var(--sg-surface)',
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-text-secondary)',
              }}
            >
              {node.kind_label}
            </span>
          </div>
        ) : <div>
          <label className="block text-xs font-medium mb-2" style={{ color: 'var(--sg-text-secondary)' }}>
            {t('协议类型')}
          </label>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-2" role="radiogroup" aria-label={t('协议类型')}>
            {PROTOCOLS.map((p) => {
              const active = p.kind === kind
              return (
                <button
                  key={p.kind}
                  type="button"
                  role="radio"
                  aria-checked={active}
                  onClick={() => selectKind(p.kind)}
                  className="h-10 px-2 rounded-xl text-xs font-semibold border transition-all truncate"
                  style={
                    active
                      ? {
                          background: 'var(--sg-accent)',
                          color: 'var(--sg-accent-fg)',
                          borderColor: 'transparent',
                        }
                      : {
                          background: 'var(--sg-surface-muted)',
                          color: 'var(--sg-text)',
                          borderColor: 'var(--sg-border)',
                        }
                  }
                >
                  {p.label}
                </button>
              )
            })}
          </div>
          <p className="mt-2.5 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
            {currentDesc}
          </p>
        </div>}

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label htmlFor="node-name" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
              {t('节点名称')}
            </label>
            <input
              id="node-name"
              data-autofocus
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t('默认 {name}', { name: current.defaultName })}
              className="sg-input w-full h-10 px-3 text-sm"
            />
          </div>
          <div>
            <label htmlFor="node-port" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
              {t('监听端口')}
            </label>
            <input
              id="node-port"
              type="text"
              inputMode="numeric"
              value={port}
              onChange={(e) => setPort(e.target.value)}
              placeholder={node ? String(node.port) : t('留空随机端口')}
              className="sg-input w-full h-10 px-3 text-sm font-mono tabular-nums"
            />
          </div>
        </div>

        {kind === 'tuic' && (
          <div>
            <label htmlFor="tuic-cc" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
              {t('拥塞控制')}
            </label>
            <select
              id="tuic-cc"
              value={tuicCC}
              onChange={(e) => setTuicCC(e.target.value)}
              className="sg-input w-full h-10 px-3 text-sm"
            >
              <option value="bbr">{t('bbr（默认）')}</option>
              <option value="cubic">cubic</option>
              <option value="new_reno">new_reno</option>
            </select>
          </div>
        )}

        {kind === 'shadowtls' && (
          <div>
            <label htmlFor="st-sni" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
              {t('握手伪装域名（SNI，可选）')}
            </label>
            <input
              id="st-sni"
              dir="ltr"
              type="text"
              value={sni}
              onChange={(e) => setSni(e.target.value)}
              placeholder={node?.sni || t('留空随机（如 www.microsoft.com）')}
              className="sg-input w-full h-10 px-3 text-sm font-mono"
            />
          </div>
        )}

        {(kind === 'vmess-httpupgrade' || kind === 'vmess-ws') && (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label htmlFor="ws-host" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                {kind === 'vmess-ws' ? 'CDN / WebSocket Host' : t('CDN / HTTPUpgrade Host（可选）')}
              </label>
              <input
                id="ws-host"
                dir="ltr"
                type="text"
                value={wsHost}
                onChange={(e) => setWsHost(e.target.value)}
                placeholder={t('留空默认使用面板域名')}
                className="sg-input w-full h-10 px-3 text-sm font-mono"
              />
            </div>
            <div>
              <label htmlFor="ws-path" className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
                {kind === 'vmess-ws' ? 'WebSocket Path' : t('HTTPUpgrade 路径（可选）')}
              </label>
              <input
                id="ws-path"
                dir="ltr"
                type="text"
                value={wsPath}
                onChange={(e) => setWsPath(e.target.value)}
                placeholder={node?.ws_path || t('留空自动生成随机路径')}
                className="sg-input w-full h-10 px-3 text-sm font-mono"
              />
            </div>
          </div>
        )}

        {node?.can_reset_password && onResetPassword && (
          <section
            className="rounded-xl border p-3.5"
            style={{
              background: 'var(--sg-surface-muted)',
              borderColor: 'var(--sg-border)',
            }}
          >
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-start gap-2.5 min-w-0 flex-[1_1_14rem]">
                <span
                  className="inline-flex h-8 w-8 items-center justify-center rounded-lg shrink-0"
                  style={{ background: 'var(--sg-warn-bg)', color: 'var(--sg-warn)' }}
                >
                  <KeyRound size={15} />
                </span>
                <div className="min-w-0">
                  <h4 className="text-sm font-semibold">{t('重置密码')}</h4>
                  <p className="mt-0.5 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                    {t('确定重置节点「{name}」的凭证？点顶部「应用配置」后生效，客户端需要重新更新订阅。', { name: node.name })}
                  </p>
                </div>
              </div>
              {!resetConfirm && (
                <button
                  type="button"
                  disabled={!!busy || resetting || !!resetBusy}
                  onClick={() => setResetConfirm(true)}
                  className="sg-btn-secondary sg-btn-sm shrink-0"
                >
                  <KeyRound size={13} />
                  {t('重置密码')}
                </button>
              )}
            </div>
            {resetConfirm && (
              <div
                className="mt-3 rounded-lg border px-3 py-2.5"
                style={{
                  background: 'var(--sg-warn-bg)',
                  borderColor: 'var(--sg-warn-border)',
                }}
              >
                <div className="flex items-center justify-end gap-2">
                  <AlertTriangle size={14} className="me-auto shrink-0" style={{ color: 'var(--sg-warn)' }} />
                  <button
                    type="button"
                    disabled={resetting || !!resetBusy}
                    onClick={() => setResetConfirm(false)}
                    className="sg-btn-secondary sg-btn-sm"
                  >
                    {t('取消')}
                  </button>
                  <button
                    type="button"
                    disabled={resetting || !!resetBusy}
                    onClick={() => void handleReset()}
                    className="sg-btn-danger sg-btn-sm"
                  >
                    {resetting || resetBusy ? <Spinner size={13} /> : <KeyRound size={13} />}
                    {resetting || resetBusy ? t('重置中…') : t('确认重置')}
                  </button>
                </div>
              </div>
            )}
          </section>
        )}

        <div className="flex items-center justify-end gap-2.5 pt-2">
          <button type="button" onClick={handleClose} className="sg-btn-secondary sg-btn-md">
            {t('取消')}
          </button>
          <button type="submit" disabled={busy || resetting || !!resetBusy} className="sg-btn-primary sg-btn-md">
            {busy && <Spinner size={14} />}
            {node ? (busy ? t('保存中…') : t('保存节点草稿')) : (busy ? t('正在添加…') : t('添加入站节点'))}
          </button>
        </div>
      </form>
    </Modal>
  )
}
