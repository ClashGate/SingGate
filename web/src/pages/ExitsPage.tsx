import { useState, type FormEvent } from 'react'
import {
  AlertCircle,
  CheckCircle2,
  CloudDownload,
  FileJson2,
  Link2,
  Plus,
  RefreshCw,
  Trash2,
  Upload,
} from 'lucide-react'
import { postApi } from '../lib/api'
import type { ClientState } from '../lib/types'
import { Spinner } from '../components/Spinner'

interface Props {
  converter?: boolean
  state: ClientState
  t: (key: string, params?: Record<string, string | number>) => string
  tCode?: (code: string, params?: Record<string, string | number>) => string
  ingest: (next: ClientState) => void
  copy?: (text: string, key: string) => void
  copied?: boolean
}

type Source = ClientState['sources'][number]

export function ExitsPage({ state, t, tCode, ingest }: Props) {
  const [manualName, setManualName] = useState('')
  const [manualRaw, setManualRaw] = useState('')
  const [remoteName, setRemoteName] = useState('')
  const [remoteUrl, setRemoteUrl] = useState('')
  const [busyKey, setBusyKey] = useState('')
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')

  const manualSources = state.sources.filter((source) => !source.remote)
  const remoteSources = state.sources.filter((source) => source.remote)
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
        className="p-4 border-b last:border-b-0"
        style={{ borderColor: 'var(--sg-border)' }}
      >
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-[1_1_13rem]">
            <div className="flex items-center gap-2 flex-wrap">
              <span className="font-semibold text-sm sg-wrap">{source.name}</span>
              <span
                className="px-2 py-0.5 rounded-full text-[11px] font-semibold border tabular-nums"
                style={{
                  background: 'var(--sg-surface-muted)',
                  borderColor: 'var(--sg-border)',
                  color: 'var(--sg-text-secondary)',
                }}
              >
                {source.tags.length}
              </span>
            </div>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            {source.remote && (
              <button
                type="button"
                disabled={!!busyKey}
                onClick={() => void sourceAction(source, 'refresh')}
                className="sg-btn-secondary sg-btn-sm"
              >
                {refreshing ? <Spinner size={13} /> : <RefreshCw size={13} />}
                {t('刷新订阅')}
              </button>
            )}
            <button
              type="button"
              disabled={!!busyKey}
              onClick={() => void sourceAction(source, 'delete')}
              className="sg-btn-danger sg-btn-sm"
            >
              {deleting ? <Spinner size={13} /> : <Trash2 size={13} />}
              {deleting ? t('删除中…') : t('移除来源')}
            </button>
          </div>
        </div>
        <div className="mt-2.5 flex gap-1.5 flex-wrap">
          {source.tags.map((tag) => (
            <span
              key={tag}
              className="text-[11px] font-mono break-all rounded-lg border px-2 py-1"
              style={{
                background: 'var(--sg-surface-muted)',
                borderColor: 'var(--sg-border)',
                color: 'var(--sg-text-secondary)',
              }}
            >
              {tag}
            </span>
          ))}
        </div>
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <section className="sg-card p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-start gap-3 min-w-0">
            <span
              className="inline-flex h-9 w-9 items-center justify-center rounded-xl shrink-0"
              style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
            >
              <Link2 size={17} />
            </span>
            <div className="min-w-0">
              <h2 className="text-base font-bold tracking-tight">{t('服务端出站')}</h2>
              <p className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('应用后写入服务端配置，默认直连，可在分流页修改。订阅仅在添加和手动刷新时读取。')}
              </p>
            </div>
          </div>
          <span
            className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-semibold border tabular-nums"
            style={{
              background: 'var(--sg-surface-muted)',
              borderColor: 'var(--sg-border)',
              color: 'var(--sg-text-secondary)',
            }}
          >
            <FileJson2 size={12} />
            {state.sources.length}
          </span>
        </div>
        {state.route_targets?.filter((tag) => tag.endsWith('|Cluster')).length > 0 && (
          <div
            className="mt-4 flex flex-wrap items-center gap-2 rounded-xl border px-3.5 py-2.5 text-xs"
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
      </section>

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
        <section className="sg-card overflow-hidden">
          <div className="p-5 sm:p-6 space-y-1.5">
            <div className="flex items-center gap-2.5">
              <span
                className="inline-flex h-8 w-8 items-center justify-center rounded-lg"
                style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
              >
                <FileJson2 size={15} />
              </span>
              <h3 className="text-base font-bold tracking-tight">{t('手动导入')}</h3>
              <span
                className="px-2 py-0.5 rounded-full text-[11px] font-semibold border tabular-nums"
                style={{
                  background: 'var(--sg-surface-muted)',
                  borderColor: 'var(--sg-border)',
                  color: 'var(--sg-text-secondary)',
                }}
              >
                {manualSources.length}
              </span>
            </div>
            <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
              {t('支持 sing-box JSON（HTTP、SOCKS、Naive、Hysteria2、TUIC、AnyTLS）及后三种协议的基础分享链接，最大 512 KiB。')}
            </p>
          </div>

          <div className="border-y" style={{ borderColor: 'var(--sg-border)' }}>
            {manualSources.length === 0 ? (
              <div
                className="px-5 py-7 text-center text-xs"
                style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-muted)' }}
              >
                {t('手动导入')}
              </div>
            ) : (
              manualSources.map((source) => <SourceRow key={source.id} source={source} />)
            )}
          </div>

          <form onSubmit={(event) => void addManual(event)} className="p-5 sm:p-6 space-y-3.5">
            <div>
              <label htmlFor="manual-source-name" className="block text-xs font-semibold mb-1.5">
                {t('来源名称')}
              </label>
              <input
                id="manual-source-name"
                type="text"
                maxLength={128}
                value={manualName}
                onChange={(event) => setManualName(event.target.value)}
                placeholder={t('来源名称')}
                className="sg-input w-full h-10 px-3 text-sm"
              />
            </div>
            <div>
              <label htmlFor="manual-source-raw" className="block text-xs font-semibold mb-1.5">
                {t('节点输入')}
              </label>
              <textarea
                id="manual-source-raw"
                dir="ltr"
                rows={7}
                spellCheck={false}
                value={manualRaw}
                onChange={(event) => setManualRaw(event.target.value)}
                placeholder='{"type":"socks","tag":"office","server":"example.org","server_port":1080}'
                className="sg-input w-full p-3 font-mono text-xs"
              />
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="submit"
                disabled={!!busyKey || !manualName.trim() || !manualRaw.trim()}
                className="sg-btn-primary sg-btn-sm"
              >
                {busyKey === 'add-manual' ? <Spinner size={13} /> : <Plus size={13} />}
                {busyKey === 'add-manual' ? t('正在添加…') : t('添加到草稿')}
              </button>
              <label className="sg-btn-secondary sg-btn-sm cursor-pointer">
                <Upload size={13} />
                {t('读取文件')}
                <input
                  type="file"
                  accept=".json,.txt"
                  className="sr-only"
                  onChange={(event) => {
                    void loadFile(event.target.files?.[0])
                    event.target.value = ''
                  }}
                />
              </label>
            </div>
          </form>
        </section>

        <section className="sg-card overflow-hidden">
          <div className="p-5 sm:p-6 space-y-1.5">
            <div className="flex items-center gap-2.5">
              <span
                className="inline-flex h-8 w-8 items-center justify-center rounded-lg"
                style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
              >
                <CloudDownload size={15} />
              </span>
              <h3 className="text-base font-bold tracking-tight">{t('外部订阅')}</h3>
              <span
                className="px-2 py-0.5 rounded-full text-[11px] font-semibold border tabular-nums"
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
              {t('应用后写入服务端配置，默认直连，可在分流页修改。订阅仅在添加和手动刷新时读取。')}
            </p>
          </div>

          <div className="border-y" style={{ borderColor: 'var(--sg-border)' }}>
            {remoteSources.length === 0 ? (
              <div
                className="px-5 py-7 text-center text-xs"
                style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-muted)' }}
              >
                {t('外部订阅')}
              </div>
            ) : (
              remoteSources.map((source) => <SourceRow key={source.id} source={source} />)
            )}
          </div>

          <form onSubmit={(event) => void addRemote(event)} className="p-5 sm:p-6 space-y-3.5">
            <div>
              <label htmlFor="remote-source-name" className="block text-xs font-semibold mb-1.5">
                {t('来源名称')}
              </label>
              <input
                id="remote-source-name"
                type="text"
                maxLength={128}
                value={remoteName}
                onChange={(event) => setRemoteName(event.target.value)}
                placeholder={t('来源名称')}
                className="sg-input w-full h-10 px-3 text-sm"
              />
            </div>
            <div>
              <label htmlFor="remote-source-url" className="block text-xs font-semibold mb-1.5">
                {t('外部订阅')}
              </label>
              <input
                id="remote-source-url"
                dir="ltr"
                type="url"
                autoComplete="off"
                value={remoteUrl}
                onChange={(event) => setRemoteUrl(event.target.value)}
                placeholder="https://example.com/subscription.json"
                className="sg-input w-full h-10 px-3 text-sm font-mono"
              />
            </div>
            <button
              type="submit"
              disabled={!!busyKey || !remoteName.trim() || !remoteUrl.trim()}
              className="sg-btn-primary sg-btn-sm"
            >
              {busyKey === 'add-remote' ? <Spinner size={13} /> : <Plus size={13} />}
              {busyKey === 'add-remote' ? t('正在添加…') : t('添加到草稿')}
            </button>
          </form>
        </section>
      </div>
    </div>
  )
}
