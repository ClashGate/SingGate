import { useMemo } from 'react'
import { Pencil, Plus, Server, Trash2 } from 'lucide-react'
import { Spinner } from '../components/Spinner'
import type { ClientState, InboundView } from '../lib/types'

interface NodesPageProps {
  state: ClientState
  busyKey: string
  t: (k: string, params?: Record<string, string | number>) => string
  onOpenAddModal: () => void
  onOpenEditModal: (item: InboundView) => void
  onDeleteInbound: (item: InboundView) => void
}

function nodeState(item: InboundView): 'live' | 'pending' | 'down' {
  if (item.pending_reload || item.pending_delete) return 'pending'
  return item.listening ? 'live' : 'down'
}

export function NodesPage({
  state,
  busyKey,
  t,
  onOpenAddModal,
  onOpenEditModal,
  onDeleteInbound,
}: NodesPageProps) {
  const counts = useMemo(() => {
    const values = { live: 0, pending: 0, down: 0 }
    for (const item of state.inbounds) values[nodeState(item)] += 1
    return values
  }, [state.inbounds])

  const stateLabel = (item: InboundView) => {
    if (item.pending_delete) return t('待删除')
    if (item.pending_reload) return t('待应用')
    return item.listening ? t('运行中') : t('未运行')
  }

  return (
    <section className="sg-card p-5 sm:p-6">
      <div className="flex flex-wrap items-center justify-between gap-3 mb-5">
        <div className="flex items-center gap-3 flex-wrap min-w-0">
          <div className="flex items-center gap-2.5">
            <span
              className="inline-flex h-8 w-8 items-center justify-center rounded-lg shrink-0"
              style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
            >
              <Server size={16} />
            </span>
            <h2 className="text-base font-bold tracking-tight">{t('入站节点')}</h2>
          </div>
          <div className="flex items-center gap-1.5 flex-wrap">
            <span
              title={t('当前生效的节点数')}
              className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-semibold border tabular-nums"
              style={{
                background: 'var(--sg-live-bg)',
                borderColor: 'var(--sg-live-border)',
                color: 'var(--sg-live)',
                opacity: counts.live > 0 ? 1 : 0.65,
              }}
            >
              <span className="w-1.5 h-1.5 rounded-full" style={{ background: 'var(--sg-live)' }} />
              {t('运行中')} <bdi dir="ltr">{counts.live}</bdi>
            </span>
            {counts.pending > 0 && (
              <span
                className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-semibold border tabular-nums"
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
                className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-semibold border tabular-nums"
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

        <button type="button" onClick={onOpenAddModal} className="sg-btn-primary sg-btn-sm">
          <Plus size={14} />
          {t('添加节点')}
        </button>
      </div>

      {state.inbounds.length === 0 ? (
        <div
          className="py-10 px-4 rounded-2xl border border-dashed text-center space-y-3"
          style={{
            borderColor: 'var(--sg-border-strong)',
            background: 'var(--sg-surface-muted)',
            color: 'var(--sg-text-muted)',
          }}
        >
          <span
            className="mx-auto h-10 w-10 rounded-xl flex items-center justify-center"
            style={{ background: 'var(--sg-surface)', color: 'var(--sg-text-muted)' }}
          >
            <Server size={18} />
          </span>
          <p className="text-sm max-w-lg mx-auto leading-relaxed">
            {t('暂无入站节点，点击右上角「添加节点」创建第一个代理入口。')}
          </p>
          <button type="button" onClick={onOpenAddModal} className="sg-btn-primary sg-btn-sm">
            <Plus size={14} />
            {t('添加节点')}
          </button>
        </div>
      ) : (
        <div
          className="divide-y rounded-2xl border overflow-hidden"
          style={{ borderColor: 'var(--sg-border)' }}
        >
          {state.inbounds.map((item) => {
            const itemState = nodeState(item)
            const statusText = stateLabel(item)
            const deleting = busyKey === `del-${item.key}`
            return (
              <div
                key={item.key}
                className="p-4 transition-colors flex flex-wrap items-center justify-between gap-3"
                style={{
                  borderColor: 'var(--sg-border)',
                  background: item.pending_delete ? 'var(--sg-surface-muted)' : undefined,
                }}
              >
                <div className="space-y-1.5 min-w-0 flex-[1_1_14rem]">
                  <div className="flex items-center gap-2.5 flex-wrap">
                    <span
                      className={`font-semibold text-sm sg-wrap ${item.pending_delete ? 'line-through opacity-55' : ''}`}
                    >
                      {item.name}
                    </span>
                    <span className={`sg-proto-tag is-${itemState}`} title={statusText}>
                      {item.kind_label}
                      <span className="sr-only">: {statusText}</span>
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
                        <bdi dir="ltr" className="font-mono">SNI {item.sni}</bdi>
                      </>
                    )}
                    {item.ws_path && (
                      <>
                        <span aria-hidden="true">·</span>
                        <bdi dir="ltr" className="font-mono">WS {item.ws_path}</bdi>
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
                      disabled={!!busyKey}
                      onClick={() => onOpenEditModal(item)}
                      className="sg-btn-secondary sg-btn-sm"
                    >
                      <Pencil size={13} />
                      {t('编辑节点')}
                    </button>
                    <button
                      type="button"
                      disabled={deleting}
                      onClick={() => onDeleteInbound(item)}
                      className="sg-btn-danger sg-btn-sm"
                    >
                      {deleting ? <Spinner size={13} /> : <Trash2 size={13} />}
                      {deleting ? t('删除中…') : t('删除')}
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
