import { useMemo } from 'react'
import { Check, Code2, Copy, KeyRound, Link2, Pencil, Plus, QrCode, Trash2 } from 'lucide-react'
import { Spinner } from '../components/Spinner'
import type { ClientState, InboundView } from '../lib/types'

interface NodesPageProps {
  state: ClientState
  busyKey: string
  copiedKey: string
  t: (k: string, params?: Record<string, string | number>) => string
  onCopy: (text: string, key: string) => void
  onWarnToast: (msg: string) => void
  onOpenAddModal: () => void
  onOpenEditModal: (item: InboundView) => void
  onOpenNodeQr: (item: InboundView) => void
  onResetInbound: (item: InboundView) => void
  onDeleteInbound: (item: InboundView) => void
}

function nodeState(item: InboundView): 'live' | 'pending' | 'down' {
  if (item.pending_reload || item.pending_delete) return 'pending'
  return item.listening ? 'live' : 'down'
}

export function NodesPage({
  state,
  busyKey,
  copiedKey,
  t,
  onCopy,
  onWarnToast,
  onOpenAddModal,
  onOpenEditModal,
  onOpenNodeQr,
  onResetInbound,
  onDeleteInbound,
}: NodesPageProps) {
  const counts = useMemo(() => {
    const c = { live: 0, pending: 0, down: 0 }
    for (const item of state.inbounds) c[nodeState(item)] += 1
    return c
  }, [state.inbounds])

  const hasPending = useMemo(
    () => state.inbounds.some((i) => i.pending_reload || i.pending_delete),
    [state.inbounds]
  )

  const stateLabel = (item: InboundView) => {
    if (item.pending_delete) return t('待删除')
    if (item.pending_reload) return t('待应用')
    return item.listening ? t('运行中') : t('未运行')
  }

  const handleCopyLink = (item: InboundView) => {
    if (item.pending_reload || !item.share_uri) {
      onWarnToast(t('节点还没有生效，请先点顶部「应用配置」再复制'))
      return
    }
    onCopy(item.share_uri, `uri-${item.key}`)
  }

  const handleCopyJson = (item: InboundView) => {
    if (item.pending_reload || !item.outbound_json) {
      onWarnToast(t('节点还没有生效，请先点顶部「应用配置」再复制'))
      return
    }
    onCopy(item.outbound_json, `json-${item.key}`)
  }

  const handleOpenQr = (item: InboundView) => {
    if (item.pending_reload || !item.share_uri) {
      onWarnToast(t('节点还没有生效，请先点顶部「应用配置」再复制'))
      return
    }
    onOpenNodeQr(item)
  }

  const handleCopyAll = () => {
    if (hasPending) {
      onWarnToast(t('有节点还没有生效，请先点顶部「应用配置」再复制'))
      return
    }
    if (state.all_outbounds_json) {
      onCopy(state.all_outbounds_json, 'all-outbounds')
    }
  }

  return (
    <section className="sg-card p-5 sm:p-6">
      {/* Header with state counts (ClashGate 1.56: header counts, no per-row status pills) */}
      <div className="flex flex-wrap items-center justify-between gap-3 mb-5">
        <div className="flex items-center gap-3 flex-wrap min-w-0">
          <h2 className="text-[15px] font-semibold tracking-tight">{t('入站节点')}</h2>
          <div className="flex items-center gap-1.5 flex-wrap">
            <span
              title={t('当前生效的节点数')}
              className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-medium border tabular-nums"
              style={{
                background: 'var(--sg-surface-muted)',
                borderColor: 'var(--sg-border)',
                color: counts.live > 0 ? 'var(--sg-text)' : 'var(--sg-text-muted)',
              }}
            >
              <span
                className="w-1.5 h-1.5 rounded-full"
                style={{ background: counts.live > 0 ? 'var(--sg-live)' : 'var(--sg-text-muted)' }}
              />
              {t('运行中')} <bdi dir="ltr">{counts.live}</bdi>
            </span>

            {counts.pending > 0 && (
              <span
                className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-medium border tabular-nums"
                style={{
                  background: 'var(--sg-warn-bg)',
                  borderColor: 'var(--sg-warn-border)',
                  color: 'var(--sg-warn)',
                }}
              >
                <span className="w-1.5 h-1.5 rounded-full" style={{ background: 'var(--sg-warn)' }} />
                {t('待应用')} <bdi dir="ltr">{counts.pending}</bdi>
              </span>
            )}

            {counts.down > 0 && (
              <span
                className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-medium border tabular-nums"
                style={{
                  background: 'var(--sg-danger-bg)',
                  borderColor: 'var(--sg-danger-border)',
                  color: 'var(--sg-danger)',
                }}
              >
                <span className="w-1.5 h-1.5 rounded-full" style={{ background: 'var(--sg-danger)' }} />
                {t('未运行')} <bdi dir="ltr">{counts.down}</bdi>
              </span>
            )}
          </div>
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          {state.inbounds.length > 0 && (
            <button type="button" onClick={handleCopyAll} className="sg-btn-secondary sg-btn-sm">
              {copiedKey === 'all-outbounds' ? <Check size={13} /> : <Copy size={13} />}
              {copiedKey === 'all-outbounds' ? t('已复制全部') : t('复制全部配置')}
            </button>
          )}
          <button type="button" onClick={onOpenAddModal} className="sg-btn-primary sg-btn-sm">
            <Plus size={14} />
            {t('添加节点')}
          </button>
        </div>
      </div>

      {state.inbounds.length === 0 ? (
        <div
          className="py-12 px-4 rounded-2xl border border-dashed text-center text-sm"
          style={{
            borderColor: 'var(--sg-border-strong)',
            background: 'var(--sg-surface-muted)',
            color: 'var(--sg-text-muted)',
          }}
        >
          {t('暂无入站节点，点击右上角「添加节点」创建第一个代理入口。')}
        </div>
      ) : (
        <div
          className="divide-y rounded-2xl border overflow-hidden"
          style={{ borderColor: 'var(--sg-border)' }}
        >
          {state.inbounds.map((item) => {
            const st = nodeState(item)
            const stText = stateLabel(item)
            const isResetBusy = busyKey === `rst-${item.key}`
            const isDelBusy = busyKey === `del-${item.key}`

            return (
              <div
                key={item.key}
                className="p-4 transition-colors flex flex-wrap items-center justify-between gap-3"
                style={{
                  borderColor: 'var(--sg-border)',
                  background: item.pending_delete ? 'var(--sg-surface-muted)' : undefined,
                }}
              >
                <div className="space-y-1.5 min-w-0 flex-[1_1_13rem]">
                  <div className="flex items-center gap-2.5 flex-wrap">
                    <span
                      className={`font-semibold text-sm sg-wrap ${item.pending_delete ? 'line-through opacity-55' : ''}`}
                    >
                      {item.name}
                    </span>
                    <span className={`sg-proto-tag is-${st}`} title={stText}>
                      {item.kind_label}
                      <span className="sr-only">: {stText}</span>
                    </span>
                  </div>
                  <div
                    className="text-xs tabular-nums flex items-center gap-2 flex-wrap"
                    style={{ color: 'var(--sg-text-muted)' }}
                  >
                    <span>
                      {t('端口')}{' '}
                      <bdi dir="ltr" className="font-mono font-medium" style={{ color: 'var(--sg-text-secondary)' }}>
                        {item.port}
                      </bdi>
                    </span>
                    {item.congestion_control && (
                      <>
                        <span aria-hidden="true">·</span>
                        <span className="font-mono">{item.congestion_control}</span>
                      </>
                    )}
                    {item.sni && (
                      <>
                        <span aria-hidden="true">·</span>
                        <bdi dir="ltr" className="font-mono">
                          SNI {item.sni}
                        </bdi>
                      </>
                    )}
                    {item.ws_path && (
                      <>
                        <span aria-hidden="true">·</span>
                        <bdi dir="ltr" className="font-mono">
                          WS {item.ws_path}
                        </bdi>
                      </>
                    )}
                    {!item.pending_delete && (
                      <>
                        <span aria-hidden="true">·</span>
                        <span>
                          {t('流量')}{' '}
                          <bdi dir="ltr" className="font-mono font-medium" style={{ color: 'var(--sg-text-secondary)' }}>
                            {item.traffic_display || '0 B'}
                          </bdi>
                        </span>
                      </>
                    )}
                  </div>
                </div>

                {item.pending_delete ? (
                  <div className="text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
                    {t('点顶部「应用配置」后删除')}
                  </div>
                ) : (
                  <div className="flex items-center gap-2 flex-wrap">
                    <button
                      type="button"
                      onClick={() => handleCopyLink(item)}
                      className="sg-btn-secondary sg-btn-sm"
                    >
                      {copiedKey === `uri-${item.key}` ? <Check size={13} /> : <Link2 size={13} />}
                      {copiedKey === `uri-${item.key}` ? t('已复制') : t('复制链接')}
                    </button>
                    <button
                      type="button"
                      onClick={() => handleCopyJson(item)}
                      className="sg-btn-secondary sg-btn-sm"
                    >
                      {copiedKey === `json-${item.key}` ? <Check size={13} /> : <Code2 size={13} />}
                      {copiedKey === `json-${item.key}` ? t('已复制') : t('复制配置')}
                    </button>
                    <button
                      type="button"
                      onClick={() => handleOpenQr(item)}
                      className="sg-btn-secondary sg-btn-sm"
                      aria-label={t('二维码')}
                      title={t('二维码')}
                    >
                      <QrCode size={13} />
                    </button>
                    <button
                      type="button"
                      disabled={!!busyKey}
                      onClick={() => onOpenEditModal(item)}
                      className="sg-btn-secondary sg-btn-sm"
                    >
                      <Pencil size={13} />
                      {t('编辑节点')}
                    </button>
                    {item.can_reset_password && (
                      <button
                        type="button"
                        disabled={isResetBusy}
                        onClick={() => onResetInbound(item)}
                        className="sg-btn-secondary sg-btn-sm"
                      >
                        {isResetBusy ? <Spinner size={13} /> : <KeyRound size={13} />}
                        {isResetBusy ? t('重置中…') : t('重置密码')}
                      </button>
                    )}
                    <button
                      type="button"
                      disabled={isDelBusy}
                      onClick={() => onDeleteInbound(item)}
                      className="sg-btn-danger sg-btn-sm"
                    >
                      {isDelBusy ? <Spinner size={13} /> : <Trash2 size={13} />}
                      {isDelBusy ? t('删除中…') : t('删除')}
                    </button>
                  </div>
                )}
              </div>
            )
          })}
        </div>
      )}
    </section>
  )
}
