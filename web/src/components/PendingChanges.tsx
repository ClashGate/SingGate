import { Clock3, KeyRound, Link2, Minus, Pencil, Plus, RefreshCw, RotateCcw, Sparkles } from 'lucide-react'
import type { PendingItem } from '../lib/types'
import { SgButton } from './AdaptiveControls'
import { Spinner } from './Spinner'

interface Props {
  items: PendingItem[]
  busyKey: string
  t: (key: string) => string
  onDiscard: () => void
  onApply: () => void
}

export function PendingChanges({ items, busyKey, t, onDiscard, onApply }: Props) {
  const applying = busyKey === '/api/apply'
  const discarding = busyKey === '/api/discard'
  const actions: Record<string, [typeof Pencil, string]> = {
    add: [Plus, t('新增')],
    delete: [Minus, t('删除')],
    'reset-password': [KeyRound, t('修改凭证')],
    'reset-sub': [Link2, t('更换链接')],
    refresh: [RefreshCw, t('更新')],
  }
  const sections: Record<string, string> = {
    routing: t('服务端分流'),
    'client-routing': t('客户端分流'),
    custom: t('自定义服务端'),
    'reset-sub': t('订阅链接'),
  }

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="flex items-center gap-2 text-sm font-bold">
          <Clock3 size={16} aria-hidden className="text-[var(--sg-warn)]" />
          {t('待生效变更明细')} <span className="sg-pill is-warn">{items.length}</span>
        </h2>
        <div className="flex flex-wrap gap-2">
          <SgButton disabled={applying || discarding} onClick={onDiscard}
            icon={discarding ? <Spinner size={13} /> : <RotateCcw size={13} />}>
            {discarding ? t('丢弃中…') : t('丢弃草稿')}
          </SgButton>
          <SgButton tone="primary" disabled={applying || discarding} onClick={onApply}
            icon={applying ? <Spinner size={13} /> : <Sparkles size={13} />}>
            {applying ? t('应用中…') : t('应用配置')}
          </SgButton>
        </div>
      </div>
      <ul className="sg-pending-list" aria-label={t('待生效变更明细')}>
        {items.map(({ op, name, kind, port }, index) => {
          const [Icon, label] = actions[op] ?? [Pencil, t('编辑')]
          const title = sections[op] ?? name
          const detail = kind === 'outbound' ? t('服务端出站') : sections[op] ? '' : kind
          return (
            <li key={`${op}-${name}-${index}`} className="sg-pending-item">
              <span className="sg-pending-action" data-op={op}><Icon size={13} aria-hidden />{label}</span>
              <bdi className="sg-wrap font-semibold">{title}</bdi>
              {detail && <span className="sg-pending-detail">{detail}{!!port && <> · {t('端口')} {port}</>}</span>}
            </li>
          )
        })}
      </ul>
    </>
  )
}
