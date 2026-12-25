import { Panel } from '../components/GlassPanel'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { Braces, Check, Copy, Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react'
import { SgButton } from '../components/AdaptiveControls'
import { Spinner } from '../components/Spinner'
import { fetchState, postApi } from '../lib/api'
import type { ClientState, ClusterMemberView, InboundView } from '../lib/types'

const CLIENT_ENDPOINT_TYPES = new Set(['masque', 'ikev2', 'sstp', 'wireguard', 'openvpn'])

interface NodesPageProps {
  state: ClientState
  csrf: string
  busyKey: string
  copiedKey: string
  t: (k: string, params?: Record<string, string | number>) => string
  ingest: (next: ClientState) => void
  onNotify: (message: string, ok: boolean) => void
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
  csrf,
  busyKey,
  copiedKey,
  t,
  ingest,
  onNotify,
  onCopy,
  onOpenAddModal,
  onOpenEditModal,
  onDeleteInbound,
  onRefreshInbounds,
}: NodesPageProps) {
  const cachedInventory = state.cluster_inventory
  const hasCachedInventory = !!(cachedInventory && cachedInventory.length > 0)
  const [clusterMembers, setClusterMembers] = useState<ClusterMemberView[]>(() => cachedInventory ?? [])
  const [clusterLoading, setClusterLoading] = useState(false)
  const [clusterLoaded, setClusterLoaded] = useState(hasCachedInventory)
  const [clusterBusy, setClusterBusy] = useState('')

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
  const importedSet = useMemo(
    () => new Set(importedNodes.map((n) => `${n.origin}\n${n.node_name}`)),
    [importedNodes],
  )

  const allNodesJSON = useMemo(() => {
    const endpoints: Record<string, unknown>[] = []
    const outbounds: Record<string, unknown>[] = []
    const seenTags = new Set<string>()
    const pushObj = (raw: unknown) => {
      if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return
      const obj = raw as Record<string, unknown>
      const tag = typeof obj.tag === 'string' ? obj.tag : ''
      if (tag && seenTags.has(tag)) return
      if (tag) seenTags.add(tag)
      if (CLIENT_ENDPOINT_TYPES.has(String(obj.type || ''))) endpoints.push(obj)
      else outbounds.push(obj)
    }
    for (const item of state.inbounds) {
      if (item.pending_reload || item.pending_delete || !item.outbound_json) continue
      try {
        const parsed = JSON.parse(item.outbound_json)
        if (Array.isArray(parsed)) parsed.forEach(pushObj)
        else pushObj(parsed)
      } catch {
        // skip malformed node json
      }
    }
    for (const member of clusterMembers) {
      for (const node of member.nodes ?? []) {
        if (!importedSet.has(`${member.origin}\n${node.name}`) || !node.outbounds) continue
        for (const obj of node.outbounds) pushObj(obj)
      }
    }
    if (endpoints.length === 0 && outbounds.length === 0) return ''
    const payload: Record<string, unknown> = {}
    if (endpoints.length > 0) payload.endpoints = endpoints
    if (outbounds.length > 0) payload.outbounds = outbounds
    return JSON.stringify(payload, null, 2)
  }, [state.inbounds, clusterMembers, importedSet])

  useEffect(() => {
    if (state.cluster_inventory && state.cluster_inventory.length > 0) {
      setClusterMembers(state.cluster_inventory)
      setClusterLoaded(true)
    } else if ((state.cluster_member_count ?? 0) === 0) {
      setClusterMembers([])
      setClusterLoaded(true)
    }
  }, [state.cluster_inventory, state.cluster_member_count])

  const loadClusterNodes = useCallback(async () => {
    setClusterLoading(true)
    try {
      const res = await postApi('/api/cluster', { action: 'all-inventory' }, csrf, 25000)
      if (res.ok && res.cluster) {
        setClusterMembers(res.cluster.members ?? [])
        void fetchState().then(ingest).catch(() => {})
      }
    } catch {
      // ignore transient cluster fetch failure
    } finally {
      setClusterLoading(false)
      setClusterLoaded(true)
    }
  }, [csrf, ingest])

  useEffect(() => {
    if ((state.cluster_member_count ?? 0) > 0 && !hasCachedInventory) {
      void loadClusterNodes()
    }
  }, [state.cluster_member_count, hasCachedInventory, loadClusterNodes])

  async function toggleClusterNode(origin: string, nodeName: string, imported: boolean) {
    const key = `${origin}:${nodeName}`
    setClusterBusy(key)
    try {
      const res = await postApi(
        '/api/cluster',
        { action: imported ? 'unimport-node' : 'import-node', origin, node_name: nodeName },
        csrf,
        25000,
      )
      if (res.ok) {
        onNotify(imported ? t('已移除节点') : t('已添加节点'), true)
        void fetchState().then(ingest).catch(() => {})
      } else {
        onNotify(t('操作失败'), false)
      }
    } catch {
      onNotify(t('操作失败'), false)
    } finally {
      setClusterBusy('')
    }
  }

  return (
    <div id="nodes-panel" className="space-y-4">
      <Panel className="sg-card rounded-2xl p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
          <div className="flex items-center gap-2.5 flex-wrap min-w-0">
            <h2 className="text-base font-bold tracking-tight">{t('入站节点')}</h2>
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
            {allNodesJSON && (
              <SgButton
                tone="secondary"
                size="sm"
                onClick={() => onCopy(allNodesJSON, 'nodes-all-json')}
                icon={copiedKey === 'nodes-all-json' ? <Check size={14} /> : <Braces size={14} />}
              >
                {copiedKey === 'nodes-all-json' ? t('已复制') : t('复制全部 JSON')}
              </SgButton>
            )}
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
          <div
            className="py-8 px-4 rounded-2xl border border-dashed text-center text-sm"
            style={{
              borderColor: 'var(--sg-border)',
              background: 'var(--sg-surface-muted)',
              color: 'var(--sg-text-muted)',
            }}
          >
            {t('暂无入站节点，点击右上角「添加节点」创建第一个代理入口。')}
          </div>
        ) : (
          <div className="divide-y divide-[var(--sg-border)] border-t border-[var(--sg-border)]">
            {state.inbounds.map((item) => {
              const itemState = nodeState(item)
              const deleting = busyKey === `del-${item.key}`
              const linkKey = `node-link:${item.id}`
              const linkCopied = copiedKey === linkKey
              const jsonKey = `node-json:${item.id}`
              const jsonCopied = copiedKey === jsonKey
              const clashOk = item.clash_compatible !== false
              return (
                <div
                  key={item.key}
                  className={`py-4 px-2.5 transition flex flex-wrap items-center justify-between gap-3 ${
                    item.pending_delete ? '' : 'hover:bg-[var(--sg-surface-hover)]'
                  }`}
                  style={item.pending_delete ? { background: 'var(--sg-surface-muted)' } : undefined}
                >
                  <div className="space-y-1 min-w-0 flex-[1_1_12rem]">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span
                        className={`font-bold text-sm sg-wrap ${
                          item.pending_delete ? 'line-through' : ''
                        }`}
                        style={{ color: item.pending_delete ? 'var(--sg-text-muted)' : 'var(--sg-text)' }}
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
                    <div
                      className="text-xs tabular-nums flex items-center gap-2 flex-wrap"
                      style={{ color: 'var(--sg-text-muted)' }}
                    >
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
                          <span style={{ color: 'var(--sg-border-strong)' }} aria-hidden="true">·</span>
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
                    <div className="text-xs" style={{ color: 'var(--sg-text-muted)' }}>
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
                      {item.outbound_json && !item.pending_reload && (
                        <SgButton
                          tone="secondary"
                          size="sm"
                          onClick={() => onCopy(item.outbound_json, jsonKey)}
                          icon={jsonCopied ? <Check size={14} /> : <Braces size={14} />}
                        >
                          {jsonCopied ? t('已复制') : t('复制 JSON')}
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

      {((state.cluster_member_count ?? 0) > 0 || clusterMembers.length > 0 || importedNodes.length > 0) && (
        <Panel id="cluster-nodes-section" className="sg-card rounded-2xl p-5 sm:p-6 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2.5 flex-wrap min-w-0">
              <h2 className="text-base font-bold tracking-tight">{t('集群成员节点')}</h2>
              {importedNodes.length > 0 && (
                <span className="sg-pill">
                  {t('已添加 {n}', { n: importedNodes.length })}
                </span>
              )}
            </div>
            <SgButton
              tone="secondary"
              size="sm"
              disabled={clusterLoading}
              icon={clusterLoading ? <Spinner size={13} /> : <RefreshCw size={13} />}
              onClick={() => void loadClusterNodes()}
            >
              {clusterLoading ? t('刷新中…') : t('刷新')}
            </SgButton>
          </div>

          {clusterLoading && !clusterLoaded ? (
            <div className="py-6 text-center text-sm inline-flex items-center justify-center gap-2 w-full" style={{ color: 'var(--sg-text-muted)' }}>
              <Spinner size={14} />
              <span>{t('正在获取集群成员节点…')}</span>
            </div>
          ) : clusterMembers.length === 0 ? (
            <div
              className="py-6 px-4 rounded-2xl border border-dashed text-center text-xs"
              style={{
                borderColor: 'var(--sg-border)',
                background: 'var(--sg-surface-muted)',
                color: 'var(--sg-text-muted)',
              }}
            >
              {t('暂无法获取节点')}
            </div>
          ) : (
            <div className="space-y-3">
              {clusterMembers.map((member) => {
                const healthy = member.status !== 'unreachable' && member.inventory === 'ok'
                const allNodes = member.nodes ?? []
                const compatNodes = allNodes.filter((n) => !n.incompatible)
                const hasHiddenIncompatible = allNodes.length > compatNodes.length
                return (
                  <div
                    key={member.origin}
                    className="rounded-2xl border overflow-hidden"
                    style={{ borderColor: 'var(--sg-border)' }}
                  >
                    <div
                      className="px-4 py-3 border-b flex flex-wrap items-center justify-between gap-2"
                      style={{ borderColor: 'var(--sg-border)' }}
                    >
                      <div className="flex items-center gap-2 flex-wrap min-w-0">
                        <span className="font-bold text-sm sg-wrap">
                          {member.node_name || member.origin}
                        </span>
                        {member.product === 'clashgate' && (
                          <span
                            className="px-2 py-0.5 rounded-md text-[11px] font-semibold border"
                            style={
                              healthy
                                ? {
                                    background: 'var(--sg-live-bg)',
                                    borderColor: 'var(--sg-live-border)',
                                    color: 'var(--sg-live)',
                                  }
                                : {
                                    background: 'var(--sg-warn-bg)',
                                    borderColor: 'var(--sg-warn-border)',
                                    color: 'var(--sg-warn)',
                                  }
                            }
                          >
                            ClashGate
                          </span>
                        )}
                      </div>
                      {healthy ? (
                        <span className="text-xs tabular-nums" style={{ color: 'var(--sg-text-muted)' }}>
                          {t('{n} 个节点', { n: compatNodes.length })}
                        </span>
                      ) : (
                        <span className="text-xs" style={{ color: 'var(--sg-warn)' }}>
                          {t('暂无法获取节点')}
                        </span>
                      )}
                    </div>

                    {!healthy ? (
                      <div className="px-4 py-3 text-xs" style={{ color: 'var(--sg-text-muted)' }}>
                        {member.inventory === 'denied'
                          ? t('对方未授权读取节点清单')
                          : t('对方暂不可达，或面板版本较旧暂不支持节点列表接口。')}
                      </div>
                    ) : allNodes.length === 0 ? (
                      <div className="px-4 py-3 text-xs" style={{ color: 'var(--sg-text-muted)' }}>
                        {t('无节点')}
                      </div>
                    ) : compatNodes.length === 0 ? (
                      <div className="px-4 py-3 text-xs" style={{ color: 'var(--sg-text-muted)' }}>
                        {t('所有节点均不兼容')}
                      </div>
                    ) : (
                      <div className="divide-y divide-[var(--sg-border)]">
                        {compatNodes.map((node) => {
                          const isImported = importedSet.has(`${member.origin}\n${node.name}`)
                          const itemBusy = clusterBusy === `${member.origin}:${node.name}`
                          const linkKey = `cluster-link:${member.origin}:${node.name}`
                          const linkCopied = copiedKey === linkKey
                          const jsonKey = `cluster-json:${member.origin}:${node.name}`
                          const jsonCopied = copiedKey === jsonKey
                          const nodeJSON = node.outbounds && node.outbounds.length > 0
                            ? JSON.stringify(node.outbounds.length === 1 ? node.outbounds[0] : node.outbounds, null, 2)
                            : ''
                          const clashOk = node.clash_compatible !== false
                          return (
                            <div
                              key={`${member.origin}:${node.name}`}
                              className="px-4 py-3 flex flex-wrap items-center justify-between gap-3 hover:bg-[var(--sg-surface-hover)] transition"
                            >
                              <div className="space-y-1 min-w-0 flex-[1_1_12rem]">
                                <div className="flex items-center gap-2 flex-wrap">
                                  <span className="font-bold text-sm sg-wrap">{node.name}</span>
                                  <span className={`sg-node-proto ${node.status === 'listening' ? 'is-live' : 'is-down'}`}>
                                    {node.protocol}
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
                              </div>
                              <div className="flex items-center gap-2 flex-wrap min-w-0 max-w-full">
                                {node.share_uri && (
                                  <SgButton
                                    tone="secondary"
                                    size="sm"
                                    onClick={() => onCopy(node.share_uri!, linkKey)}
                                    icon={linkCopied ? <Check size={13} /> : <Copy size={13} />}
                                  >
                                    {linkCopied ? t('已复制') : t('复制链接')}
                                  </SgButton>
                                )}
                                {nodeJSON && (
                                  <SgButton
                                    tone="secondary"
                                    size="sm"
                                    onClick={() => onCopy(nodeJSON, jsonKey)}
                                    icon={jsonCopied ? <Check size={13} /> : <Braces size={13} />}
                                  >
                                    {jsonCopied ? t('已复制') : t('复制 JSON')}
                                  </SgButton>
                                )}
                                {node.outbounds && node.outbounds.length > 0 && (
                                  isImported ? (
                                    <SgButton
                                      tone="danger"
                                      size="sm"
                                      disabled={itemBusy}
                                      icon={itemBusy ? <Spinner size={13} /> : undefined}
                                      onClick={() => void toggleClusterNode(member.origin, node.name, true)}
                                    >
                                      {itemBusy ? t('移除中…') : t('移除节点')}
                                    </SgButton>
                                  ) : (
                                    <SgButton
                                      tone="primary"
                                      size="sm"
                                      disabled={itemBusy}
                                      icon={itemBusy ? <Spinner size={13} /> : undefined}
                                      onClick={() => void toggleClusterNode(member.origin, node.name, false)}
                                    >
                                      {itemBusy ? t('添加中…') : t('添加节点')}
                                    </SgButton>
                                  )
                                )}
                              </div>
                            </div>
                          )
                        })}
                        {hasHiddenIncompatible && (
                          <div className="px-4 py-2.5 text-xs" style={{ color: 'var(--sg-text-muted)' }}>
                            {t('其他节点不兼容')}
                          </div>
                        )}
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          )}
        </Panel>
      )}
    </div>
  )
}
