import { Activity, ArrowUpRight, Clock3, Cpu, Layers, Network } from 'lucide-react'
import type { ClientState, StatusView } from '../lib/types'
import { Panel } from './GlassPanel'
import { StatusArt, VersionArt, type Health, type VersionPhase } from './RailArt'
import { TrafficCard } from './TrafficTrace'
import './metrics.css'

export type TranslateMetric = (key: string, params?: Record<string, string | number>) => string
interface Props {
  state: ClientState
  phase: VersionPhase
  installedVersion: string
  onCheck: () => void
  t: TranslateMetric
}

function healthOf({ active, live_total, live_up }: StatusView, t: TranslateMetric): [Health, string] {
  if (active === 'failed') return ['bad', t('失败')]
  if (active === 'inactive') return ['bad', t('已停止')]
  if (active !== 'active') return ['warn', active === 'activating' ? t('启动中') : t('未知')]
  if (live_total > 0 && live_up < live_total) {
    return live_up === 0 ? ['bad', t('节点全部离线')] : ['warn', t('部分节点离线')]
  }
  return ['ok', t('运行中')]
}

function uptime({ active, uptime_s: sec }: StatusView, t: TranslateMetric) {
  if (active !== 'active' || sec == null || sec < 0) return ''
  const d = Math.floor(sec / 86400)
  const h = Math.floor(sec % 86400 / 3600)
  const m = Math.floor(sec % 3600 / 60)
  if (d) return t('已运行 {d} 天 {h} 小时', { d, h })
  if (h) return t('已运行 {h} 小时 {m} 分钟', { h, m })
  return t('已运行 {m} 分钟', { m: Math.max(1, m) })
}

export function HomeMetrics({ state, phase, installedVersion, onCheck, t }: Props) {
  const { status } = state
  const [health, label] = healthOf(status, t)
  const elapsed = uptime(status, t)
  const version = installedVersion || state.version
  const latest = state.updates?.panel?.latest
  const suffix = version.indexOf('-')
  const feedback = {
    idle: '', available: '', checking: '', installing: t('升级中…'),
    reconnecting: t('正在重连…'), success: t('升级完成'), partial: t('内核未更新'),
    failed: t('升级失败'), timeout: t('升级超时'),
  }[phase]

  return (
    <div className="home-metrics">
      <Panel className="metric metric-core" data-health={health}>
        <div className="metric-heading"><Activity />{t('运行状态')}</div>
        <strong className="metric-main" role="status">
          <span className="health-light" aria-hidden />{label}
        </strong>
        <StatusArt health={health} />
        <div className="metric-footer">
          <span><Network />{status.live_total > 0
            ? t('节点 {up}/{total} 在线', { up: status.live_up, total: status.live_total })
            : t('还没有节点')}</span>
          {elapsed && <span><Clock3 />{elapsed}</span>}
        </div>
      </Panel>

      <TrafficCard samples={status.download_history} total={status.traffic_display || '0 B'}
        active={status.active === 'active'} t={t} />

      <Panel className="metric metric-version" data-phase={phase}>
        <div className="metric-heading"><Layers />{t('面板版本')}</div>
        <strong className="metric-main" dir="ltr">
          v{suffix < 0 ? version : <>{version.slice(0, suffix)}<small>{version.slice(suffix)}</small></>}
        </strong>
        <VersionArt phase={phase} />
        <div className="metric-footer">
          <span><Cpu /><bdi dir="ltr">sing-box {state.core_version ? `v${state.core_version}` : '—'}</bdi></span>
          {phase === 'available' && latest && (
            <button type="button" onClick={onCheck} title={t('更新至 v{v}', { v: latest })}
              aria-label={t('更新至 v{v}', { v: latest })}>
              <ArrowUpRight /><bdi dir="ltr">v{latest}</bdi>
            </button>
          )}
          <span role="status">{feedback}</span>
        </div>
      </Panel>
    </div>
  )
}
