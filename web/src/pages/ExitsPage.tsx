import { useState } from 'react'
import { postApi } from '../lib/api'
import type { ClientState } from '../lib/types'

interface Props {
  converter: boolean
  state: ClientState
  t: (key: string) => string
  ingest: (next: ClientState) => void
  copy: (text: string, key: string) => void
  copied: boolean
}

export function ExitsPage({ converter, state, t, ingest, copy, copied }: Props) {
  const [raw, setRaw] = useState('')
  const [name, setName] = useState('')
  const [remote, setRemote] = useState(false)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const [output, setOutput] = useState('')
  const fail = t('请检查节点格式、标签是否重复或订阅地址是否可用')
  const change = (text: string) => {
    setRaw(text)
    setOutput('')
    setMessage('')
  }

  async function submit(suffix = '') {
    setBusy(true)
    setMessage('')
    setOutput('')
    try {
      const path = converter ? '/api/convert' : '/api/outbounds' + suffix
      const result = await postApi(path, suffix ? {} : remote ? { name, url: raw } : { name, raw }, state.csrf)
      if (!result.ok) {
        setMessage(fail)
      } else if (result.nodes) {
        setOutput(JSON.stringify(result.nodes, null, 2))
      } else if (result.state) {
        ingest(result.state)
        if (!suffix) {
          setName('')
          setRaw('')
        }
        setMessage(t('已更新出站草稿'))
      }
    } catch {
      setMessage(t('请求失败，请刷新页面后重试'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="space-y-4">
      <section className="sg-card p-5 space-y-4">
        <h2 className="font-bold text-lg">{converter ? t('节点转换') : t('服务端出站')}</h2>
        <p className="text-sm opacity-80">{converter ? t('转换结果可能包含凭证，请妥善保管。转换不会修改草稿。') :
          t('应用后写入服务端配置，默认直连，可在分流页修改。订阅仅在添加和手动刷新时读取。')}</p>
        {!converter && state.route_targets?.filter(tag => tag.endsWith('|Cluster')).map(tag =>
          <div key={tag} className="flex flex-wrap gap-2 text-sm">
            <span>{t('已启用互联出站')}</span><code className="break-all">{tag}</code>
          </div>)}
        <fieldset disabled={busy} className="space-y-3">
          {!converter && <>
            <div className="flex gap-2">
              {[false, true].map(value => (
                <button key={String(value)} aria-pressed={remote === value}
                  className={remote === value ? 'sg-btn-primary' : 'sg-btn-secondary'}
                  onClick={() => { if (value !== remote) { setRemote(value); change('') } }}>
                  {value ? t('外部订阅') : t('手动导入')}
                </button>
              ))}
            </div>
            <input className="sg-input p-3 w-full" value={name} maxLength={128}
              placeholder={t('来源名称')} aria-label={t('来源名称')} onChange={e => setName(e.target.value)} />
          </>}
          <p className="text-xs opacity-80">{t('支持 sing-box JSON（HTTP、SOCKS、Naive、Hysteria2、TUIC、AnyTLS）及后三种协议的基础分享链接，最大 512 KiB。')}</p>
          {remote ? <input type="url" className="sg-input p-3 w-full" placeholder="https://…"
            autoComplete="off" aria-label={t('外部订阅')} value={raw} onChange={e => change(e.target.value)} /> :
            <>
              <textarea className="sg-input w-full p-3 font-mono text-sm" spellCheck={false} rows={7}
                aria-label={t('节点输入')} placeholder='{"type":"socks","tag":"office","server":"example.org","server_port":1080}'
                value={raw} onChange={e => change(e.target.value)} />
              <div className="flex flex-wrap gap-3 items-center text-sm">
                <label className="sg-btn-secondary cursor-pointer">{t('读取文件')}
                  <input type="file" className="sr-only" onChange={async e => {
                    const file = e.target.files?.[0]
                    e.target.value = ''
                    if (!file) return
                    change('')
                    if (file.size > 524288) return setMessage(fail)
                    try { change(await file.text()) } catch { setMessage(fail) }
                  }} />
                </label>
                {converter && <button className="sg-btn-secondary" disabled={!state.all_outbounds_json}
                  onClick={() => change(state.all_outbounds_json)}>{t('载入当前入站')}</button>}
              </div>
            </>}
          <button className="sg-btn-primary" onClick={() => submit()} disabled={!raw.trim() || (!converter && !name.trim())}>
            {busy ? '…' : converter ? t('转换为 sing-box JSON') : t('添加到草稿')}
          </button>
        </fieldset>
        {message && <p role="status" className="text-sm font-semibold">{message}</p>}
      </section>
      {output && <section className="sg-card p-5 space-y-3">
        <textarea aria-label="JSON" className="sg-input w-full p-3 font-mono text-sm" readOnly rows={12} value={output} />
        <button className="sg-btn-secondary" onClick={() => copy(output, 'converted')}>{copied ? '✓' : t('复制结果')}</button>
      </section>}
      {!converter && state.sources.map(src => (
        <section key={src.id} className="sg-card p-5 space-y-3">
          <div className="flex flex-wrap gap-2 items-center">
            <h3 className="font-semibold break-all mr-auto">{src.name} · {src.tags.length}</h3>
            {src.remote && <button disabled={busy} className="sg-btn-secondary"
              onClick={() => submit('/' + src.id + '/refresh')}>{t('刷新订阅')}</button>}
            <button disabled={busy} className="sg-btn-secondary"
              onClick={() => submit('/' + src.id + '/delete')}>{t('移除来源')}</button>
          </div>
          <div className="flex gap-2 flex-wrap">{src.tags.map(tag =>
            <span className="text-xs break-all rounded-lg border px-2 py-1" key={tag}>{tag}</span>)}</div>
        </section>
      ))}
    </div>
  )
}
