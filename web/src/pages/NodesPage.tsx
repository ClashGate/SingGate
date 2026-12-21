import { useMemo } from 'react'
import { Check, Copy } from 'lucide-react'
import { Spinner } from '../components/Spinner'
import type { ClientState, InboundView } from '../lib/types'

interface NodesPageProps {
  state: ClientState
  busyKey: string
  copiedKey: string
  t: (k: string, params?: Record<string, string | number>) => string
  onCopy: (text: string, key: string) => void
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
  copiedKey,
  t,
  onCopy,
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
    <div id="nodes-panel" className="space-y-4">
      <section className="sg-card rounded-2xl p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
          <div className="flex items-center gap-2.5 flex-wrap min-w-0">
            <h2 className="text-base font-bold text-slate-900 tracking-tight">{t('入站节点')}</h2>
            <div className="sg-node-sum">
              <span
                className={`sg-node-count is-live ${counts.live === 0 ? 'is-zero' : ''}`}
                title={t('当前生效的节点数')}
              >
                <span className="sg-node-dot" />
                {t('运行中')} <bdi dir="ltr">{counts.live}</bdi>
              </span>
              {counts.pending > 0 && (
                <span className="sg-node-count is-pending">
                  <span className="sg-node-dot" />
                  {t('待应用')} <bdi dir="ltr">{counts.pending}</bdi>
                </span>
              )}
              {counts.down > 0 && (
                <span className="sg-node-count is-down">
                  <span className="sg-node-dot" />
                  {t('未运行')} <bdi dir="ltr">{counts.down}</bdi>
                </span>
              )}
            </div>
          </div>

          <button
            id="add-node-btn"
            type="button"
            onClick={onOpenAddModal}
            className="sg-btn-primary sg-btn-sm"
          >
            {t('添加节点')}
          </button>
        </div>

        {state.inbounds.length === 0 ? (
          <div className="py-8 px-4 rounded-2xl border border-dashed border-slate-200 bg-slate-50/40 text-center text-sm text-slate-500">
            {t('暂无入站节点，点击右上角「添加节点」创建第一个代理入口。')}
          </div>
        ) : (
          <div className="divide-y divide-slate-100 border border-slate-200/80 rounded-2xl overflow-hidden">
            {state.inbounds.map((item) => {
              const itemState = nodeState(item)
              const deleting = busyKey === `del-${item.key}`
              const copyKey = `node-config:${item.id}`
              const copied = copiedKey === copyKey
              return (
                <div
                  key={item.key}
                  className={`p-4 transition flex flex-wrap items-center justify-between gap-3 ${
                    item.pending_delete ? 'bg-slate-50/70' : 'hover:bg-sky-50/35'
                  }`}
                >
                  <div className="space-y-1 min-w-0 flex-[1_1_12rem]">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span
                        className={`font-bold text-sm sg-wrap ${
                          item.pending_delete ? 'text-slate-400 line-through' : 'text-slate-900'
                        }`}
                      >
                        {item.name}
                      </span>
                      <span
                        className={`sg-node-proto is-${itemState}`}
                        title={stateLabel(item)}
                      >
                        {item.kind_label}
                        <span className="sr-only">: {stateLabel(item)}</span>
                      </span>
                    </div>
                    <div className="text-xs text-slate-500 tabular-nums flex items-center gap-2 flex-wrap">
                      <span>
                        {t('端口')} <bdi dir="ltr" className="font-mono">{item.port}</bdi>
                      </span>
                      {!item.pending_delete && (
                        <>
                          <span className="text-slate-300" aria-hidden="true">·</span>
                          <span>
                            {t('流量')}{' '}
                            <bdi dir="ltr" className="font-mono">
                              {item.traffic_display || '0 B'}
                            </bdi>
                          </span>
                        </>
                      )}
                    </div>
                  </div>

                  {item.pending_delete ? (
                    <div className="text-xs text-slate-500">
                      {t('点顶部「应用配置」后删除')}
                    </div>
                  ) : (
                    <div className="flex items-center gap-2 flex-wrap min-w-0 max-w-full">
                      <button
                        type="button"
                        disabled={!item.outbound_json}
                        title={item.outbound_json ? t('复制 sing-box 出站配置') : t('应用配置后可复制')}
                        onClick={() => onCopy(item.outbound_json, copyKey)}
                        className="sg-btn-secondary sg-btn-sm"
                      >
                        {copied ? <Check size={14} /> : <Copy size={14} />}
                        {copied ? t('已复制') : t('复制配置')}
                      </button>
                      <button
                        type="button"
                        disabled={!!busyKey}
                        onClick={() => onOpenEditModal(item)}
                        className="sg-btn-secondary sg-btn-sm"
                      >
                        {t('编辑节点')}
                      </button>
                      <button
                        type="button"
                        disabled={deleting}
                        onClick={() => onDeleteInbound(item)}
                        className="sg-btn-danger sg-btn-sm"
                      >
                        {deleting && <Spinner size={13} />}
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
    </div>
  )
}
