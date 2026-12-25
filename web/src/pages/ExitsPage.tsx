import { Panel } from '../components/GlassPanel'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import {
  AlertCircle,
  Check,
  Cloud,
  Copy,
  Plus,
  RefreshCw,
  Trash2,
  Upload,
} from 'lucide-react'
import { fetchState, postApi } from '../lib/api'
import type { ClientState } from '../lib/types'
import { SgButton, SgInput } from '../components/AdaptiveControls'
import { Spinner } from '../components/Spinner'

interface Props {
  converter?: boolean
  state: ClientState
  t: (key: string, params?: Record<string, string | number>) => string
  tCode?: (code: string, params?: Record<string, string | number>) => string
  ingest: (next: ClientState) => void
  onNotify?: (message: string, ok: boolean) => void
  onCopy?: (text: string, key: string) => void
  copiedKey?: string
}

type Source = ClientState['sources'][number]

export function ExitsPage({ state, t, tCode, ingest, onNotify, onCopy, copiedKey }: Props) {
  const [manualRaw, setManualRaw] = useState('')
  const [remoteName, setRemoteName] = useState('')
  const [remoteUrl, setRemoteUrl] = useState('')
  const [busyKey, setBusyKey] = useState('')
  const [error, setError] = useState('')
  const manualFileRef = useRef<HTMLInputElement>(null)

  const masque = state.masque ?? { status: 'idle', name: '⛅️ Cloudflare-MASQUE', endpoint: '' }
  const manualSources = state.sources.filter((source) => !source.remote)
  const remoteSources = state.sources.filter((source) => source.remote)
  const fail = t('请检查节点格式、标签是否重复或订阅地址是否可用')

  useEffect(() => {
    if (masque.status !== 'pending') return
    const timer = window.setInterval(() => {
      void fetchState().then(ingest).catch(() => {})
    }, 2000)
    return () => window.clearInterval(timer)
  }, [masque.status, ingest])

  const failureText = (code?: string, params?: Record<string, string | number>) => {
    if (code && tCode && code !== 'internal_error') return tCode(code, params)
    return fail
  }

  async function registerMasque() {
    setBusyKey('masque-register')
    setError('')
    try {
      const result = await postApi('/api/masque/register', {}, state.csrf)
      if (!result.ok || !result.state) {
        setError(failureText(result.code, result.params))
        return
      }
      ingest(result.state)
      onNotify?.(t('正在向 Cloudflare 注册 MASQUE，完成后可点击「加入服务端出站」'), true)
    } catch {
      setError(t('请求失败，请刷新页面后重试'))
    } finally {
      setBusyKey('')
    }
  }

  async function addMasqueOutbound() {
    if (!masque.json) return
    const exists = state.sources.some((src) =>
      src.nodes.some((n) => n.tag === masque.name || n.type === 'masque-client'),
    )
    if (exists) {
      onNotify?.(t('Cloudflare MASQUE 已在出站列表中'), true)
      return
    }
    setBusyKey('add-masque')
    setError('')
    try {
      const result = await postApi('/api/outbounds', { raw: masque.json, name: masque.name }, state.csrf)
      if (!result.ok || !result.state) {
        setError(failureText(result.code, result.params))
        return
      }
      ingest(result.state)
      onNotify?.(t('已更新出站草稿'), true)
    } catch {
      setError(t('请求失败，请刷新页面后重试'))
    } finally {
      setBusyKey('')
    }
  }

  async function addManual(event: FormEvent) {
    event.preventDefault()
    if (!manualRaw.trim()) return
    setBusyKey('add-manual')
    setError('')
    try {
      const result = await postApi('/api/outbounds', { raw: manualRaw }, state.csrf)
      if (!result.ok || !result.state) {
        setError(failureText(result.code, result.params))
        return
      }
      ingest(result.state)
      setManualRaw('')
      onNotify?.(t('已更新出站草稿'), true)
    } catch {
      setError(t('请求失败，请刷新页面后重试'))
    } finally {
      setBusyKey('')
    }
  }

  async function addRemote(event: FormEvent) {
    event.preventDefault()
    if (!remoteUrl.trim()) return
    setBusyKey('add-remote')
    setError('')
    try {
      const result = await postApi('/api/outbounds', { name: remoteName.trim(), url: remoteUrl.trim() }, state.csrf)
      if (!result.ok || !result.state) {
        setError(failureText(result.code, result.params))
        return
      }
      ingest(result.state)
      setRemoteName('')
      setRemoteUrl('')
      onNotify?.(t('已更新出站草稿'), true)
    } catch {
      setError(t('请求失败，请刷新页面后重试'))
    } finally {
      setBusyKey('')
    }
  }

  async function sourceAction(source: Source, action: 'refresh' | 'delete') {
    setBusyKey(`${action}-${source.id}`)
    setError('')
    try {
      const result = await postApi(
        `/api/outbounds/${encodeURIComponent(source.id)}/${action}`,
        {},
        state.csrf
      )
      if (!result.ok || !result.state) {
        setError(failureText(result.code, result.params))
        return
      }
      ingest(result.state)
      onNotify?.(t('已更新出站草稿'), true)
    } catch {
      setError(t('请求失败，请刷新页面后重试'))
    } finally {
      setBusyKey('')
    }
  }

  async function loadFile(file: File | undefined) {
    if (!file) return
    setError('')
    if (file.size > 524288) {
      setError(fail)
      return
    }
    try {
      setManualRaw(await file.text())
    } catch {
      setError(fail)
    } finally {
      if (manualFileRef.current) manualFileRef.current.value = ''
    }
  }

  function SourceRow({ source }: { source: Source }) {
    const deleting = busyKey === `delete-${source.id}`
    const refreshing = busyKey === `refresh-${source.id}`
    return (
      <div
        className="p-4 flex flex-wrap items-start justify-between gap-3 transition-colors hover:bg-[var(--sg-surface-hover)]"
        style={{ borderColor: 'var(--sg-border)' }}
      >
        <div className="min-w-0 flex-[1_1_12rem] space-y-2">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="font-bold text-sm sg-wrap">{source.name}</span>
            <span
              className="px-2 py-0.5 rounded-md text-[11px] font-semibold border tabular-nums"
              style={{
                background: 'var(--sg-surface-muted)',
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-text-secondary)',
              }}
            >
              {source.tags.length}
            </span>
          </div>
          <div className="space-y-1.5">
            {source.nodes.map((node) => (
              <div
                key={node.tag}
                className="flex flex-wrap items-center gap-x-2 gap-y-1.5 rounded-lg border px-2.5 py-2"
                style={{ background: 'var(--sg-surface-muted)', borderColor: 'var(--sg-border)' }}
              >
                <span className="text-xs font-semibold sg-wrap">{node.tag}</span>
                <span
                  className="text-[11px] font-semibold uppercase tracking-wide"
                  style={{ color: 'var(--sg-text-muted)' }}
                >
                  {node.type}
                </span>
                <code className="text-[11px] break-all flex-1 min-w-[8rem]" style={{ color: 'var(--sg-text-secondary)' }}>
                  {node.endpoint}
                </code>
                {node.share_uri && onCopy && (
                  <SgButton
                    tone="secondary"
                    size="sm"
                    onClick={() => onCopy(node.share_uri || '', `exit-link-${source.id}-${node.tag}`)}
                    icon={copiedKey === `exit-link-${source.id}-${node.tag}` ? <Check size={13} /> : <Copy size={13} />}
                  >
                    {copiedKey === `exit-link-${source.id}-${node.tag}` ? t('已复制') : t('复制链接')}
                  </SgButton>
                )}
              </div>
            ))}
          </div>
        </div>
        <div className="flex items-center gap-2 shrink-0 flex-wrap">
          {source.remote && (
            <SgButton
              tone="secondary"
              size="sm"
              disabled={!!busyKey}
              onClick={() => void sourceAction(source, 'refresh')}
              icon={refreshing ? <Spinner size={13} /> : <RefreshCw size={13} />}
            >
              {t('刷新订阅')}
            </SgButton>
          )}
          <SgButton
            tone="danger"
            size="sm"
            disabled={!!busyKey}
            onClick={() => void sourceAction(source, 'delete')}
            icon={deleting ? <Spinner size={13} /> : <Trash2 size={13} />}
          >
            {deleting ? t('删除中…') : t('移除来源')}
          </SgButton>
        </div>
      </div>
    )
  }

  return (
    <div className="space-y-4">
      {error && (
        <div
          role="alert"
          className="flex items-center gap-2 rounded-xl border px-4 py-3 text-sm"
          style={{
            background: 'var(--sg-danger-bg)',
            borderColor: 'var(--sg-danger-border)',
            color: 'var(--sg-danger)',
          }}
        >
          <AlertCircle size={15} />
          {error}
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5 items-stretch">
        <Panel className="sg-card p-5 sm:p-6 space-y-4 min-w-0">
          <div className="flex items-center gap-2.5 flex-wrap">
            <h2 className="text-base font-bold tracking-tight">{t('出站节点')}</h2>
            <span
              className="px-2.5 py-0.5 rounded-full text-xs font-semibold border tabular-nums"
              style={{
                background: 'var(--sg-surface-muted)',
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-text-secondary)',
              }}
            >
              {manualSources.length}
            </span>
          </div>
          <div>
            <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('优先使用每行一个的分享链接，支持 VLESS、VMess、Shadowsocks、Trojan、Hysteria2、TUIC、AnyTLS、NaiveProxy、Snell、HTTP / SOCKS；也兼容 sing-box JSON 与订阅内容，最大 512 KiB。')}
            </p>
          </div>

          {manualSources.length === 0 ? (
            <div
              className="py-6 px-4 rounded-2xl border border-dashed text-center text-xs"
              style={{
                background: 'var(--sg-surface-muted)',
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-text-muted)',
              }}
            >
              {t('暂无手动出站，在下方粘贴分享链接或 sing-box JSON 即可添加')}
            </div>
          ) : (
            <div className="divide-y divide-[var(--sg-border)] border rounded-2xl overflow-hidden" style={{ borderColor: 'var(--sg-border)' }}>
              {manualSources.map((source) => <SourceRow key={source.id} source={source} />)}
            </div>
          )}

          <form onSubmit={(event) => void addManual(event)} className="space-y-3">
            <div>
              <label htmlFor="manual-source-raw" className="block text-xs font-semibold mb-1.5">
                {t('分享链接 / 节点内容')}
              </label>
              <textarea
                id="manual-source-raw"
                dir="ltr"
                rows={5}
                spellCheck={false}
                value={manualRaw}
                onChange={(event) => setManualRaw(event.target.value)}
                placeholder={'vless://…\nss://…\nnaive+https://…'}
                className="sg-input w-full p-3 font-mono text-xs"
              />
              <p className="text-[11px] mt-1.5 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('NAIVE+HTTPS 是 NaiveProxy 社区兼容格式，并非官方标准；sing-box JSON 仅作为高级兼容输入。')}
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <SgButton
                type="submit"
                tone="primary"
                size="sm"
                disabled={!!busyKey || !manualRaw.trim()}
                icon={
                  busyKey === 'add-manual' ? <Spinner size={13} /> : <Plus size={13} />
                }
              >
                {busyKey === 'add-manual' ? t('正在添加…') : t('添加到草稿')}
              </SgButton>
              <SgButton
                tone="secondary"
                size="sm"
                onClick={() => manualFileRef.current?.click()}
                icon={<Upload size={13} />}
              >
                {t('读取文件')}
              </SgButton>
              <input
                ref={manualFileRef}
                type="file"
                accept=".json,.txt"
                className="sr-only"
                onChange={(event) => {
                  void loadFile(event.target.files?.[0])
                  event.target.value = ''
                }}
              />
            </div>
          </form>

        </Panel>

        <div className="space-y-5 min-w-0">
          <Panel id="masque-card" className="sg-card p-5 sm:p-6 space-y-3 min-w-0">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="flex items-start gap-2.5 min-w-0 flex-[1_1_14rem]">
                <span
                  className="mt-0.5 inline-flex h-8 w-8 items-center justify-center rounded-lg shrink-0 border"
                  style={{
                    background: 'var(--sg-surface-muted)',
                    borderColor: 'var(--sg-border)',
                    color: 'var(--sg-text-secondary)',
                  }}
                >
                  <Cloud size={16} />
                </span>
                <div className="min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <h2 className="text-base font-bold tracking-tight">Cloudflare MASQUE</h2>
                    {(masque.status === 'pending' || masque.status === 'error') && (
                      <span className={`sg-pill ${masque.status === 'error' ? 'is-danger' : ''}`}>
                        {masque.status === 'error' ? t('注册失败') : t('后台注册中')}
                      </span>
                    )}
                  </div>
                  <p className="text-xs mt-1 leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                    {t('通过 Cloudflare 注册 MASQUE 节点。')}
                  </p>
                  {masque.status === 'ok' && (
                    <div
                      className="mt-2 font-mono text-xs break-all"
                      style={{ color: 'var(--sg-text-secondary)' }}
                      dir="ltr"
                    >
                      {masque.name} · {masque.endpoint}
                    </div>
                  )}
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2 shrink-0">
                {masque.status === 'ok' ? (
                  <>
                    <SgButton
                      tone="primary"
                      size="sm"
                      disabled={!!busyKey || !masque.json}
                      icon={busyKey === 'add-masque' ? <Spinner size={13} /> : <Plus size={13} />}
                      onClick={() => void addMasqueOutbound()}
                    >
                      {busyKey === 'add-masque' ? t('添加中…') : t('加入服务端出站')}
                    </SgButton>
                    <SgButton
                      tone="secondary"
                      size="sm"
                      disabled={!!busyKey}
                      icon={busyKey === 'masque-register' ? <Spinner size={13} /> : <RefreshCw size={13} />}
                      onClick={() => void registerMasque()}
                    >
                      {t('重新注册')}
                    </SgButton>
                  </>
                ) : (
                  <SgButton
                    tone="primary"
                    size="sm"
                    disabled={masque.status === 'pending' || busyKey === 'masque-register'}
                    icon={masque.status === 'pending' || busyKey === 'masque-register' ? <Spinner size={13} /> : undefined}
                    onClick={() => void registerMasque()}
                  >
                    {masque.status === 'pending' || busyKey === 'masque-register'
                      ? t('注册中…')
                      : masque.status === 'error'
                        ? t('重新注册')
                        : t('注册 MASQUE')}
                  </SgButton>
                )}
              </div>
            </div>
            {masque.status === 'error' && masque.error && (
              <p className="text-xs leading-relaxed break-all" style={{ color: 'var(--sg-danger)' }}>
                {masque.error}
              </p>
            )}
            {masque.status === 'pending' && (
              <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('正在向 Cloudflare 注册 MASQUE，完成后可点击「加入服务端出站」')}
              </p>
            )}
          </Panel>

        <Panel className="sg-card p-5 sm:p-6 space-y-4 min-w-0">
          <div className="flex items-center gap-2.5 flex-wrap">
            <h2 className="text-base font-bold tracking-tight">{t('外部订阅源')}</h2>
            <span
              className="px-2.5 py-0.5 rounded-full text-xs font-semibold border tabular-nums"
              style={{
                background: 'var(--sg-surface-muted)',
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-text-secondary)',
              }}
            >
              {remoteSources.length}
            </span>
          </div>
          <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
            {t('添加 HTTP/HTTPS 订阅地址，仅读取并导入其中的服务端出站。订阅仅在添加和手动刷新时更新。')}
          </p>

          {remoteSources.length === 0 ? (
            <div
              className="py-6 px-4 rounded-2xl border border-dashed text-center text-xs"
              style={{
                background: 'var(--sg-surface-muted)',
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-text-muted)',
              }}
            >
              {t('暂无外部订阅源，在下方粘贴 HTTP/HTTPS 订阅链接即可导入')}
            </div>
          ) : (
            <div className="divide-y divide-[var(--sg-border)] border rounded-2xl overflow-hidden" style={{ borderColor: 'var(--sg-border)' }}>
              {remoteSources.map((source) => <SourceRow key={source.id} source={source} />)}
            </div>
          )}

          <form onSubmit={(event) => void addRemote(event)} className="grid gap-4 justify-items-start [&>div]:w-full">
            <div className="min-w-0">
              <label htmlFor="remote-source-url" className="block text-xs font-semibold mb-1.5">
                {t('订阅链接 (HTTP / HTTPS)')}
              </label>
              <SgInput
                id="remote-source-url"
                dir="ltr"
                type="url"
                autoComplete="off"
                value={remoteUrl}
                onChange={(event) => setRemoteUrl(event.target.value)}
                placeholder="https://example.com/sub"
                className="w-full"
                inputClassName="font-mono"
              />
            </div>
            <div className="min-w-0">
              <label htmlFor="remote-source-name" className="block text-xs font-semibold mb-1.5">
                {t('来源名称（可选）')}
              </label>
              <SgInput
                id="remote-source-name"
                type="text"
                maxLength={128}
                value={remoteName}
                onChange={(event) => setRemoteName(event.target.value)}
                placeholder={t('留空自动使用订阅域名')}
                className="w-full"
                clearable
                clearLabel={t('清空')}
              />
            </div>
            <SgButton
              type="submit"
              tone="primary"
              size="md"
              className="shrink-0"
              disabled={!!busyKey || !remoteUrl.trim()}
              icon={busyKey === 'add-remote' ? <Spinner size={13} /> : <Plus size={13} />}
            >
              {busyKey === 'add-remote' ? t('导入中…') : t('导入订阅')}
            </SgButton>
          </form>
        </Panel>
        </div>
      </div>
    </div>
  )
}
