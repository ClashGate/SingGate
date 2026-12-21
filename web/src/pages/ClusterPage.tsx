import { useEffect, useState } from 'react'
import { postApi } from '../lib/api'
import type { ClusterView } from '../lib/types'

type Action = 'grant-inventory' | 'revoke-inventory' | 'inventory' | 'invite' | 'join' | 'cancel' | 'check' | 'remove' | 'leave' | 'status'

export function ClusterPage({ csrf, t }: { csrf: string; t: (key: string) => string }) {
  const [view, setView] = useState<ClusterView>()
  const [origin, setOrigin] = useState('')
  const [code, setCode] = useState('')
  const [issued, setIssued] = useState('')
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const [confirm, setConfirm] = useState<Action>()

  useEffect(() => {
    let current = true
    postApi('/api/cluster', { action: 'status' }, csrf).then(result => {
      if (current) {
        setView(result.cluster)
        setFailed(!result.ok)
      }
    }).catch(() => { if (current) setFailed(true) })
    return () => { current = false }
  }, [csrf])

  useEffect(() => {
    if (!view?.expires) return
    const timer = window.setTimeout(() => setIssued(''), Math.max(0, view.expires * 1000 - Date.now()))
    return () => window.clearTimeout(timer)
  }, [view?.expires])

  async function run(action: Action) {
    setBusy(true)
    setView(prev => prev && { ...prev, nodes: undefined, inventory: undefined })
    setConfirm(undefined)
    setFailed(false)
    try {
      const response = await postApi('/api/cluster', {
        action,
        origin: view?.origin ?? origin.trim(),
        invitation: action === 'join' ? code.trim() : undefined,
      }, csrf, 15000)
      if (!response.ok || !response.cluster) {
        setFailed(true)
        return
      }
      setView(response.cluster)
      if (action === 'invite') setIssued(response.invitation ?? '')
      else if (response.cluster.status !== 'redeem') setIssued('')
      setOrigin('')
    } catch {
      setFailed(true)
    } finally {
      setCode('')
      setBusy(false)
    }
  }

  const pending = !!view?.expires
  const time = (seconds?: number) => seconds ? new Date(seconds * 1000).toLocaleString() : '—'
  return (
    <fieldset disabled={busy} className="sg-card p-5 space-y-4 min-w-0">
      <h2 className="font-bold text-lg">{t('集群管理')}</h2>
      <p className="text-sm">{t('仅配对两个已有的公网 HTTPS 面板。请核对地址。新配对默认共享本机节点名称、协议和监听状态，可随时撤销。')}</p>
      {view?.status === 'empty' && (
        <>
          <label className="block space-y-2 text-sm">
            <span>{t('对方面板地址')}</span>
            <input className="sg-input p-3 w-full" type="url" autoComplete="off" placeholder="https://panel.example.org:8443"
              value={origin} onChange={e => { setOrigin(e.target.value); setConfirm(undefined) }} />
          </label>
          <button className="sg-btn-secondary" disabled={!origin.trim()} onClick={() => setConfirm('invite')}>{t('创建一次性邀请')}</button>
          <label className="block space-y-2 text-sm">
            <span>{t('已有邀请？输入对方提供的邀请码')}</span>
            <input className="sg-input p-3 w-full" type="password" autoComplete="off" value={code}
              onChange={e => { setCode(e.target.value); setConfirm(undefined) }} />
          </label>
          <button className="sg-btn-primary" disabled={!origin.trim() || !code.trim()} onClick={() => setConfirm('join')}>{t('使用邀请配对')}</button>
        </>
      )}
      {view?.origin && <strong className="block break-all">{view.origin}</strong>}
      {pending && (
        <>
          <p className="text-sm">{t('邀请五分钟内有效，仅私下告知对方管理员。到期时间')} {time(view?.expires)}</p>
          {issued && <input className="sg-input p-3 w-full font-mono" aria-label={t('一次性邀请码')} readOnly
            value={issued} onFocus={e => e.target.select()} />}
          <div className="flex gap-2 flex-wrap">
            <button className="sg-btn-secondary" onClick={() => run('status')}>{t('刷新配对状态')}</button>
            <button className="sg-btn-secondary" onClick={() => run('cancel')}>{t('取消邀请')}</button>
          </div>
        </>
      )}
      {view?.origin && !pending && (
        <>
          <p>{view.status === 'online' ? t('面板可达') : view.status === 'unreachable' ? t('面板不可达') : t('已配对，尚未检查')}</p>
          <p className="text-sm">{t('对方版本')} {view.version ?? '—'} · {t('最近成功联系')} {time(view.last)}</p>
          <a className="sg-btn-secondary" href={view.origin + '/login'} target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer">
            {t('打开对方登录页')}
          </a>
          <section className="space-y-3">
            <h3 className="font-semibold">{t('成员节点清单')}</h3>
            <p className="text-sm">{t('仅显示已应用节点的名称、协议和监听状态。每次手动刷新获取快照。')}</p>
            <button className="sg-btn-primary" onClick={() => run('inventory')}>{t('刷新对方节点')}</button>
            <div role="status" className="text-sm">
              {view.inventory === 'denied' && t('对方未授权读取节点清单')}
              {view.inventory === 'unreachable' && t('无法连接对方面板')}
              {view.inventory === 'incompatible' && t('对方版本过旧或清单不兼容')}
              {view.inventory === 'ok' && !view.nodes?.length && t('对方暂无已应用节点')}
            </div>
            {view.nodes?.map(node => (
              <div key={node.name} className="flex flex-wrap items-center gap-3 text-sm">
                <strong className="break-all">{node.name}</strong>
                <span>{node.protocol}</span>
                <span>{node.status === 'listening' ? t('正在监听') : node.status === 'not-listening' ? t('未在监听') : t('监听状态未知')}</span>
              </div>
            ))}
            <p className="text-sm">{view.sharing ? t('对方可以读取本机节点清单。') : t('本机节点清单未共享。')}</p>
            {view.sharing
              ? <button className="sg-btn-secondary" onClick={() => run('revoke-inventory')}>{t('撤销清单授权')}</button>
              : <button className="sg-btn-secondary" onClick={() => setConfirm('grant-inventory')}>{t('共享本机节点清单')}</button>}
          </section>
          <p className="text-sm">{t('移除仅撤销本机授权。退出会同时尝试通知对方。若对方离线，请在对方恢复后手动移除。')}</p>
          <div className="flex flex-wrap gap-2">
            <button className="sg-btn-primary" onClick={() => run('check')}>{t('检查成员健康状态')}</button>
            <button className="sg-btn-secondary" onClick={() => setConfirm('remove')}>{t('本机移除')}</button>
            <button className="sg-btn-secondary" onClick={() => setConfirm('leave')}>{t('退出配对')}</button>
          </div>
        </>
      )}
      {confirm && <div className="space-y-2">
        <p className="break-all">{confirm === 'grant-inventory' ? t('允许此面板读取本机节点名称、协议和监听状态？') : confirm === 'invite' || confirm === 'join' ? t('确认信任此面板？') : t('确认立即撤销授权？')} {view?.origin ?? origin}</p>
        <button className="sg-btn-primary" onClick={() => run(confirm)}>{t('确认操作')}</button>
        <button className="sg-btn-secondary" onClick={() => setConfirm(undefined)}>{t('取消')}</button>
      </div>}
      {failed && <p role="alert" className="text-sm">{t('操作失败，请检查 HTTPS 地址、邀请和配对状态。')} <button className="sg-btn-secondary" onClick={() => run('status')}>{t('刷新配对状态')}</button></p>}
    </fieldset>
  )
}
