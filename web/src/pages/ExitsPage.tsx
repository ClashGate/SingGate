import { useRef, useState, type FormEvent } from 'react'
import {
  AlertCircle,
  Check,
  CheckCircle2,
  Copy,
  Plus,
  RefreshCw,
  Trash2,
  Upload,
} from 'lucide-react'
import { postApi } from '../lib/api'
import type { ClientState } from '../lib/types'
import { SgButton, SgInput } from '../components/AdaptiveControls'
import { Spinner } from '../components/Spinner'

interface Props {
  converter?: boolean
  state: ClientState
  t: (key: string, params?: Record<string, string | number>) => string
  tCode?: (code: string, params?: Record<string, string | number>) => string
  ingest: (next: ClientState) => void
  onCopy?: (text: string, key: string) => void
  copiedKey?: string
}

type Source = ClientState['sources'][number]

export function ExitsPage({ state, t, tCode, ingest, onCopy, copiedKey }: Props) {
  const [manualName, setManualName] = useState('')
  const [manualRaw, setManualRaw] = useState('')
  const [remoteName, setRemoteName] = useState('')
  const [remoteUrl, setRemoteUrl] = useState('')
  const [busyKey, setBusyKey] = useState('')
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')
  const manualFileRef = useRef<HTMLInputElement>(null)

  const manualSources = state.sources.filter((source) => !source.remote)
  const remoteSources = state.sources.filter((source) => source.remote)
  const localNodes = state.inbounds.filter(
    (node) => !node.pending_reload && !node.pending_delete && node.share_uri && node.kind !== 'shadowtls'
  )
  const fail = t('请检查节点格式、标签是否重复或订阅地址是否可用')

  const failureText = (code?: string, params?: Record<string, string | number>) => {
    if (code && tCode && code !== 'internal_error') return tCode(code, params)
    return fail
  }

  async function addManual(event: FormEvent) {
    event.preventDefault()
    if (!manualRaw.trim() || !manualName.trim()) return
    setBusyKey('add-manual')
    setMessage('')
    setError('')
    try {
      const result = await postApi('/api/outbounds', { name: manualName.trim(), raw: manualRaw }, state.csrf)
      if (!result.ok || !result.state) {
        setError(failureText(result.code, result.params))
        return
      }
      ingest(result.state)
      setManualName('')
      setManualRaw('')
      setMessage(t('已更新出站草稿'))
    } catch {
      setError(t('请求失败，请刷新页面后重试'))
    } finally {
      setBusyKey('')
    }
  }

  async function addRemote(event: FormEvent) {
    event.preventDefault()
    if (!remoteUrl.trim() || !remoteName.trim()) return
    setBusyKey('add-remote')
    setMessage('')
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
      setMessage(t('已更新出站草稿'))
    } catch {
      setError(t('请求失败，请刷新页面后重试'))
    } finally {
      setBusyKey('')
    }
  }

  async function sourceAction(source: Source, action: 'refresh' | 'delete') {
    setBusyKey(`${action}-${source.id}`)
    setMessage('')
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
      setMessage(t('已更新出站草稿'))
    } catch {
      setError(t('请求失败，请刷新页面后重试'))
    } finally {
      setBusyKey('')
    }
  }

  async function loadFile(file: File | undefined) {
    if (!file) return
    setError('')
    setMessage('')
    if (file.size > 524288) {
      setError(fail)
      return
    }
    try {
      setManualRaw(await file.text())
    } catch {
      setError(fail)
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
      {message && (
        <div
          role="status"
          className="flex items-center gap-2 rounded-xl border px-4 py-3 text-sm"
          style={{
            background: 'var(--sg-live-bg)',
            borderColor: 'var(--sg-live-border)',
            color: 'var(--sg-live)',
          }}
        >
          <CheckCircle2 size={15} />
          {message}
        </div>
      )}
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

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4 items-start">
        <section className="sg-card p-5 sm:p-6 space-y-4 min-w-0">
          <div className="flex items-center gap-2.5 flex-wrap">
            <h2 className="text-base font-bold tracking-tight">{t('服务端出站')}</h2>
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

          {state.route_targets?.filter((tag) => tag.endsWith('|Cluster')).length > 0 && (
            <div
              className="flex flex-wrap items-center gap-2 rounded-xl border px-3.5 py-2.5 text-xs"
              style={{
                background: 'var(--sg-live-bg)',
                borderColor: 'var(--sg-live-border)',
              }}
            >
              <span className="font-semibold" style={{ color: 'var(--sg-live)' }}>
                {t('已启用互联出站')}
              </span>
              {state.route_targets
                .filter((tag) => tag.endsWith('|Cluster'))
                .map((tag) => (
                  <code key={tag} className="break-all rounded-md px-2 py-0.5" style={{ background: 'var(--sg-surface)' }}>
                    {tag}
                  </code>
                ))}
            </div>
          )}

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
            <div className="divide-y border rounded-2xl overflow-hidden" style={{ borderColor: 'var(--sg-border)' }}>
              {manualSources.map((source) => <SourceRow key={source.id} source={source} />)}
            </div>
          )}

          <form onSubmit={(event) => void addManual(event)} className="space-y-3">
            <div>
              <label htmlFor="manual-source-name" className="block text-xs font-semibold mb-1.5">
                {t('来源名称')}
              </label>
              <SgInput
                id="manual-source-name"
                type="text"
                maxLength={128}
                value={manualName}
                onChange={(event) => setManualName(event.target.value)}
                placeholder={t('来源名称')}
                className="w-full"
                clearable
                clearLabel={t('清空')}
              />
            </div>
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
                disabled={!!busyKey || !manualName.trim() || !manualRaw.trim()}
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

          {localNodes.length > 0 && (
            <details
              className="rounded-xl border overflow-hidden"
              style={{ borderColor: 'var(--sg-border)', background: 'var(--sg-surface-muted)' }}
            >
              <summary className="cursor-pointer select-none px-3.5 py-3 text-xs font-semibold">
                {t('从本机节点复制链接')}
              </summary>
              <div className="border-t p-3 space-y-2" style={{ borderColor: 'var(--sg-border)' }}>
                <p className="text-[11px] leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                  {t('复制可被服务端出站导入的已应用节点链接，粘贴到另一台服务器的「服务端出站」。ShadowTLS 需要双出站链路，当前不支持通过此入口导入。链接含节点凭证，请勿公开。')}
                </p>
                {localNodes.map((node) => {
                  const key = `local-exit-link-${node.id}`
                  return (
                    <div
                      key={node.id}
                      className="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2"
                      style={{ background: 'var(--sg-surface)', borderColor: 'var(--sg-border)' }}
                    >
                      <div className="min-w-0">
                        <div className="text-xs font-semibold">{node.name}</div>
                        <div className="text-[11px] font-mono truncate" style={{ color: 'var(--sg-text-muted)' }}>
                          {node.share_uri}
                        </div>
                      </div>
                      <SgButton
                        tone="secondary"
                        size="sm"
                        className="shrink-0"
                        onClick={() => onCopy?.(node.share_uri, key)}
                        icon={copiedKey === key ? <Check size={13} /> : <Copy size={13} />}
                      >
                        {copiedKey === key ? t('已复制') : t('复制链接')}
                      </SgButton>
                    </div>
                  )
                })}
              </div>
            </details>
          )}
        </section>

        <section className="sg-card p-5 sm:p-6 space-y-4 min-w-0">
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
            <div className="divide-y border rounded-2xl overflow-hidden" style={{ borderColor: 'var(--sg-border)' }}>
              {remoteSources.map((source) => <SourceRow key={source.id} source={source} />)}
            </div>
          )}

          <form onSubmit={(event) => void addRemote(event)} className="flex flex-wrap gap-3 items-end">
            <div className="flex-[3_1_16rem] min-w-0">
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
                placeholder="https://example.com/subscription.json"
                className="w-full"
                inputClassName="font-mono"
              />
            </div>
            <div className="flex-[1_1_9rem] min-w-0">
              <label htmlFor="remote-source-name" className="block text-xs font-semibold mb-1.5">
                {t('来源名称')}
              </label>
              <SgInput
                id="remote-source-name"
                type="text"
                maxLength={128}
                value={remoteName}
                onChange={(event) => setRemoteName(event.target.value)}
                placeholder={t('来源名称')}
                className="w-full"
              />
            </div>
            <SgButton
              type="submit"
              tone="primary"
              size="md"
              className="shrink-0"
              disabled={!!busyKey || !remoteName.trim() || !remoteUrl.trim()}
              icon={busyKey === 'add-remote' ? <Spinner size={13} /> : <Plus size={13} />}
            >
              {busyKey === 'add-remote' ? t('导入中…') : t('导入订阅')}
            </SgButton>
          </form>
        </section>
      </div>
    </div>
  )
}
