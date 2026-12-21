import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { AnimatePresence, motion } from 'framer-motion'
import {
  Network,
  Route,
  Braces,
  Link2,
  FileJson,
  Activity,
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronRight,
  Eye,
  EyeOff,
  Globe,
  House,
  Layers,
  LogOut,
  RefreshCw,
  RotateCcw,
  Settings,
  Shield,
  Sparkles,
} from 'lucide-react'
import { ApiError, fetchCoreTask, fetchSession, fetchState, fetchUpgradeStatus, postApi } from './lib/api'
import { loadSavedLang, saveLang, translate, translateCode } from './lib/i18n'
import { applyTheme, loadSavedTheme } from './lib/theme'
import type {
  ApiResult,
  CertTaskStatus,
  ClientState,
  InboundView,
  LangCode,
  PendingItem,
  TabKey,
  ThemeMode,
  UpgradeStatus,
} from './lib/types'
import { AddNodeModal, type AddNodePayload } from './components/AddNodeModal'
import { ConfirmDialog, type ConfirmState } from './components/ConfirmDialog'
import { PasswordModal } from './components/PasswordModal'
import { QrModal } from './components/QrModal'
import { Spinner } from './components/Spinner'
import { Toast, type ToastState } from './components/Toast'
import { AboutPage } from './pages/AboutPage'
import { CertsPage } from './pages/CertsPage'
import { HomePage } from './pages/HomePage'
import { ClusterPage } from './pages/ClusterPage'
import { CustomPage } from './pages/CustomPage'
import { RoutingPage } from './pages/RoutingPage'
import { ExitsPage } from './pages/ExitsPage'
import { NodesPage } from './pages/NodesPage'
import { SettingsPage } from './pages/SettingsPage'

const TAB_PATHS: Record<TabKey, string> = {
  home: '/',
  nodes: '/nodes',
  outbounds: '/outbounds',
  routing: '/routing',
  advanced: '/advanced',
  cluster: '/cluster',
  readable: '/readable',
  certs: '/certs',
  settings: '/settings',
  about: '/about',
}

function tabFromPath(pathname: string): TabKey {
  if (pathname === '/outbounds') return 'outbounds'
  if (pathname === '/advanced') return 'advanced'
  if (pathname === '/cluster') return 'cluster'
  if (pathname === '/routing') return 'routing'
  if (pathname === '/readable') return 'readable'
  if (pathname === '/nodes') return 'nodes'
  if (pathname === '/certs' || pathname === '/cert') return 'certs'
  if (pathname === '/settings') return 'settings'
  if (pathname === '/about') return 'about'
  return 'home'
}

function fmtBytes(b: number): string {
  const n = Math.max(0, Number(b) || 0)
  if (n >= 1024 ** 4) return `${(n / 1024 ** 4).toFixed(2)} TB`
  if (n >= 1024 ** 3) return `${(n / 1024 ** 3).toFixed(2)} GB`
  if (n >= 1024 ** 2) return `${(n / 1024 ** 2).toFixed(1)} MB`
  if (n >= 1024) return `${(n / 1024).toFixed(0)} KB`
  return `${Math.round(n)} B`
}

