import { useEffect, useState } from 'react'

type Reply = {
  ok: boolean; links?: string[]; nodes?: { name: string; kind: string; compatible: boolean }[];
  members?: string[]; url?: string; version?: string
}

export function BridgeMembers({ csrf, t }: { csrf: string; t: (s: string) => string }) {
  const [links, setLinks] = useState<string[]>([])
  const [origin, setOrigin] = useState('')
  const [key, setKey] = useState('')
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const [views, setViews] = useState<Record<string, Reply>>({})
  const [remove, setRemove] = useState('')
  const [directory, setDirectory] = useState<Record<string, Reply>>({})
  async function request(action: string, peer = '', name = '', member = ''): Promise<Reply> {
    const response = await fetch('/api/bridge/manage', {
      method: 'POST', credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
      body: JSON.stringify({ action, origin: peer, name, member, key: action === 'save' ? key.trim() : undefined }),
    })
    const out = await response.json() as Reply
    if (!response.ok || !out.ok) throw Error()
    return out
  }
  useEffect(() => {
    let current = true
    request('list').then(r => { if (current) setLinks(r.links ?? []) }).catch(() => {})
    return () => { current = false }
  // The list request only uses the current authenticated CSRF token.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [csrf])
  useEffect(() => {
    if (!links.length) return
    let current = true
    let loading = false
    async function syncDirectory() {
      if (loading || document.hidden) return
      loading = true
      try {
        for (let i = 0; current && i < links.length; i += 4) {
          await Promise.all(links.slice(i, i + 4).map(async (peer) => {
            try {
              const r = await request('members', peer)
              if (current) setDirectory(previous => ({ ...previous, [peer]: r }))
            } catch {
              // A temporarily unavailable anchor must not erase the last view.
            }
          }))
        }
      } finally { loading = false }
    }
    void syncDirectory()
    const timer = window.setInterval(syncDirectory, 30_000)
    return () => { current = false; window.clearInterval(timer) }
  // Directory requests only require the current links and the authenticated CSRF token.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [links, csrf])

  async function act(action: string, peer: string, name = '', member = '') {
    if (busy) return
    const opens = action === 'open' || action === 'open-member'
    const popup = opens ? window.open('about:blank', '_blank') : null
    if (popup) popup.opener = null
    setBusy(true)
    setNotice('')
    try {
      const r = await request(action, peer, name, member)
      if (r.links) setLinks(r.links)
      if (r.nodes) setViews(v => ({ ...v, [peer]: r }))
      if (action === 'save') { setOrigin(''); setKey('') }
      if (action === 'remove') {
        setRemove('')
        setViews(v => Object.fromEntries(Object.entries(v).filter(([k]) => k !== peer)))
        setDirectory(v => Object.fromEntries(Object.entries(v).filter(([k]) => k !== peer)))
      }
      if (opens) {
        const url = new URL(r.url ?? '')
        const expectedOrigin = action === 'open-member' ? member : peer
        const expectedPath = action === 'open-member' ? '/cluster-login' : '/bridge/v1/login'
        if (url.origin !== expectedOrigin || url.pathname !== expectedPath || !popup) throw Error()
        popup.location.replace(url.href)
      } else setNotice(t('操作已完成'))
    } catch {
      popup?.close()
      setNotice(t('对接失败，请确认两个面板均已保存地址和密钥。'))
    } finally { setBusy(false) }
  }
  function generate() {
    setKey(Array.from(crypto.getRandomValues(new Uint8Array(32)), b => b.toString(16).padStart(2, '0')).join(''))
  }
  return <fieldset disabled={busy} className="sg-card p-5 space-y-3 min-w-0">
    <h2 className="font-bold text-lg">{t('ClashGate 对接')}</h2>
    <p className="text-sm">{t('只对接一台面板，其余集群成员会自动显示，可直接免登。')}</p>
    <p className="text-sm">{t('在两个面板分别填写对方 HTTPS 地址，并使用同一把对接密钥。每对面板使用不同密钥。')}</p>
    <form className="grid gap-2 sm:grid-cols-2" onSubmit={e => { e.preventDefault(); void act('save', origin.trim()) }}>
      <input aria-label={t('对方面板地址')} className="sg-input px-3 py-2" type="url" required value={origin} onChange={e => setOrigin(e.target.value)} placeholder="https://clashgate.example.com" />
      <input aria-label={t('对接密钥')} className="sg-input px-3 py-2" type="text" autoComplete="off" spellCheck={false} required pattern="[a-f0-9]{64}" value={key} onChange={e => setKey(e.target.value)} />
      <button className="sg-btn-secondary" type="button" onClick={generate}>{t('生成对接密钥')}</button>
      <button className="sg-btn-primary" type="submit">{t('保存对接')}</button>
    </form>
    {notice && <p role="status" className="text-sm">{notice}</p>}
    {links.map(peer => <div key={peer} className="border-t pt-3 space-y-2">
      <strong className="break-all">{peer} {(views[peer]?.version ?? directory[peer]?.version) && `· v${views[peer]?.version ?? directory[peer]?.version}`}</strong>
      <div className="flex flex-wrap gap-2">
        <button className="sg-btn-secondary" onClick={() => void act('open', peer)}>{t('免登录打开')}</button>
        <button className="sg-btn-secondary" onClick={() => void act('read', peer)}>{t('刷新节点与成员')}</button>
        {remove === peer
          ? <><button className="sg-btn-danger" onClick={() => void act('remove', peer)}>{t('确认解除对接和移除导入节点')}</button><button className="sg-btn-secondary" onClick={() => setRemove('')}>{t('取消')}</button></>
          : <button className="sg-btn-secondary" onClick={() => setRemove(peer)}>{t('解除对接')}</button>}
      </div>
      {views[peer]?.nodes?.map(n => <div key={n.name} className="flex flex-wrap gap-2 items-center text-sm">
        <span className="w-48 break-all">{n.name} · {n.kind}</span>
        {n.compatible ? <button className="sg-btn-secondary" onClick={() => void act('import', peer, n.name)}>{t('导入订阅')}</button> : <span>{t('不兼容')}</span>}
        <button className="sg-btn-secondary" onClick={() => void act('unimport', peer, n.name)}>{t('移出订阅')}</button>
      </div>)}
      {(directory[peer]?.members ?? views[peer]?.members ?? []).filter(m => !links.includes(m)).map(m =>
        <div key={m} className="flex flex-wrap gap-2 items-center"><span className="break-all text-sm">{m}</span>
          <button className="sg-btn-secondary" onClick={() => void act('open-member', peer, '', m)}>{t('免登录打开')}</button>
        </div>)}
    </div>)}
  </fieldset>
}
