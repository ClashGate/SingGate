import { Panel } from '../components/GlassPanel'
import { useMemo } from 'react'
import { Check, Copy, Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react'
import { SgButton } from '../components/AdaptiveControls'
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
  onRefreshInbounds: () => void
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
  onRefreshInbounds,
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

  const refreshing = busyKey === '/api/inbounds/refresh'
  const importedNodes = state.imported_nodes ?? []

  return (
    <div id="nodes-panel" className="space-y-4">
      <Panel className="sg-card rounded-2xl p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
          <div className="flex items-center gap-2.5 flex-wrap min-w-0">
            <h2 className="text-base font-bold text-slate-900 tracking-tight">{t('入站节点')}</h2>
            <div className="sg-node-sum">
              <span
                className={`sg-node-count is-live ${counts.live === 0 ? 'is-zero' : ''}`}
                title={t('当前生效的节点数')}
              >
                {t('运行中')} <bdi dir="ltr">{counts.live}</bdi>
              </span>
              {counts.pending > 0 && (
                <span className="sg-node-count is-pending">
                  {t('待应用')} <bdi dir="ltr">{counts.pending}</bdi>
                </span>
              )}
              {counts.down > 0 && (
                <span className="sg-node-count is-down">
                  {t('未运行')} <bdi dir="ltr">{counts.down}</bdi>
                </span>
              )}
            </div>
          </div>

          <div className="flex items-center gap-2 flex-wrap">
            <SgButton
              id="refresh-nodes-btn"
              tone="secondary"
              size="sm"
              disabled={!!busyKey}
              icon={refreshing ? <Spinner size={14} /> : <RefreshCw size={14} />}
              onClick={onRefreshInbounds}
              title={t('刷新集群节点并重新检测 Clash 协议兼容性')}
            >
              {refreshing ? t('刷新中…') : t('刷新节点')}
            </SgButton>
            <SgButton
              id="add-node-btn"
              icon={<Plus size={16} />}
              tone="primary"
              size="sm"
              onClick={onOpenAddModal}
            >
              {t('添加节点')}
            </SgButton>
          </div>
        </div>

        {state.inbounds.length === 0 ? (
          <div className="py-8 px-4 rounded-2xl border border-dashed border-slate-200 bg-slate-50/40 text-center text-sm text-slate-500">
            {t('暂无入站节点，点击右上角「添加节点」创建第一个代理入口。')}
          </div>
        ) : (
          <div className="divide-y divide-[var(--sg-border)] border-t border-[var(--sg-border)]">
            {state.inbounds.map((item) => {
              const itemState = nodeState(item)
              const deleting = busyKey === `del-${item.key}`
              const linkKey = `node-link:${item.id}`
              const linkCopied = copiedKey === linkKey
              const clashOk = item.clash_compatible !== false
              return (
                <div
                  key={item.key}
                  className={`py-4 px-2.5 last:pb-0 transition flex flex-wrap items-center justify-between gap-3 ${
                    item.pending_delete ? 'bg-slate-50/70' : 'hover:bg-[var(--sg-surface-hover)]'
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
                      <span className="sg-compat-tag" title={t('支持 sing-box 客户端')}>
                        sing-box
                      </span>
                      <span
                        className={`sg-compat-tag ${clashOk ? 'is-clash' : 'is-unsupported'}`}
                        title={
                          clashOk
                            ? t('支持 Clash / Mihomo 客户端')
                            : t('Clash / Mihomo 不支持此节点，将在 Clash 订阅中自动忽略')
                        }
                      >
                        Clash
                      </span>
                    </div>
                    <div className="text-xs text-slate-500 tabular-nums flex items-center gap-2 flex-wrap">
                      <span>
                        {item.kind === 'cloudflared' || item.port <= 0 ? (
                          t('Cloudflare 隧道')
                        ) : (
                          <>
                            {t('端口')} <bdi dir="ltr" className="font-mono">{item.port}</bdi>
                          </>
                        )}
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
                    <div className="sg-node-actions flex items-center gap-2 flex-wrap min-w-0 max-w-full">
                      {item.share_uri && !item.pending_reload && item.kind !== 'shadowtls' && (
                        <SgButton
                          tone="secondary"
                          size="sm"
                          onClick={() => onCopy(item.share_uri, linkKey)}
                          icon={linkCopied ? <Check size={14} /> : <Copy size={14} />}
                        >
                          {linkCopied ? t('已复制') : t('复制链接')}
                        </SgButton>
                      )}
                      <SgButton
                        tone="secondary"
                        size="sm"
                        disabled={!!busyKey}
                        icon={<Pencil size={13} />}
                        onClick={() => onOpenEditModal(item)}
                      >
                        {t('编辑节点')}
                      </SgButton>
                      <SgButton
                        tone="quiet"
                        className="sg-node-delete"
                        size="sm"
                        disabled={deleting}
                        onClick={() => onDeleteInbound(item)}
                        icon={deleting ? <Spinner size={13} /> : <Trash2 size={14} />}
                      >
                        {deleting ? t('删除中…') : t('删除')}
                      </SgButton>
                    </div>
                  )}
                </div>
              )
            })}
          </div>
        )}
      </Panel>

      {importedNodes.length > 0 && (
        <Panel className="sg-card rounded-2xl p-5 sm:p-6">
          <div className="flex flex-wrap items-center justify-between gap-2 mb-3">
            <h3 className="text-sm font-bold text-slate-900 tracking-tight">{t('来自集群的节点')}</h3>
            <span className="sg-pill">{importedNodes.length}</span>
          </div>
          <div className="divide-y divide-[var(--sg-border)] border-t border-[var(--sg-border)]">
            {importedNodes.map((item) => {
              const linkKey = `imported-link:${item.origin}:${item.node_name}`
              const linkCopied = copiedKey === linkKey
              const clashOk = item.clash_compatible !== false
              return (
                <div
                  key={`${item.origin}:${item.node_name}`}
                  className="py-3.5 px-2.5 last:pb-0 flex flex-wrap items-center justify-between gap-3 hover:bg-[var(--sg-surface-hover)] transition"
                >
                  <div className="space-y-1 min-w-0 flex-[1_1_12rem]">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-bold text-sm text-slate-900 sg-wrap">{item.tag}</span>
                      <span className="sg-node-proto is-live">{item.protocol}</span>
                      <span className="sg-compat-tag" title={t('支持 sing-box 客户端')}>
                        sing-box
                      </span>
                      <span
                        className={`sg-compat-tag ${clashOk ? 'is-clash' : 'is-unsupported'}`}
                        title={
                          clashOk
                            ? t('支持 Clash / Mihomo 客户端')
                            : t('Clash / Mihomo 不支持此节点，将在 Clash 订阅中自动忽略')
                        }
                      >
                        Clash
                      </span>
                    </div>
                    <div className="text-xs text-slate-500 break-all" dir="ltr">
                      {item.origin}
                    </div>
                  </div>
                  {item.share_uri && (
                    <SgButton
                      tone="secondary"
                      size="sm"
                      onClick={() => onCopy(item.share_uri!, linkKey)}
                      icon={linkCopied ? <Check size={14} /> : <Copy size={14} />}
                    >
                      {linkCopied ? t('已复制') : t('复制链接')}
                    </SgButton>
                  )}
                </div>
              )
            })}
          </div>
        </Panel>
      )}
    </div>
  )
}