export function App() {
  const [booting, setBooting] = useState(true)
  const [authed, setAuthed] = useState(false)
  const [metaVersion, setMetaVersion] = useState('0.22')
  const [metaCoreVer, setMetaCoreVer] = useState('')
  const [state, setState] = useState<ClientState | null>(null)
  const [activeTab, setActiveTab] = useState<TabKey>(() => tabFromPath(window.location.pathname))
  const [lang, setLang] = useState<LangCode>(() => loadSavedLang('zh'))
  const [theme, setTheme] = useState<ThemeMode>(() => loadSavedTheme())
  const [busyKey, setBusyKey] = useState('')
  const [copiedKey, setCopiedKey] = useState('')
  // A detached panel upgrade is being tracked; the page reloads when it lands.
  const [upgrading, setUpgrading] = useState(false)
  const upgradingRef = useRef(false)
  const resumeCheckedRef = useRef(false)

  // Login form state
  const [loginUser, setLoginUser] = useState('admin')
  const [loginPass, setLoginPass] = useState('')
  const [loginShowPw, setLoginShowPw] = useState(false)
  const [loginError, setLoginError] = useState('')
  const [loginBusy, setLoginBusy] = useState(false)

  // Modals
  const [addModalOpen, setAddModalOpen] = useState(false)
  const [editNode, setEditNode] = useState<InboundView | null>(null)
  const [pwModalOpen, setPwModalOpen] = useState(false)
  const [qrModal, setQrModal] = useState<{ open: boolean; title: string; caption: string; value: string }>({
    open: false,
    title: '',
    caption: '',
    value: '',
  })
  const [confirm, setConfirm] = useState<ConfirmState>({
    open: false,
    title: '',
    message: '',
    confirmText: '',
    tone: 'default',
    onConfirm: null,
  })

  // Toast
  const [toast, setToast] = useState<ToastState>({
    show: false,
    ok: true,
    msg: '',
    detail: '',
    detailOpen: false,
  })
  const toastTimerRef = useRef<number | null>(null)

  // Speed calculation between 15s state polls
  const [trafficRate, setTrafficRate] = useState<{ up: string; down: string } | null>(null)
  const trafficSampleRef = useRef<{ up: number; down: number; at: number } | null>(null)
  const busyKeyRef = useRef('')
  busyKeyRef.current = busyKey

  const t = useCallback(
    (zhKey: string, params?: Record<string, string | number>) => translate(lang, zhKey, params),
    [lang]
  )

  const tCode = useCallback(
    (code: string, params?: Record<string, string | number>) => translateCode(lang, code, params),
    [lang]
  )

  const armToastTimer = useCallback((ms: number) => {
    if (toastTimerRef.current) window.clearTimeout(toastTimerRef.current)
    toastTimerRef.current = window.setTimeout(() => {
      setToast((prev) => (prev.detailOpen ? prev : { ...prev, show: false }))
    }, ms)
  }, [])

  const showToast = useCallback(
    (msg: string, ok = true, detail = '') => {
      if (!msg) return
      const cleanDetail = ok ? '' : detail
      setToast({ show: true, ok, msg, detail: cleanDetail, detailOpen: false })
      armToastTimer(cleanDetail ? 12000 : 4200)
    },
    [armToastTimer]
  )

  const ingestState = useCallback((next: ClientState) => {
    setState(next)
    setMetaVersion(next.version)
    if (next.core_version) setMetaCoreVer(next.core_version)
    const now = Date.now()
    const up = Number(next.status.traffic_up_bytes || 0)
    const down = Number(next.status.traffic_down_bytes || 0)
    const prev = trafficSampleRef.current
    if (!prev || now - prev.at >= 3000) {
      trafficSampleRef.current = { up, down, at: now }
      if (prev) {
        const dt = (now - prev.at) / 1000
        if (dt > 120 || up < prev.up || down < prev.down) {
          setTrafficRate(null)
        } else {
          setTrafficRate({
            up: fmtBytes((up - prev.up) / dt),
            down: fmtBytes((down - prev.down) / dt),
          })
        }
      }
    }
  }, [])

  // Initial session bootstrap
  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const sess = await fetchSession()
        if (!alive) return
        setMetaVersion(sess.version || '0.22')
        setMetaCoreVer(sess.core_version || '')
        const chosenLang = loadSavedLang(sess.default_lang || 'zh')
        setLang(chosenLang)
        saveLang(chosenLang)

        if (sess.authenticated) {
          const st = await fetchState()
          if (!alive) return
          ingestState(st)
          setAuthed(true)
          if (window.location.pathname === '/login') {
            window.history.replaceState(null, '', '/')
            setActiveTab('home')
          }
        }
      } catch {
        // stay on login view
      } finally {
        if (alive) setBooting(false)
      }
    })()
    return () => {
      alive = false
    }
  }, [ingestState])

  // Browser back/forward navigation
  useEffect(() => {
    const onPop = () => setActiveTab(tabFromPath(window.location.pathname))
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  // Update browser tab title with pending count
  useEffect(() => {
    const pending = state?.pending_count || 0
    document.title = pending > 0 ? `(${pending}) SingGate` : 'SingGate'
  }, [state?.pending_count])

  // Silent 15-second state refresh & visibility return refresh
  useEffect(() => {
    if (!authed) return
    let inFlight = false
    const refresh = async () => {
      if (document.hidden || busyKeyRef.current || inFlight) return
      inFlight = true
      try {
        const fresh = await fetchState()
        if (!busyKeyRef.current) ingestState(fresh)
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          setAuthed(false)
          setState(null)
          showToast(tCode('session_expired'), false)
        }
      } finally {
        inFlight = false
      }
    }
    const timer = window.setInterval(refresh, 15000)
    const onVis = () => {
      if (!document.hidden) void refresh()
    }
    document.addEventListener('visibilitychange', onVis)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVis)
    }
  }, [authed, ingestState, showToast, tCode])

  const selectTab = useCallback((tab: TabKey) => {
    setActiveTab(tab)
    const target = TAB_PATHS[tab]
    if (window.location.pathname !== target) {
      window.history.pushState(null, '', target)
    }
  }, [])

  const handleChangeTheme = useCallback((next: ThemeMode) => {
    setTheme(next)
    applyTheme(next)
  }, [])

  const handleChangeLang = useCallback((next: LangCode) => {
    setLang(next)
    saveLang(next)
  }, [])

  const handleCopy = useCallback(async (text: string, key: string) => {
    if (!text) return
    const mark = () => {
      setCopiedKey(key)
      window.setTimeout(() => {
        setCopiedKey((cur) => (cur === key ? '' : cur))
      }, 1600)
    }
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text)
        mark()
        return
      }
    } catch {}
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    try {
      document.execCommand('copy')
      mark()
    } finally {
      document.body.removeChild(ta)
    }
  }, [])

  const runMutation = useCallback(
    async (url: string, body: Record<string, unknown>, key: string): Promise<boolean> => {
      if (busyKeyRef.current) {
        showToast(t('上一个操作还在进行，请稍候'), false)
        return false
      }
      setBusyKey(key)
      try {
        const res = await postApi(url, body, state?.csrf)
        if (res.state) ingestState(res.state)
        const msg = res.code ? tCode(res.code, res.params) : res.ok ? t('操作成功') : t('操作失败')
        showToast(msg, res.ok, res.detail || '')
        return res.ok
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          setAuthed(false)
          setState(null)
          showToast(tCode('session_expired'), false)
          return false
        }
        if (err instanceof DOMException && err.name === 'AbortError') {
          showToast(t('请求超时，请稍后刷新查看状态'), false)
          return false
        }
        showToast(t('网络请求失败，请检查面板连接状态'), false)
        return false
      } finally {
        setBusyKey('')
      }
    },
    [ingestState, showToast, state?.csrf, t, tCode]
  )

  const handleUnauthorized = useCallback(() => {
    setAuthed(false)
    setState(null)
    showToast(tCode('session_expired'), false)
  }, [showToast, tCode])

  // Copied from ClashGate useUpdates.js reloadPanelAfterUpgrade: the upgrade runs detached and restarts
  // the panel; poll /api/upgrade-status through the restart, then report and reload.
  const trackUpgrade = useCallback(
    async (previousVersion: string) => {
      if (upgradingRef.current) return
      upgradingRef.current = true
      setUpgrading(true)
      setBusyKey('upgrade')
      const sleep = (ms: number) => new Promise((r) => window.setTimeout(r, ms))
      const deadline = Date.now() + 360000
      let sawDown = false
      let restartShown = false
      while (Date.now() < deadline) {
        await sleep(2000)
        let d: UpgradeStatus | null = null
        try {
          d = await fetchUpgradeStatus()
        } catch (err) {
          if (err instanceof ApiError && err.status === 401) {
            window.location.reload()
            return
          }
          sawDown = true
          if (!restartShown) {
            restartShown = true
            showToast(t('面板正在重启，请稍候……'), true)
          }
          continue
        }
        if (!d) continue
        // Back on a different version: the upgrade landed even if the status file was not rewritten yet.
        if (d.version && previousVersion && d.version !== previousVersion && (d.state !== 'running' || sawDown)) {
          d = { ...d, state: 'done', rc: 0 }
        }
        if (d.state !== 'done') {
          if (d.stale) break
          continue
        }
        if (Number(d.rc) === 0) {
          if (d.core_failed) {
            showToast(
              t('面板已升级到 v{v}，但 sing-box 内核这次没有更新成功，可以稍后在首页单独更新内核', { v: d.version }),
              false
            )
            await sleep(5000)
          } else {
            showToast(t('升级成功！当前版本 v{v}，即将刷新页面', { v: d.version }), true)
            await sleep(2500)
          }
          window.location.reload()
          return
        }
        showToast(t('升级失败'), false, d.tail || '')
        upgradingRef.current = false
        setUpgrading(false)
        setBusyKey('')
        return
      }
      showToast(t('升级超时，正在刷新页面……'), false)
      await sleep(2500)
      window.location.reload()
    },
    [showToast, t]
  )

  const startUpgrade = useCallback(async () => {
    const previous = state?.version || ''
    const ok = await runMutation('/api/upgrade', {}, '/api/upgrade')
    if (ok) void trackUpgrade(previous)
  }, [runMutation, state?.version, trackUpgrade])

  // ClashGate checkUpdateAndPrompt: a newer release asks to upgrade at once.
  const handleCheckUpdate = useCallback(async () => {
    if (busyKeyRef.current) {
      showToast(t('上一个操作还在进行，请稍候'), false)
      return
    }
    setBusyKey('check-update')
    let res: ApiResult | null = null
    try {
      res = await postApi('/api/check-update', {}, state?.csrf, 60000)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        handleUnauthorized()
      } else {
        showToast(t('网络请求失败，请检查面板连接状态'), false)
      }
      return
    } finally {
      setBusyKey('')
    }
    if (!res) return
    if (res.state) ingestState(res.state)
    if (!res.ok) {
      showToast(tCode(res.code, res.params), false, res.detail || '')
      return
    }
    if (res.update_available) {
      const latest = String(res.params?.latest ?? '')
      const current = String(res.params?.current ?? state?.version ?? '')
      setConfirm({
        open: true,
        title: t('检查更新'),
        message: t('检测到新版本 v{latest}（当前版本 v{current}），是否立即升级？', { latest, current }),
        confirmText: t('立即升级'),
        tone: 'default',
        onConfirm: () => void startUpgrade(),
      })
      return
    }
    showToast(tCode(res.code, res.params), true)
  }, [handleUnauthorized, ingestState, showToast, startUpgrade, state?.csrf, state?.version, t, tCode])

  // ClashGate updateCoreDirect: start the background task, then poll until it reports done.
  const runCoreUpdate = useCallback(async () => {
    if (busyKeyRef.current) {
      showToast(t('上一个操作还在进行，请稍候'), false)
      return
    }
    setBusyKey('core-update')
    const sleep = (ms: number) => new Promise((r) => window.setTimeout(r, ms))
    try {
      let start: ApiResult | null = null
      try {
        start = await postApi('/api/core/update', {}, state?.csrf, 30000)
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          handleUnauthorized()
        } else {
          showToast(t('网络请求失败，请检查面板连接状态'), false)
        }
        return
      }
      if (!start) return
      if (!start.ok) {
        showToast(tCode(start.code, start.params), false, start.detail || '')
        return
      }
      const deadline = Date.now() + 300000
      while (Date.now() < deadline) {
        await sleep(1500)
        let task: CertTaskStatus | null = null
        try {
          task = await fetchCoreTask()
        } catch (err) {
          if (err instanceof ApiError && err.status === 401) {
            handleUnauthorized()
            return
          }
          continue // the core restart may drop a request; keep polling
        }
        if (!task) continue
        if (task.done && !task.running) {
          if (task.state) ingestState(task.state)
          showToast(tCode(task.code, task.params), task.ok, task.detail || '')
          return
        }
      }
      showToast(t('更新内核等待超时，请刷新页面查看内核版本状态'), false)
    } finally {
      setBusyKey('')
    }
  }, [handleUnauthorized, ingestState, showToast, state?.csrf, t, tCode])

  // Page opened or refreshed during an upgrade: keep tracking it (ClashGate resumeUpgradeIfRunning).
  useEffect(() => {
    if (!authed || !state || resumeCheckedRef.current) return
    resumeCheckedRef.current = true
    if (state.updates?.upgrading) void trackUpgrade(state.version)
  }, [authed, state, trackUpgrade])

  const handleLogin = async (e: FormEvent) => {
    e.preventDefault()
    if (loginBusy) return
    setLoginBusy(true)
    setLoginError('')
    try {
      const res = await postApi('/api/login', { username: loginUser, password: loginPass })
      if (res.ok && res.state) {
        ingestState(res.state)
        setAuthed(true)
        setLoginPass('')
        if (window.location.pathname === '/login') {
          window.history.replaceState(null, '', '/')
        }
      } else {
        setLoginError(tCode(res.code || 'invalid_credentials', res.params))
      }
    } catch (err) {
      if (err instanceof ApiError) {
        setLoginError(tCode(err.code || 'invalid_credentials', err.params))
      } else {
        setLoginError(t('网络请求失败，请检查面板连接状态'))
      }
    } finally {
      setLoginBusy(false)
    }
  }

  const handleLogout = async () => {
    try {
      await postApi('/api/logout', {}, state?.csrf)
    } catch {}
    setAuthed(false)
    setState(null)
    window.history.replaceState(null, '', '/login')
  }

  const handleApply = () => {
    if (!state) return
    if (state.pending_count > 0) {
      void runMutation('/api/apply', {}, '/api/apply')
      return
    }
    setConfirm({
      open: true,
      title: t('应用配置'),
      message: t('当前没有待应用的修改。仍要重新生成服务端配置并重载内核吗？sing-box 重载会短暂中断现有连接。'),
      confirmText: t('仍然应用'),
      tone: 'warn',
      onConfirm: () => void runMutation('/api/apply', {}, '/api/apply'),
    })
  }

  const handleDiscard = () => {
    if (!state || state.pending_count <= 0) return
    setConfirm({
      open: true,
      title: t('丢弃草稿'),
      message: t('确定丢弃所有待应用草稿？丢弃后未生效的变更将全部撤销，回到当前线上配置。'),
      confirmText: t('确认丢弃'),
      tone: 'danger',
      onConfirm: () => void runMutation('/api/discard', {}, '/api/discard'),
    })
  }

  const handleRotateSub = () => {
    setConfirm({
      open: true,
      title: t('更换链接'),
      message: t('确定更换订阅链接？需点击顶部「应用配置」后新链接才会生效（应用后旧链接立即失效）。'),
      confirmText: t('确认更换'),
      tone: 'warn',
      onConfirm: () => void runMutation('/api/reset-sub', {}, '/api/reset-sub'),
    })
  }

  const handleResetInbound = (item: InboundView) => {
    setConfirm({
      open: true,
      title: t('重置密码'),
      message: t('确定重置节点「{name}」的凭证？点顶部「应用配置」后生效，客户端需要重新更新订阅。', {
        name: item.name,
      }),
      confirmText: t('确认重置'),
      tone: 'warn',
      onConfirm: () => void runMutation(`/api/inbounds/${item.id}/reset`, {}, `rst-${item.key}`),
    })
  }

  const handleDeleteInbound = (item: InboundView) => {
    setConfirm({
      open: true,
      title: t('删除节点'),
      message: t('确定删除节点「{name}」？点顶部「应用配置」后生效。', { name: item.name }),
      confirmText: t('确认删除'),
      tone: 'danger',
      onConfirm: () => void runMutation(`/api/inbounds/${item.id}/delete`, {}, `del-${item.key}`),
    })
  }

  const handleUpdateCore = () => {
    setConfirm({
      open: true,
      title: t('更新内核'),
      message: t('将下载最新的 sing-box 内核并重启。重启时所有连接会中断几秒钟，客户端会自动重连。'),
      confirmText: t('确认更新'),
      tone: 'warn',
      onConfirm: () => void runCoreUpdate(),
    })
  }

  const handleToggleAutoUpdate = (next: boolean) => {
    void runMutation('/api/settings', { auto_update: next }, '/api/settings')
  }

  const formatPendingItem = (item: PendingItem): string => {
    if (item.op === 'routing') return t('服务端分流')
    if (item.op === 'client-routing') return t('客户端分流')
    if (item.kind === 'outbound') {
      const symbol = item.op === 'add' ? '+' : item.op === 'delete' ? '−' : '↻'
      return symbol + ' ' + t('服务端出站') + ' · ' + item.name
    }
    if (item.op === 'add') {
      return t('+ 添加节点「{name}」（端口 {port}）', { name: item.name, port: item.port ?? 0 })
    }
    if (item.op === 'delete') return t('- 删除节点「{name}」', { name: item.name })
    if (item.op === 'edit') return t('~ 编辑节点「{name}」', { name: item.name })
    if (item.op === 'reset-password') return t('~ 重置凭证「{name}」', { name: item.name })
    if (item.op === 'reset-sub') return t('~ 更换订阅链接')
    return item.name
  }

  // Core status helpers
  const coreMeta = useMemo(() => {
    const act = state?.status.active || 'unknown'
    const textMap: Record<string, string> = {
      active: t('运行中'),
      inactive: t('已停止'),
      failed: t('失败'),
      activating: t('启动中'),
    }
    const label = textMap[act] || t('未知')
    let tone: 'ok' | 'warn' | 'bad' = 'ok'
    if (act === 'inactive' || act === 'failed') tone = 'bad'
    else if (act !== 'active') tone = 'warn'
    else if ((state?.status.live_total || 0) > 0 && (state?.status.live_up || 0) < (state?.status.live_total || 0)) {
      tone = 'warn'
    }
    return { label, tone }
  }, [state?.status.active, state?.status.live_total, state?.status.live_up, t])

  const certAlert = useMemo(() => {
    if (!state) return ''
    const c = state.cert
    if (!c.present) return t('没有找到有效的 HTTPS 证书，客户端可能无法连接或更新订阅')
    if (!c.valid || (c.days_left !== null && c.days_left < 0)) {
      return t('证书已过期，客户端无法连接或更新订阅')
    }
    if (c.days_left !== null && c.days_left < c.warn_days) {
      return state.settings.cert_mode === 'manual'
        ? t('证书将于 {n} 天后过期，请及时更换手动证书', { n: c.days_left })
        : t('证书将于 {n} 天后过期，请检查 sing-box 自动续期状态', { n: c.days_left })
    }
    return ''
  }, [state, t])

  const coreUptimeText = useMemo(() => {
    const sec = state?.status.uptime_s
    if (sec === null || sec === undefined || sec < 0) return ''
    const d = Math.floor(sec / 86400)
    const h = Math.floor((sec % 86400) / 3600)
    const m = Math.floor((sec % 3600) / 60)
    if (d > 0) return t('已运行 {d} 天 {h} 小时', { d, h })
    if (h > 0) return t('已运行 {h} 小时 {m} 分钟', { h, m })
    return t('已运行 {m} 分钟', { m: Math.max(1, m) })
  }, [state?.status.uptime_s, t])

  const navItems: Array<{ tab: TabKey; label: string; icon: typeof House }> = [
    { tab: 'home', label: t('首页'), icon: House },
    { tab: 'nodes', label: t('节点'), icon: Layers },
    { tab: 'outbounds', label: t('服务端出站'), icon: Network },
    { tab: 'cluster', label: t('集群管理'), icon: Link2 },
    { tab: 'advanced', label: t('自定义服务端'), icon: Braces },
    { tab: 'routing', label: t('分流'), icon: Route },
    { tab: 'readable', label: t('节点转换'), icon: FileJson },
    { tab: 'certs', label: t('HTTPS 证书'), icon: Shield },
    { tab: 'settings', label: t('设置'), icon: Settings },
  ]

  if (booting) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <Spinner size={22} />
      </div>
    )
  }

  // Login view
  if (!authed || !state) {
    return (
      <div className="min-h-screen flex items-center justify-center p-4 sm:p-6">
        <motion.div
          initial={{ opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.24, ease: [0.16, 1, 0.3, 1] }}
          className="sg-card w-full max-w-[400px] p-6 sm:p-8"
        >
          <div className="flex items-center justify-between mb-6">
            <div className="flex items-center gap-3">
              <img src="/brand/singgate-96.png" width="48" height="48" className="shrink-0 rounded-xl" alt="" />
              <div>
                <div className="flex items-center gap-2">
                  <h1 className="sg-wordmark text-lg font-bold tracking-tight leading-none">SingGate</h1>
                  <span
                    dir="ltr"
                    className="px-2 py-0.5 text-[11px] font-mono font-medium rounded-full border tabular-nums"
                    style={{
                      background: 'var(--sg-surface-muted)',
                      borderColor: 'var(--sg-border)',
                      color: 'var(--sg-text-secondary)',
                    }}
                  >
                    v{metaVersion}
                  </span>
                </div>
                <p className="text-xs mt-1.5" style={{ color: 'var(--sg-text-muted)' }}>
                  {t('采用 sing-box 核心，简单安全。')}
                </p>
              </div>
            </div>
            <button
              type="button"
              onClick={() => handleChangeLang(lang === 'zh' ? 'en' : 'zh')}
              aria-label={t('语言')}
              className="sg-btn-secondary sg-btn-sm shrink-0"
            >
              <Globe size={13} />
              <span>{lang === 'zh' ? 'EN' : '中文'}</span>
            </button>
          </div>

          {loginError && (
            <div
              role="alert"
              className="mb-4 rounded-xl px-3.5 py-2.5 text-xs font-medium border"
              style={{
                background: 'var(--sg-danger-bg)',
                borderColor: 'var(--sg-danger-border)',
                color: 'var(--sg-danger)',
              }}
            >
              {loginError}
            </div>
          )}

          <form onSubmit={handleLogin} className="space-y-4">
            <div>
              <label
                htmlFor="login-u"
                className="block text-xs font-medium mb-1.5"
                style={{ color: 'var(--sg-text-secondary)' }}
              >
                {t('管理员账号')}
              </label>
              <input
                id="login-u"
                type="text"
                value={loginUser}
                onChange={(e) => setLoginUser(e.target.value)}
                autoComplete="username"
                required
                className="sg-input w-full h-10 px-3.5 text-sm"
              />
            </div>

            <div>
              <label
                htmlFor="login-p"
                className="block text-xs font-medium mb-1.5"
                style={{ color: 'var(--sg-text-secondary)' }}
              >
                {t('面板密码')}
              </label>
              <div dir="ltr" className="relative">
                <input
                  id="login-p"
                  type={loginShowPw ? 'text' : 'password'}
                  value={loginPass}
                  onChange={(e) => setLoginPass(e.target.value)}
                  autoComplete="current-password"
                  placeholder={t('请输入面板密码')}
                  required
                  autoFocus
                  className="sg-input w-full h-10 pl-3.5 pr-10 text-sm"
                />
                <button
                  type="button"
                  onClick={() => setLoginShowPw((v) => !v)}
                  aria-label={loginShowPw ? t('隐藏密码') : t('显示密码')}
                  className="absolute inset-y-0 right-0 w-10 flex items-center justify-center rounded-r-xl"
                  style={{ color: 'var(--sg-text-muted)' }}
                >
                  {loginShowPw ? <EyeOff size={15} /> : <Eye size={15} />}
                </button>
              </div>
            </div>

            <button type="submit" disabled={loginBusy} className="sg-btn-primary w-full h-10 text-sm mt-1">
              {loginBusy && <Spinner size={14} />}
              {loginBusy ? t('登录中…') : t('登 录')}
            </button>
          </form>

          {metaCoreVer && (
            <div className="mt-5 pt-4 border-t text-[11px] font-mono text-center" style={{ borderColor: 'var(--sg-border)', color: 'var(--sg-text-muted)' }}>
              sing-box v{metaCoreVer}
            </div>
          )}
        </motion.div>

        <Toast
          toast={toast}
          t={t}
          onToggleDetail={() => setToast((p) => ({ ...p, detailOpen: !p.detailOpen }))}
          onClose={() => setToast((p) => ({ ...p, show: false, detailOpen: false }))}
        />
      </div>
    )
  }

  const pageTitle =
    activeTab === 'about' ? t('关于') : (navItems.find((n) => n.tab === activeTab)?.label ?? t('首页'))
  // The About page is opened from Settings, so Settings stays highlighted.
  const navTab: TabKey = activeTab === 'about' ? 'settings' : activeTab
  const coreHasUpdate = !!state.updates?.core?.has_update && !upgrading
  const panelHasUpdate = !!state.updates?.panel?.has_update && !upgrading

  return (
    <div className="min-h-screen flex">
      {/* Desktop Sidebar */}
      <aside
        className="hidden lg:flex w-[236px] shrink-0 flex-col px-3.5 py-5 border-r"
        style={{ background: 'var(--sg-sidebar)', borderColor: 'var(--sg-border)' }}
      >
        <div className="flex items-center gap-3 px-2 pb-5">
          <img src="/brand/singgate-96.png" width="40" height="40" className="shrink-0 rounded-xl" alt="" />
          <div className="min-w-0">
            <div className="sg-wordmark text-[16px] font-bold tracking-tight leading-none">SingGate</div>
            <div className="text-[11px] mt-1 truncate" style={{ color: 'var(--sg-text-muted)' }}>
              {t('简单安全的 sing-box 服务端')}
            </div>
          </div>
        </div>

        <nav className="flex flex-col gap-1" aria-label={t('导航')}>
          {navItems.map((item) => {
            const Icon = item.icon
            const active = navTab === item.tab
            return (
              <button
                key={item.tab}
                type="button"
                aria-current={active ? 'page' : undefined}
                onClick={() => selectTab(item.tab)}
                className="relative flex items-center gap-2.5 w-full px-3 h-10 rounded-xl text-[13.5px] font-medium transition-colors"
                style={{ color: active ? 'var(--sg-accent-fg)' : 'var(--sg-text-secondary)' }}
              >
                {active && (
                  <motion.span
                    layoutId="sg-active-nav"
                    transition={{ type: 'spring', stiffness: 420, damping: 34 }}
                    className="absolute inset-0 rounded-xl"
                    style={{ background: 'var(--sg-accent)' }}
                  />
                )}
                <Icon size={16} className="relative z-10 shrink-0" />
                <span className="relative z-10">{item.label}</span>
              </button>
            )
          })}
        </nav>

        <div
          className="mt-auto pt-4 px-2 text-[11px] font-mono tabular-nums flex items-center justify-between"
          style={{ color: 'var(--sg-text-muted)' }}
        >
          <span>v{state.version}</span>
          <span>{state.core_version ? `sing-box ${state.core_version}` : 'sing-box'}</span>
        </div>
      </aside>

      {/* Main Column */}
      <div className="flex-1 min-w-0 flex flex-col">
        {/* Sticky Topbar */}
        <header
          className="sticky top-0 z-30 h-16 px-4 sm:px-6 flex items-center justify-between gap-3 border-b backdrop-blur-md"
          style={{ background: 'var(--sg-topbar)', borderColor: 'var(--sg-border)' }}
        >
          <div className="flex items-center gap-2.5 min-w-0">
            <img src="/brand/singgate-96.png" width="32" height="32" className="lg:hidden shrink-0 rounded-xl" alt="SingGate" />
            <h1 className="text-[17px] font-semibold tracking-tight truncate">{pageTitle}</h1>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <button
              type="button"
              disabled={state.custom_active || busyKey === '/api/apply'}
              onClick={handleApply}
              className={state.pending_count > 0 ? 'sg-btn-primary sg-btn-sm' : 'sg-btn-secondary sg-btn-sm'}
              style={
                state.pending_count > 0
                  ? { background: 'var(--sg-warn-btn)', color: '#ffffff' }
                  : undefined
              }
            >
              {busyKey === '/api/apply' ? <Spinner size={13} /> : <Sparkles size={13} />}
              <span>{busyKey === '/api/apply' ? t('应用中…') : t('应用配置')}</span>
              {state.pending_count > 0 && (
                <span className="px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-black/20 text-white tabular-nums">
                  {state.pending_count}
                </span>
              )}
            </button>

            <button
              type="button"
              onClick={() => handleChangeLang(lang === 'zh' ? 'en' : 'zh')}
              aria-label={t('语言')}
              className="sg-btn-secondary sg-btn-sm"
            >
              <Globe size={13} />
              <span className="hidden sm:inline">{lang === 'zh' ? '中文' : 'English'}</span>
            </button>

            <button type="button" onClick={handleLogout} className="sg-btn-secondary sg-btn-sm">
              <LogOut size={13} />
              <span className="hidden sm:inline">{t('退出')}</span>
            </button>
          </div>
        </header>

        {/* Main Workspace */}
        <main className="max-w-6xl w-full mx-auto px-4 sm:px-6 py-6 space-y-5 flex-1">
          {/* Mobile Nav */}
          <nav className="flex lg:hidden gap-1.5 overflow-x-auto pb-1" aria-label={t('导航')}>
            {navItems.map((item) => {
              const Icon = item.icon
              const active = navTab === item.tab
              return (
                <button
                  key={item.tab}
                  type="button"
                  aria-current={active ? 'page' : undefined}
                  onClick={() => selectTab(item.tab)}
                  className="shrink-0 inline-flex items-center gap-1.5 px-3.5 h-9 rounded-xl text-xs font-semibold border transition-colors"
                  style={
                    active
                      ? {
                          background: 'var(--sg-accent)',
                          color: 'var(--sg-accent-fg)',
                          borderColor: 'transparent',
                        }
                      : {
                          background: 'var(--sg-surface)',
                          color: 'var(--sg-text-secondary)',
                          borderColor: 'var(--sg-border)',
                        }
                  }
                >
                  <Icon size={14} />
                  {item.label}
                </button>
              )
            })}
          </nav>

          {/* Home 3-Column Status Rail */}
          {activeTab === 'home' && (
            <div className="space-y-3">
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3.5">
                {/* Core status */}
                <div className="sg-card p-4 sm:p-5 flex flex-col justify-between gap-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-2 text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
                      <Activity size={14} />
                      {t('运行状态')}
                    </span>
                  </div>
                  <div className="flex items-center gap-2.5">
                    <span className={`sg-live-dot is-${coreMeta.tone}`} />
                    <span className="text-xl font-bold tracking-tight">{coreMeta.label}</span>
                  </div>
                  <div className="text-xs flex items-center gap-2 flex-wrap" style={{ color: 'var(--sg-text-secondary)' }}>
                    <span className="font-semibold tabular-nums">
                      {state.status.live_total > 0
                        ? t('节点 {up}/{total} 在线', {
                            up: state.status.live_up,
                            total: state.status.live_total,
                          })
                        : t('还没有节点')}
                    </span>
                    {coreUptimeText && (
                      <>
                        <span style={{ color: 'var(--sg-text-muted)' }}>·</span>
                        <span style={{ color: 'var(--sg-text-muted)' }}>{coreUptimeText}</span>
                      </>
                    )}
                  </div>
                </div>

                {/* Traffic */}
                <div className="sg-card p-4 sm:p-5 flex flex-col justify-between gap-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-2 text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
                      <ArrowUpDown size={14} />
                      {t('累计流量')}
                    </span>
                    {trafficRate && (
                      <bdi
                        dir="ltr"
                        title={t('最近 15 秒的平均速度')}
                        className="px-2 py-0.5 rounded-md text-[11px] font-mono font-medium tabular-nums"
                        style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
                      >
                        ↓ {trafficRate.down}/s · ↑ {trafficRate.up}/s
                      </bdi>
                    )}
                  </div>
                  <div className="text-xl font-bold tracking-tight font-mono tabular-nums" dir="ltr">
                    {state.status.traffic_display || '0 B'}
                  </div>
                  <div className="flex items-center gap-2 text-xs font-mono tabular-nums" dir="ltr">
                    <span
                      className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md"
                      style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
                    >
                      <ArrowDown size={11} style={{ color: 'var(--sg-live)' }} />
                      {fmtBytes(state.status.traffic_down_bytes)}
                    </span>
                    <span
                      className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md"
                      style={{ background: 'var(--sg-surface-muted)', color: 'var(--sg-text-secondary)' }}
                    >
                      <ArrowUp size={11} style={{ color: 'var(--sg-text-secondary)' }} />
                      {fmtBytes(state.status.traffic_up_bytes)}
                    </span>
                  </div>
                </div>

                {/* Versions */}
                <div className="sg-card p-4 sm:p-5 flex flex-col justify-between gap-2.5 sm:col-span-2 lg:col-span-1">
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-2 text-xs font-medium" style={{ color: 'var(--sg-text-muted)' }}>
                      <Layers size={14} />
                      {t('版本')}
                    </span>
                  </div>
                  <div className="space-y-1.5">
                    {/* Per-component update shortcuts (ClashGate 1.36 status rail) */}
                    <div
                      className="flex items-center justify-between gap-2 ps-3 pe-1.5 py-1 rounded-lg text-xs"
                      style={{ background: 'var(--sg-surface-muted)' }}
                    >
                      <span style={{ color: 'var(--sg-text-muted)' }}>{t('内核')}</span>
                      <span className="flex items-center gap-1.5 min-w-0">
                        {coreHasUpdate && state.updates.core.latest && (
                          <span
                            className="px-1.5 py-0.5 rounded-md text-[10px] font-semibold truncate"
                            style={{ background: 'var(--sg-accent-soft)', color: 'var(--sg-accent)' }}
                          >
                            {t('有新版本 {v}', { v: `v${state.updates.core.latest}` })}
                          </span>
                        )}
                        <bdi dir="ltr" className="font-mono font-semibold tabular-nums">
                          {state.core_version ? `sing-box v${state.core_version}` : '—'}
                        </bdi>
                        <button
                          type="button"
                          onClick={handleUpdateCore}
                          disabled={busyKey === 'core-update' || upgrading}
                          aria-label={t('更新内核')}
                          title={t('更新内核')}
                          className="w-6 h-6 rounded-md inline-flex items-center justify-center transition-colors hover:bg-[var(--sg-surface-hover)] disabled:opacity-60"
                          style={{ color: coreHasUpdate ? 'var(--sg-accent)' : 'var(--sg-text-secondary)' }}
                        >
                          {busyKey === 'core-update' ? <Spinner size={12} /> : <RefreshCw size={12} />}
                        </button>
                      </span>
                    </div>
                    <div
                      className="flex items-center justify-between gap-2 ps-3 pe-1.5 py-1 rounded-lg text-xs"
                      style={{ background: 'var(--sg-surface-muted)' }}
                    >
                      <span style={{ color: 'var(--sg-text-muted)' }}>{t('面板')}</span>
                      <span className="flex items-center gap-1.5 min-w-0">
                        {panelHasUpdate && state.updates.panel.latest && (
                          <span
                            className="px-1.5 py-0.5 rounded-md text-[10px] font-semibold truncate"
                            style={{ background: 'var(--sg-accent-soft)', color: 'var(--sg-accent)' }}
                          >
                            {t('有新版本 {v}', { v: `v${state.updates.panel.latest}` })}
                          </span>
                        )}
                        <bdi dir="ltr" className="font-mono font-semibold tabular-nums">
                          v{state.version}
                        </bdi>
                        <button
                          type="button"
                          onClick={() => void handleCheckUpdate()}
                          disabled={busyKey === 'check-update' || upgrading}
                          aria-label={t('检查更新')}
                          title={t('检查更新')}
                          className="h-6 px-2 rounded-md inline-flex items-center gap-1 font-semibold transition-colors hover:bg-[var(--sg-surface-hover)] disabled:opacity-60"
                          style={{ color: panelHasUpdate ? 'var(--sg-accent)' : 'var(--sg-text-secondary)' }}
                        >
                          {busyKey === 'check-update' || upgrading ? <Spinner size={12} /> : <RefreshCw size={12} />}
                          <span>
                            {upgrading ? t('升级中…') : busyKey === 'check-update' ? t('检查中…') : t('检查更新')}
                          </span>
                        </button>
                      </span>
                    </div>
                  </div>
                </div>
              </div>

              {/* Certificate warning alert (shown only when expiring/missing) */}
              {certAlert && (
                <button
                  type="button"
                  onClick={() => selectTab('certs')}
                  className="w-full flex items-center justify-between gap-3 rounded-xl px-4 py-2.5 text-start text-xs font-medium border transition-opacity hover:opacity-90"
                  style={{
                    background: 'var(--sg-warn-bg)',
                    borderColor: 'var(--sg-warn-border)',
                    color: 'var(--sg-warn)',
                  }}
                >
                  <span className="flex items-center gap-2 min-w-0">
                    <Shield size={15} className="shrink-0" />
                    <span className="sg-wrap">{certAlert}</span>
                  </span>
                  <span className="shrink-0 inline-flex items-center gap-0.5 font-semibold">
                    {t('查看详情')}
                    <ChevronRight size={14} />
                  </span>
                </button>
              )}
            </div>
          )}

          {/* Pending Draft Banner (visible on any page whenever drafts exist) */}
          <AnimatePresence>
            {state.pending_count > 0 && (
              <motion.div
                initial={{ opacity: 0, y: -6 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.18 }}
                className="rounded-2xl border p-4 space-y-3 text-xs"
                style={{
                  background: 'var(--sg-warn-bg)',
                  borderColor: 'var(--sg-warn-border)',
                }}
              >
                <div className="flex items-center justify-between gap-3 flex-wrap">
                  <div className="flex items-center gap-2 font-semibold" style={{ color: 'var(--sg-warn)' }}>
                    <span className="w-2 h-2 rounded-full" style={{ background: 'var(--sg-warn)' }} />
                    <span>
                      {t('待生效变更明细')} ({state.pending_count})
                    </span>
                  </div>
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      disabled={busyKey === '/api/discard' || busyKey === '/api/apply'}
                      onClick={handleDiscard}
                      className="sg-btn-danger sg-btn-sm"
                    >
                      {busyKey === '/api/discard' ? <Spinner size={12} /> : <RotateCcw size={12} />}
                      {busyKey === '/api/discard' ? t('丢弃中…') : t('丢弃草稿')}
                    </button>
                    <button
                      type="button"
                      disabled={busyKey === '/api/apply' || busyKey === '/api/discard'}
                      onClick={handleApply}
                      className="sg-btn-primary sg-btn-sm"
                    >
                      {busyKey === '/api/apply' ? <Spinner size={12} /> : <Sparkles size={12} />}
                      {busyKey === '/api/apply' ? t('应用中…') : t('应用配置')}
                    </button>
                  </div>
                </div>
                <div className="space-y-1.5">
                  {state.pending_items.map((item, idx) => (
                    <div
                      key={`${item.op}-${item.name}-${idx}`}
                      className="px-3 py-1.5 rounded-xl font-medium border"
                      style={{
                        background: 'var(--sg-surface)',
                        borderColor: 'var(--sg-border)',
                        color: 'var(--sg-text)',
                      }}
                    >
                      {formatPendingItem(item)}
                    </div>
                  ))}
                </div>
              </motion.div>
            )}
          </AnimatePresence>

          {state.custom_active && activeTab !== 'advanced' && (
            <section className="sg-card p-4 flex flex-wrap gap-3 justify-between items-center text-sm">
              <span>{t('自定义模式已启用，默认配置已锁定。')}</span>
              <button className="sg-btn-secondary" onClick={() => selectTab('advanced')}>{t('管理自定义配置')}</button>
            </section>
          )}
          {/* Active Page */}
          <AnimatePresence mode="wait">
            <motion.div
              key={activeTab}
              initial={{ opacity: 0, y: 5 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -4 }}
              transition={{ duration: 0.16, ease: [0.16, 1, 0.3, 1] }}
            >
              {activeTab === 'home' && (
                <HomePage
                  state={state}
                  busyKey={busyKey}
                  copiedKey={copiedKey}
                  t={t}
                  onCopy={handleCopy}
                  onOpenSubQr={() =>
                    setQrModal({
                      open: true,
                      title: t('订阅二维码'),
                      caption: t('使用 sing-box 客户端扫码导入订阅'),
                      value: state.sub_url,
                    })
                  }
                  onRotateSub={handleRotateSub}
                />
              )}

              {activeTab === 'cluster' && <ClusterPage csrf={state.csrf} t={t} ingest={ingestState} />}
              {activeTab === 'advanced' && <CustomPage state={state} ingest={ingestState} t={t} tCode={tCode} />}
              {!state.custom_active && activeTab === 'routing' && <RoutingPage state={state} ingest={ingestState} t={t} />}
              {(activeTab === 'readable' || (!state.custom_active && activeTab === 'outbounds')) && (
                <ExitsPage key={activeTab} converter={activeTab === 'readable'} t={t}
                  state={state} ingest={ingestState} copy={handleCopy} copied={copiedKey === 'converted'} />
              )}
              {!state.custom_active && activeTab === 'nodes' && (
                <NodesPage
                  state={state}
                  busyKey={busyKey}
                  copiedKey={copiedKey}
                  t={t}
                  onCopy={handleCopy}
                  onWarnToast={(msg) => showToast(msg, false)}
                  onOpenAddModal={() => setAddModalOpen(true)}
                  onOpenEditModal={setEditNode}
                  onOpenNodeQr={(item) =>
                    setQrModal({
                      open: true,
                      title: t('节点二维码'),
                      caption: t('扫码导入 {name} ({proto})', { name: item.name, proto: item.kind_label }),
                      value: item.share_uri,
                    })
                  }
                  onResetInbound={handleResetInbound}
                  onDeleteInbound={handleDeleteInbound}
                />
              )}

              {!state.custom_active && activeTab === 'certs' && (
                <CertsPage
                  state={state}
                  csrf={state.csrf}
                  t={t}
                  tCode={tCode}
                  onStateUpdated={ingestState}
                  onShowToast={showToast}
                  onOpenConfirm={setConfirm}
                  onUnauthorized={() => {
                    setAuthed(false)
                    setState(null)
                    showToast(tCode('session_expired'), false)
                  }}
                />
              )}

              {activeTab === 'settings' && (
                <SettingsPage
                  state={state}
                  theme={theme}
                  lang={lang}
                  busyKey={busyKey}
                  upgrading={upgrading}
                  t={t}
                  onOpenPasswordModal={() => setPwModalOpen(true)}
                  onChangeTheme={handleChangeTheme}
                  onChangeLang={handleChangeLang}
                  onToggleAutoUpdate={handleToggleAutoUpdate}
                  onUpdateCore={handleUpdateCore}
                  onOpenAbout={() => selectTab('about')}
                  onStateChange={ingestState}
                  onNotify={(msg, ok) => showToast(msg, ok)}
                />
              )}

              {activeTab === 'about' && (
                <AboutPage state={state} lang={lang} t={t} onBack={() => selectTab('settings')} />
              )}
            </motion.div>
          </AnimatePresence>
        </main>
      </div>

      {/* Dialogs & Toast */}
      {(addModalOpen || editNode) && !state.custom_active && (
        <AddNodeModal
          key={editNode?.id ?? 'add'}
          open
          node={editNode ?? undefined}
          busy={busyKey === (editNode ? 'edit-inbound' : 'add-inbound')}
          t={t}
          onClose={() => { setAddModalOpen(false); setEditNode(null) }}
          onSubmit={(payload: AddNodePayload) =>
            editNode
              ? runMutation(`/api/inbounds/${encodeURIComponent(editNode.id)}/edit`, { ...payload }, 'edit-inbound')
              : runMutation('/api/inbounds', { ...payload }, 'add-inbound')
          }
        />
      )}

      <PasswordModal
        open={pwModalOpen}
        busy={busyKey === '/api/password'}
        t={t}
        onClose={() => setPwModalOpen(false)}
        onSubmit={(current_password, new_password, confirm_password) =>
          runMutation('/api/password', { current_password, new_password, confirm_password }, '/api/password')
        }
      />

      <QrModal
        open={qrModal.open}
        title={qrModal.title}
        caption={qrModal.caption}
        value={qrModal.value}
        closeLabel={t('关闭')}
        onClose={() => setQrModal((prev) => ({ ...prev, open: false }))}
      />

      <ConfirmDialog
        dialog={confirm}
        t={t}
        onClose={() => setConfirm((prev) => ({ ...prev, open: false, onConfirm: null }))}
      />

      <Toast
        toast={toast}
        t={t}
        onToggleDetail={() => setToast((p) => ({ ...p, detailOpen: !p.detailOpen }))}
        onClose={() => setToast((p) => ({ ...p, show: false, detailOpen: false }))}
      />
    </div>
  )
}
