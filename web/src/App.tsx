import { copyText } from './lib/clipboard'
import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type FormEvent } from 'react'
import { createPortal } from 'react-dom'
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion'
import {
  Network,
  Route,
  Braces,
  Link2,
  Activity,
  Send,
  UserRound,
  ArrowUp,
  ArrowUpDown,
  Check,
  ChevronDown,
  ChevronRight,
  Eye,
  EyeOff,
  House,
  Languages,
  Layers,
  Lock,
  LogOut,
  RefreshCw,
  RotateCcw,
  Settings,
  Shield,
  Sparkles,
} from 'lucide-react'
import { ApiError, fetchSession, fetchState, fetchUpgradeStatus, postApi } from './lib/api'
import { loadSavedLang, saveLang, translate, translateCode } from './lib/i18n'
import { applyTheme, loadSavedTheme } from './lib/theme'
import type {
  ApiResult,
  ClientState,
  InboundView,
  LangCode,
  PendingItem,
  TabKey,
  ThemeMode,
  UpgradeStatus,
} from './lib/types'
import { AddNodeModal, type AddNodePayload } from './components/AddNodeModal'
import { SgButton, SgInput } from './components/AdaptiveControls'
import { ConfirmDialog, type ConfirmState } from './components/ConfirmDialog'
import { LoginSky } from './components/LoginSky'
import { LiquidBackdrop } from './components/LiquidBackdrop'
import { TaskProgress, ClusterTarget } from './components/TaskProgress'
import { Modal, TaskDialog } from './components/Modal'
import { PasswordModal } from './components/PasswordModal'
import { QrModal } from './components/QrModal'
import { Spinner } from './components/Spinner'
import { Toast, type ToastState } from './components/Toast'
import { GlassToaster, toast as glassToast } from '@/components/liquid-glass/glass-toast'
import { PanelLens } from './components/GlassPanel'
import { RecordMark } from './components/RecordMark'
import { GlassLayer } from './components/liquid-glass/glass-layer'
import { ThemeModeProvider, useLiquidTheme } from '@/lib/theme-context'
import { AboutPage } from './pages/AboutPage'
import { CertsPage } from './pages/CertsPage'
import { HomePage, type SubscriptionFormat } from './pages/HomePage'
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
  certs: '/certs',
  settings: '/settings',
  about: '/about',
}

function tabFromPath(pathname: string): TabKey {
  if (pathname === '/outbounds') return 'outbounds'
  if (pathname === '/advanced') return 'advanced'
  if (pathname === '/cluster') return 'cluster'
  if (pathname === '/routing') return 'routing'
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

function LanguageMenu({
  lang,
  onChange,
  t,
}: {
  lang: LangCode
  onChange: (next: LangCode) => void
  t: (key: string) => string
}) {
  const [open, setOpen] = useState(false)
  const liquid = useLiquidTheme()
  const rootRef = useRef<HTMLDivElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)
  const [menuStyle, setMenuStyle] = useState<CSSProperties>({})

  const positionMenu = () => {
    const rect = buttonRef.current?.getBoundingClientRect()
    if (!rect) return
    setMenuStyle({
      position: 'fixed',
      top: Math.min(rect.bottom + 6, window.innerHeight - 116),
      insetInlineEnd: Math.max(12, window.innerWidth - rect.right),
      zIndex: 120,
    })
  }

  useEffect(() => {
    if (!open) return
    const onPointerDown = (event: PointerEvent) => {
      const target = event.target as Node
      if (!rootRef.current?.contains(target) && !menuRef.current?.contains(target)) setOpen(false)
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false)
        buttonRef.current?.focus()
      }
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    window.addEventListener('resize', positionMenu)
    window.addEventListener('scroll', positionMenu, true)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
      window.removeEventListener('resize', positionMenu)
      window.removeEventListener('scroll', positionMenu, true)
    }
  }, [open])

  return (
    <div ref={rootRef} className="sg-lang">
      <button
        ref={buttonRef}
        type="button"
        data-glass-host={liquid ? '' : undefined}
        className="sg-lang-btn"
        aria-expanded={open}
        aria-haspopup="menu"
        aria-controls="sg-language-menu"
        aria-label={t('语言')}
        onClick={() => {
          if (!open) positionMenu()
          setOpen((value) => !value)
        }}
      >
        {liquid && <GlassLayer tint={0.42} />}
        <Languages size={14} />
        <span>{lang === 'zh' ? '中文' : 'English'}</span>
        <ChevronDown size={12} className="opacity-70" />
      </button>
      {open && createPortal(
        <div data-glass-host={liquid ? '' : undefined} ref={menuRef} id="sg-language-menu" className="sg-lang-menu" role="menu" style={menuStyle}>
          {liquid && <PanelLens tint={0.76} />}
          {([
            ['zh', '中文'],
            ['en', 'English'],
          ] as const).map(([code, label]) => (
            <button
              key={code}
              type="button"
              role="menuitemradio"
              aria-checked={lang === code}
              className={`sg-lang-item ${lang === code ? 'is-active' : ''}`}
              onClick={() => {
                onChange(code)
                setOpen(false)
                buttonRef.current?.focus()
              }}
            >
              <span>{label}</span>
              {lang === code && <Check size={14} />}
            </button>
          ))}
        </div>
        , document.body,
      )}
    </div>
  )
}

export function App() {
  const reduceMotion = useReducedMotion()
  const [booting, setBooting] = useState(true)
  const [authed, setAuthed] = useState(false)
  const [metaVersion, setMetaVersion] = useState('0.48')
  const [metaCoreVer, setMetaCoreVer] = useState('')
  const [state, setState] = useState<ClientState | null>(null)
  const [activeTab, setActiveTab] = useState<TabKey>(() => tabFromPath(window.location.pathname))
  const [lang, setLang] = useState<LangCode>(() => loadSavedLang('zh'))
  const [theme, setTheme] = useState<ThemeMode>(() => loadSavedTheme())
  const [busyKey, renderBusyKey] = useState('')
  const [copiedKey, setCopiedKey] = useState('')
  // A detached panel upgrade is being tracked; the page reloads when it lands.
  const [upgradeMessage, setUpgradeMessage] = useState('')
  const [loggingOut, setLoggingOut] = useState(false)
  const [upgrading, setUpgrading] = useState(false)
  const upgradingRef = useRef(false)
  const resumeCheckedRef = useRef(false)
  const unsavedGuardRef = useRef<(() => string) | null>(null)
  const activeTabRef = useRef(activeTab)
  activeTabRef.current = activeTab

  // Login form state
  const [loginUser, setLoginUser] = useState('admin')
  const [loginPass, setLoginPass] = useState('')
  const [loginShowPw, setLoginShowPw] = useState(false)
  const [loginTosOpen, setLoginTosOpen] = useState(false)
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
  const [trafficRate, setTrafficRate] = useState<{ up: string; down: string; seconds: number } | null>(null)
  const trafficSampleRef = useRef<{ up: number; down: number; at: number } | null>(null)
  const busyKeyRef = useRef('')
  const setBusyKey = useCallback((key: string) => {
    busyKeyRef.current = key
    renderBusyKey(key)
  }, [])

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
      if (document.documentElement.dataset.theme === 'liquid') {
        const options = detail && !ok ? { description: detail } : undefined
        if (ok) glassToast.success(msg, options)
        else glassToast.error(msg, options)
        return
      }
      const cleanDetail = ok ? '' : detail
      setToast({ show: true, ok, msg, detail: cleanDetail, detailOpen: false })
      armToastTimer(cleanDetail ? 12000 : 4200)
    },
    [armToastTimer]
  )

  const customServerEnabled = !!(
    state?.custom_active ||
    state?.custom_server_enabled ||
    state?.settings.custom_server_enabled
  )

  const tabLockedMessage = useCallback(
    (tab: TabKey): string => {
      if (tab === 'advanced' && !customServerEnabled) return t('请先到设置页开启自定义服务端')
      if (state?.custom_active && (tab === 'routing' || tab === 'outbounds' || tab === 'nodes' || tab === 'certs')) {
        return t('已启用自定义服务端配置，请自行修改相关配置')
      }
      return ''
    },
    [customServerEnabled, state?.custom_active, t]
  )

  const stateRevision = useRef(0)
  const ingestState = useCallback((next: ClientState) => {
    stateRevision.current++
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
            seconds: Math.round(dt),
            up: fmtBytes((up - prev.up) / dt),
            down: fmtBytes((down - prev.down) / dt),
          })
        }
      }
    }
  }, [])

  // Never carry a revealed QR, edit form or confirmation into a new session.
  useEffect(() => {
    if (authed) return
    trafficSampleRef.current = null
    setTrafficRate(null)
    setAddModalOpen(false)
    setPwModalOpen(false)
    setEditNode(null)
    setCopiedKey('')
    setQrModal({ open: false, title: '', caption: '', value: '' })
    setConfirm(prev => ({ ...prev, open: false, onConfirm: null, message: '' }))
  }, [authed])

  // Initial session bootstrap
  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const sess = await fetchSession()
        if (!alive) return
        setMetaVersion(sess.version || '0.48')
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

  const confirmLeave = useCallback((proceed: () => void, onCancel?: () => void) => {
    const message = unsavedGuardRef.current?.()
    if (!message) return false
    setConfirm({ open: true, title: t('有未保存修改'), message, onCancel,
      confirmText: t('放弃修改'), tone: 'danger', onConfirm: proceed })
    return true
  }, [t])

  // Browser back/forward navigation
  useEffect(() => {
    const onPop = () => {
      const next = tabFromPath(window.location.pathname)
      const proceed = () => {
        const locked = tabLockedMessage(next)
        const target = locked ? 'home' : next
        setActiveTab(target)
        if (locked) showToast(locked, false)
        if (window.location.pathname !== TAB_PATHS[target]) window.history.replaceState(null, '', TAB_PATHS[target])
      }
      const restoreTab = () => window.history.pushState(null, '', TAB_PATHS[activeTabRef.current])
      if (next !== activeTabRef.current && confirmLeave(proceed, restoreTab)) return
      proceed()
    }
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [confirmLeave, showToast, tabLockedMessage])

  // Update browser tab title with pending count
  useEffect(() => {
    const pending = state?.pending_count || 0
    document.title = pending > 0 ? `(${pending}) SingGate` : 'SingGate'
  }, [state?.pending_count])

  // Silent 15-second state refresh & visibility return refresh
  useEffect(() => {
    if (!authed) return
    let active = true
    let inFlight = false
    const refresh = async () => {
      if (document.hidden || busyKeyRef.current || inFlight) return
      inFlight = true
      const revision = stateRevision.current
      try {
        const fresh = await fetchState()
        if (active && revision === stateRevision.current && !busyKeyRef.current) ingestState(fresh)
      } catch (err) {
        if (active && err instanceof ApiError && err.status === 401) {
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
      active = false
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVis)
    }
  }, [authed, ingestState, showToast, tCode])

  const navigateTab = useCallback((tab: TabKey) => {
    setActiveTab(tab)
    const target = TAB_PATHS[tab]
    if (window.location.pathname !== target) window.history.pushState(null, '', target)
  }, [])

  const selectTab = useCallback((tab: TabKey) => {
    const locked = tabLockedMessage(tab)
    if (locked) {
      showToast(locked, false)
      return
    }
    if (tab !== activeTabRef.current && confirmLeave(() => navigateTab(tab))) return
    navigateTab(tab)
  }, [confirmLeave, navigateTab, showToast, tabLockedMessage])

  const registerUnsavedGuard = useCallback((guard: (() => string) | null) => {
    unsavedGuardRef.current = guard
  }, [])

  useEffect(() => {
    if (!authed || !state) return
    const locked = tabLockedMessage(activeTab)
    if (!locked) return
    if (unsavedGuardRef.current?.()) return
    setActiveTab('home')
    window.history.replaceState(null, '', '/')
    showToast(locked, false)
  }, [activeTab, authed, showToast, state, tabLockedMessage])

  const handleChangeTheme = useCallback((next: ThemeMode) => {
    setTheme(next)
    applyTheme(next)
  }, [])

  const handleChangeLang = useCallback((next: LangCode) => {
    setLang(next)
    saveLang(next)
  }, [])

  const handleCopy = useCallback(async (text: string, key: string) => {
    setCopiedKey('')
    if (!await copyText(text)) {
      showToast(t('复制失败，请检查浏览器剪贴板权限'), false)
      return
    }
    setCopiedKey(key)
    window.setTimeout(() => setCopiedKey(cur => cur === key ? '' : cur), 1600)
  }, [showToast, t])

  const runMutation = useCallback(
    async (url: string, body: Record<string, unknown>, key: string, success?: string): Promise<boolean> => {
      if (busyKeyRef.current) {
        showToast(t('上一个操作还在进行，请稍候'), false)
        return false
      }
      setBusyKey(key)
      try {
        const res = await postApi(url, body, state?.csrf)
        if (res.state) ingestState(res.state)
        const msg = res.code ? tCode(res.code, res.params) : res.ok ? t('操作成功') : t('操作失败')
        const complete = res.ok && res.code !== 'inventory_partial'
        showToast(complete ? success ?? msg : msg, complete, res.detail || '')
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

  const [nodeTask, setNodeTask] = useState<{ action: string; name: string; origin: string }>()
  const runClusterAction = useCallback((body: Record<string, unknown>, key: string, success: string) => {
    if (busyKeyRef.current) return
    // Background inventory loads pass an empty success message and stay silent.
    if (success) setNodeTask({ action: String(body.action), name: String(body.node_name || ''), origin: String(body.origin || '') })
    void runMutation('/api/cluster', body, key, success).finally(() => setNodeTask(undefined))
  }, [runMutation])

  const handleUnauthorized = useCallback(() => {
    setAuthed(false)
    setState(null)
    showToast(tCode('session_expired'), false)
  }, [showToast, tCode])

  // Copied from ClashGate useUpdates.js reloadPanelAfterUpgrade: the upgrade runs detached and restarts
  // the panel; poll /api/upgrade-status through the restart, then report and reload.
  const trackUpgrade = useCallback(
    async () => {
      if (upgradingRef.current) return
      upgradingRef.current = true
      setUpgradeMessage(t('升级中…'))
      setUpgrading(true)
      setBusyKey('upgrade')
      const sleep = (ms: number) => new Promise((r) => window.setTimeout(r, ms))
      const deadline = Date.now() + 360000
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
          if (!restartShown) {
            restartShown = true
            setUpgradeMessage(t('面板正在重启，请稍候……'))
            showToast(t('面板正在重启，请稍候……'), true)
          }
          continue
        }
        if (!d) continue
        if (d.state !== 'done') {
          setUpgradeMessage(t('升级中…'))
          if (d.stale) break
          continue
        }
        if (Number(d.rc) === 0) {
          setUpgradeMessage('')
          if (d.core_failed) {
            showToast(
              t('面板已升级到 v{v}，但 singbox 内核本次未更新成功，可稍后重新执行面板升级', { v: d.version }),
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
      setUpgradeMessage('')
      showToast(t('升级超时，正在刷新页面……'), false)
      await sleep(2500)
      window.location.reload()
    },
    [showToast, t]
  )

  const startUpgrade = useCallback(async (channel?: 'stable' | 'test') => {
    const ok = await runMutation('/api/upgrade', channel ? { channel } : {}, '/api/upgrade')
    if (ok) void trackUpgrade()
  }, [runMutation, trackUpgrade])

  function confirmChannel(channel: 'stable' | 'test') {
    setConfirm({
      open: true,
      title: channel === 'test' ? t('是否切换到测试版？') : t('是否切回正式版？'),
      message: channel === 'test'
        ? t('将立即安装 SingGate 测试版面板，服务会短暂中断，测试版本可能存在不稳定。')
        : t('将立即安装 SingGate 最新正式版面板，服务会短暂中断。'),
      confirmText: t('确认切换'),
      tone: 'warn',
      onConfirm: () => void startUpgrade(channel),
    })
  }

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

  // Page opened or refreshed during an upgrade: keep tracking it (ClashGate resumeUpgradeIfRunning).
  useEffect(() => {
    if (!authed || !state || resumeCheckedRef.current) return
    resumeCheckedRef.current = true
    if (state.updates?.upgrading) void trackUpgrade()
  }, [authed, state, trackUpgrade])

  const handleLogin = (e: FormEvent) => {
    e.preventDefault()
    if (loginBusy) return
    if (!loginUser.trim() || !loginPass) return
    setLoginError('')
    setLoginTosOpen(true)
  }

  const submitLogin = async () => {
    if (loginBusy) return
    setLoginTosOpen(false)
    setLoginBusy(true)
    setLoginError('')
    try {
      const res = await postApi('/api/login', { username: loginUser, password: loginPass })
      if (res.ok && res.state) {
        ingestState(res.state)
        setAuthed(true)
        setLoginPass('')
        setLoginShowPw(false)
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
    if (loggingOut) return
    setLoggingOut(true)
    try {
      const result = await postApi('/api/logout', {}, state?.csrf, 10000)
      if (!result.ok) {
        showToast(t('退出未确认，请重试'), false)
        return
      }
    } catch (err) {
      if (!(err instanceof ApiError && err.status === 401)) {
        showToast(t('退出未确认，请重试'), false)
        return
      }
    } finally {
      setLoggingOut(false)
    }
    setAuthed(false)
    setState(null)
    setActiveTab('home')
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
      message: t('当前没有待应用的修改。仍要重新生成服务端配置并重载内核吗？singbox 重载会短暂中断现有连接。'),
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
    if (item.op === 'reset-password') return t('~ 修改凭证「{name}」', { name: item.name })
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
    if (state.renewal_failure) return state.renewal_failure.manual && !state.renewal_failure.attempts ? t('手动续期失败') : t('HTTPS 证书自动续期失败')
    if (c.days_left !== null && c.days_left < c.warn_days) {
      if (state.settings.cert_mode === 'manual') return c.days_left === 0
        ? t('证书剩余不足 1 天，请及时更换手动证书')
        : t('证书将于 {n} 天后过期，请及时更换手动证书', { n: c.days_left })
      return c.days_left === 0 ? t('HTTPS 证书剩余不足 1 天') : t('HTTPS 证书剩余 {n} 天', { n: c.days_left })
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

  const mobileNav = useRef<HTMLElement>(null)
  useEffect(() => {
    const nav = mobileNav.current
    const active = nav?.querySelector<HTMLElement>('[aria-current="page"]')
    if (nav && active) {
      nav.scrollLeft += active.getBoundingClientRect().left - nav.getBoundingClientRect().left
        - (nav.clientWidth - active.offsetWidth) / 2
    }
  }, [activeTab, lang, booting, authed])

  const navItems: Array<{ tab: TabKey; label: string; icon: typeof House }> = [
    { tab: 'home', label: t('首页'), icon: House },
    { tab: 'nodes', label: t('节点'), icon: Layers },
    { tab: 'outbounds', label: t('服务端出站'), icon: Network },
    { tab: 'routing', label: t('服务端分流'), icon: Route },
    { tab: 'cluster', label: t('集群'), icon: Link2 },
    { tab: 'certs', label: t('HTTPS 证书'), icon: Shield },
    { tab: 'advanced', label: t('自定义服务端'), icon: Braces },
    { tab: 'settings', label: t('设置'), icon: Settings },
  ]

  if (booting) {
    if (theme === 'default') {
      return (
        <div role="status" aria-label={t('加载中…')} className="sg-boot">
          <img src="/brand/singgate.svg?record3" width="38" height="38" alt="" />
          <span>SingGate</span>
          <div aria-hidden="true" />
        </div>
      )
    }
    return (
      <div className="min-h-screen flex items-center justify-center">
        <Spinner size={22} />
      </div>
    )
  }

  const glass = theme === 'liquid'

  // Login view
  if (!authed || !state) {
    return (
      <ThemeModeProvider mode={theme}>
        <main className="sg-login">
          <LoginSky typing={loginPass.length > 0} />
          <div className="sg-login-language">
            <LanguageMenu lang={lang} onChange={handleChangeLang} t={t} />
          </div>
          <section className="sg-login-panel" aria-labelledby="login-title" data-glass-host={glass ? '' : undefined}>
            {glass && <PanelLens tint={0.68} />}
            <header>
              <RecordMark login />
              <h1 id="login-title">SingGate</h1>
              <p>{t('登录管理面板')}</p>
            </header>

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

            <form onSubmit={handleLogin} className="sg-login-form">
              <div>
                <label htmlFor="login-u">{t('管理员账号')}</label>
                <SgInput
                  id="login-u"
                  type="text"
                  value={loginUser}
                  onChange={(e) => setLoginUser(e.target.value)}
                  autoComplete="username"
                  required
                  start={<UserRound size={18} />}
                  className="w-full"
                />
              </div>

              <div>
                <label htmlFor="login-p">{t('面板密码')}</label>
                <div dir="ltr">
                  <SgInput
                    id="login-p"
                    start={<Lock size={17} />}
                    type={loginShowPw ? 'text' : 'password'}
                    value={loginPass}
                    onChange={(e) => setLoginPass(e.target.value)}
                    autoComplete="current-password"
                    placeholder={t('请输入面板密码')}
                    required
                    autoFocus
                    className="w-full"
                    end={
                      <button
                        type="button"
                        onClick={() => setLoginShowPw((v) => !v)}
                        aria-label={loginShowPw ? t('隐藏密码') : t('显示密码')}
                        className="flex size-8 items-center justify-center rounded-full"
                      >
                        {loginShowPw ? <EyeOff size={18} /> : <Eye size={18} />}
                      </button>
                    }
                  />
                </div>
              </div>

              <button type="submit" disabled={loginBusy} className="sg-login-submit" data-glass-host={glass ? '' : undefined}>
                {glass && <GlassLayer material="tinted" />}
                {loginBusy && <Spinner size={14} />}
                {loginBusy ? t('登录中…') : t('登录')}
                {!loginBusy && <Send size={18} />}
              </button>
            </form>
          </section>
          <footer dir="ltr" data-glass-host={glass ? '' : undefined}>
            {glass && <GlassLayer swell={false} tint={0.65} />}
            SingGate v{metaVersion}{metaCoreVer && <> · singbox v{metaCoreVer}</>}
          </footer>

          <Toast
            toast={toast}
            t={t}
            onToggleDetail={() => setToast((p) => ({ ...p, detailOpen: !p.detailOpen }))}
            onClose={() => setToast((p) => ({ ...p, show: false, detailOpen: false }))}
          />
          <GlassToaster side="top" align="center" offset={16} blur={3} tint={0.68} gather={false} labels={{ less: t('收起'), clear: t('清空') }} />
          <TaskDialog title={t('登录')} closeLabel={t('关闭')} message={loginBusy ? t('登录中…') : ''} />
          <Modal
            open={loginTosOpen}
            title={t('服务条款与禁止用途')}
            maxWidth="max-w-lg"
            closeLabel={t('拒绝')}
            onClose={() => setLoginTosOpen(false)}
          >
            <div className="space-y-4">
              <p className="text-sm leading-relaxed" style={{ color: 'var(--sg-text)' }}>
                {t('SingGate 仅供个人在自有服务器上用于合法的网络安全与隐私通信。以下用途一律禁止：')}
              </p>
              <ul className="list-disc pl-5 space-y-1.5 text-sm leading-relaxed" style={{ color: 'var(--sg-text-secondary)' }}>
                <li>{t('在中华人民共和国全境使用。')}</li>
                <li>{t('面向公众提供商业代理、VPN 转发、机场运营、节点转售或流量出租服务。')}</li>
                <li>{t('用于批量注册、养号、撞库、刷量、恶意爬虫或其他自动化滥用行为。')}</li>
                <li>{t('规避服务商的封禁、限流或风控措施（包括通过更换出口 IP 绕过限制）。')}</li>
                <li>{t('实施网络攻击、渗透扫描、诈骗、洗钱、传播违法信息及其他违反适用法律法规的活动。')}</li>
              </ul>
              <p className="text-xs leading-relaxed" style={{ color: 'var(--sg-text-muted)' }}>
                {t('对上述禁止用途，本项目不提供任何技术支持。将 SingGate 用于上述用途者自行承担全部法律责任，与本项目及开发者无关。点击「同意并登录」即表示您已阅读并承诺遵守以上条款。')}
              </p>
              <div className="flex justify-end gap-2.5 pt-1">
                <SgButton tone="secondary" size="sm" onClick={() => setLoginTosOpen(false)}>
                  {t('拒绝')}
                </SgButton>
                <SgButton tone="primary" size="sm" onClick={() => void submitLogin()}>
                  {t('同意并登录')}
                </SgButton>
              </div>
            </div>
          </Modal>
        </main>
      </ThemeModeProvider>
    )
  }

  const pageTitle =
    activeTab === 'about' ? t('关于') : (navItems.find((n) => n.tab === activeTab)?.label ?? t('首页'))
  // The About page is opened from Settings, so Settings stays highlighted.
  const navTab: TabKey = activeTab === 'about' ? 'settings' : activeTab
  const panelHasUpdate = !!state.updates?.panel?.has_update && !upgrading
  const subImportName = state.settings.domain || 'SingGate'
  const subImportURL = state.sub_url
    ? state.sub_import_url ||
      `sing-box://import-remote-profile?url=${encodeURIComponent(state.sub_url)}#${encodeURIComponent(subImportName)}`
    : ''
  const clashSubURL =
    state.clash_sub_url || (state.sub_url ? state.sub_url.replace(/\/singbox\.json$/, '/clash.yaml') : '')
  const clashImportURL = clashSubURL
    ? state.clash_import_url ||
      `clash://install-config?url=${encodeURIComponent(clashSubURL)}&name=${encodeURIComponent(subImportName)}`
    : ''

  return (
    <ThemeModeProvider mode={theme}>
      {theme === 'liquid' && <LiquidBackdrop />}
      <div className="sg-shell relative z-10 min-h-screen flex">
      <aside data-glass-host={glass ? '' : undefined} className="sg-side hidden lg:flex w-[232px] shrink-0 flex-col px-3.5 pt-5 pb-4">
        {glass && <PanelLens tint={0.36} />}
        <div className="sg-brand flex items-center gap-2.5 px-2 pb-1">
          <RecordMark />
          <div className="min-w-0">
            <div className="sg-wordmark text-[18px] font-bold tracking-tight leading-none">SingGate</div>
            <div className="text-[11px] mt-1 leading-snug" style={{ color: 'var(--sg-text-muted)' }}>
              {t('singbox 管理面板')}
            </div>
          </div>
        </div>

        <nav className="flex flex-col gap-1" aria-label={t('导航')}>
          {navItems.map((item) => {
            const Icon = item.icon
            const active = navTab === item.tab
            const locked = !!tabLockedMessage(item.tab)
            return (
              <button
                key={item.tab}
                type="button"
                aria-current={active ? 'page' : undefined}
                onClick={() => selectTab(item.tab)}
                className={`sg-nav ${active ? 'is-active' : ''} ${locked ? 'is-locked' : ''}`}
              >
                {theme === 'default' && active && (
                  <motion.span layoutId="nav-indicator" className="sg-nav-indicator" aria-hidden="true"
                    transition={{ duration: reduceMotion ? 0 : 0.22, ease: [0.22, 1, 0.36, 1] }} />
                )}
                {glass && active && (
                  <motion.span layoutId="current-section" className="sg-nav-lens" data-glass-host=""
                    transition={{ type: 'spring', stiffness: 400, damping: 31 }} aria-hidden="true">
                    <GlassLayer swell={false} tint={0.58} blur={0} except=".sg-shell" />
                  </motion.span>
                )}
                <Icon size={18} strokeWidth={1.8} className="shrink-0" />
                <span>{item.label}</span>
                {locked && <Lock size={12} className="ms-auto opacity-70" />}
              </button>
            )
          })}
        </nav>
      </aside>

      <div className="min-w-0 flex-1 flex flex-col">
        <header className="sg-top sticky top-0 z-30">
          <div className="sg-topbar px-4 sm:px-6 h-16 flex items-center justify-between gap-3">
            <div className="hidden lg:block min-w-0">
              <h1 className="sg-page-title truncate">{pageTitle}</h1>
            </div>
            <div className="flex items-center gap-2.5 min-w-0 lg:hidden">
              <img src="/brand/singgate.svg?record3" width="32" height="32" className="shrink-0" alt="" />
              <span className="sg-wordmark text-[18px] leading-none">SingGate</span>
            </div>

            <div className="sg-actions justify-end">
              <SgButton
                tone={state.pending_count > 0 ? 'primary' : 'secondary'}
                size="md"
                icon={busyKey === '/api/apply' ? <Spinner size={13} /> : <Sparkles size={13} />}
                disabled={state.custom_active || busyKey === '/api/apply'}
                onClick={handleApply}
              >
                {busyKey === '/api/apply' ? t('应用中…') : t('应用配置')}
                {state.pending_count > 0 && <span className="sg-count">{state.pending_count}</span>}
              </SgButton>

              <SgButton
                tone={panelHasUpdate ? 'primary' : 'secondary'}
                size="md"
                icon={
                  busyKey === 'check-update' || busyKey === 'upgrade' || upgrading ? (
                    <Spinner size={13} />
                  ) : panelHasUpdate ? (
                    <ArrowUp size={13} />
                  ) : (
                    <RefreshCw size={13} />
                  )
                }
                disabled={busyKey === 'check-update' || busyKey === 'upgrade' || upgrading}
                onClick={() => void handleCheckUpdate()}
              >
                {busyKey === 'upgrade' || upgrading
                  ? t('升级中…')
                  : busyKey === 'check-update'
                    ? t('检查中…')
                    : t('检查更新')}
              </SgButton>

              <LanguageMenu lang={lang} onChange={handleChangeLang} t={t} />

              <SgButton
                tone="quiet"
                size="md"
                icon={<LogOut size={14} />}
                onClick={() => { if (!confirmLeave(handleLogout)) void handleLogout() }}
              >
                {t('退出')}
              </SgButton>
            </div>
          </div>
        </header>

        <main className="max-w-7xl w-full mx-auto px-4 sm:px-6 py-6 sm:py-7 space-y-6 flex-1">
          <nav ref={mobileNav} className="sg-mobile-nav lg:hidden" aria-label={t('导航')}>
            {navItems.map((item) => {
              const Icon = item.icon
              const active = navTab === item.tab
              const locked = !!tabLockedMessage(item.tab)
              return (
                <button
                  key={item.tab}
                  type="button"
                  aria-current={active ? 'page' : undefined}
                  onClick={() => selectTab(item.tab)}
                  className={`sg-nav ${active ? 'is-active' : ''} ${locked ? 'is-locked' : ''}`}
                >
                  <Icon size={14} />
                  {item.label}
                  {locked && <Lock size={11} />}
                </button>
              )
            })}
          </nav>

          {!!state.backup_failures?.length && (
            <div role="alert" className="rounded-xl border px-4 py-3 text-sm sg-wrap"
              style={{ color: 'var(--sg-warn)', borderColor: 'var(--sg-warn-border)', background: 'var(--sg-warn-bg)' }}>
              {t('本地订阅备份未更新（{files}）。请检查磁盘空间和目录权限，再到节点页刷新节点。', {
                files: state.backup_failures.join(', '),
              })}
            </div>
          )}

          {/* Home 3-Column Status Rail */}
          {activeTab === 'home' && (
            <div className="space-y-3">
              <div className="sg-rail">
                {/* Core status */}
                <div data-glass-host={glass ? '' : undefined} className={`sg-rail-cell tone-${coreMeta.tone}`}>
                  {glass && <PanelLens tint={0.4} />}
                  <div className="sg-rail-head">
                    <span className="sg-rail-title">
                      <span className={`sg-rail-icon is-${coreMeta.tone}`}><Activity size={14} /></span>
                      <span className="sg-rail-label">{t('运行状态')}</span>
                    </span>
                    <span className="sg-rail-mode">{state.custom_active ? t('自定义') : t('默认模板')}</span>
                  </div>
                  <div className="sg-rail-main">
                    <span className={`sg-live-dot is-${coreMeta.tone}`} />
                    <span className="sg-rail-big">{coreMeta.label}</span>
                  </div>
                  <div className="sg-rail-sub">
                    <span className="sg-rail-sub-key">
                      {state.status.live_total > 0
                        ? t('节点 {up}/{total} 在线', {
                            up: state.status.live_up,
                            total: state.status.live_total,
                          })
                        : t('还没有节点')}
                    </span>
                    {coreUptimeText && (
                      <>
                        <span className="sg-rail-sep" aria-hidden="true" />
                        <span className="truncate">{coreUptimeText}</span>
                      </>
                    )}
                  </div>
                </div>

                {/* Traffic */}
                <div data-glass-host={glass ? '' : undefined} className="sg-rail-cell">
                  {glass && <PanelLens tint={0.4} />}
                  <div className="sg-rail-head">
                    <span className="sg-rail-title">
                      <span className="sg-rail-icon is-blue"><ArrowUpDown size={14} /></span>
                      <span className="sg-rail-label">{t('流量')}</span>
                    </span>
                    {trafficRate && (
                      <bdi
                        dir="ltr"
                        title={t('最近 {n} 秒的平均速度', { n: trafficRate.seconds })}
                        className="sg-rail-rate"
                      >
                        ↓ {trafficRate.down}/s · ↑ {trafficRate.up}/s
                      </bdi>
                    )}
                  </div>
                  <div className="sg-rail-main sg-rail-big font-mono tabular-nums" dir="ltr">
                    {state.status.traffic_display || '0 B'}
                  </div>
                  <div className="sg-rail-sub tabular-nums" dir="ltr">
                    <bdi className="sg-rail-chip"><span className="text-[var(--sg-live)]">↓</span> {fmtBytes(state.status.traffic_down_bytes)}</bdi>
                    <bdi className="sg-rail-chip"><span style={{ color: 'var(--sg-text-secondary)' }}>↑</span> {fmtBytes(state.status.traffic_up_bytes)}</bdi>
                  </div>
                </div>

                {/* Versions */}
                <div data-glass-host={glass ? '' : undefined} className="sg-rail-cell">
                  {glass && <PanelLens tint={0.4} />}
                  <div className="sg-rail-head">
                    <span className="sg-rail-title">
                      <span className="sg-rail-icon is-slate"><Layers size={14} /></span>
                      <span className="sg-rail-label">{t('版本')}</span>
                    </span>
                  </div>
                  <div className="sg-ver-stack">
                    {/* Per-component update shortcuts (ClashGate 1.36 status rail) */}
                    <div className="sg-ver-row">
                      <span className="sg-ver-k">{t('内核')}</span>
                      <span className="sg-ver-v">
                        {state.core_version ? `singbox v${state.core_version}` : '—'}
                      </span>
                      <span className="flex items-center gap-1 min-w-0" />
                    </div>
                    <div className="sg-ver-row">
                      <span className="sg-ver-k">{t('面板')}</span>
                      <span className="sg-ver-v" dir="ltr">v{state.version}</span>
                      <span className="flex items-center gap-1 min-w-0">
                        {panelHasUpdate && state.updates.panel.latest && (
                          <button
                            type="button"
                            onClick={() => void handleCheckUpdate()}
                            disabled={busyKey === 'check-update' || upgrading}
                            aria-label={t('检查更新')}
                            title={t('检查更新')}
                            className="sg-ver-up"
                            data-glass-host={glass ? '' : undefined}
                          >
                            {glass && <GlassLayer tint={0.52} />}
                            {busyKey === 'check-update' || upgrading ? <Spinner size={11} /> : <ArrowUp size={11} />}
                            <bdi dir="ltr">v{state.updates.panel.latest}</bdi>
                          </button>
                        )}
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
                  className="sg-cert-alert"
                  data-glass-host={glass ? '' : undefined}
                  style={{
                    background: 'var(--sg-warn-bg)',
                    borderColor: 'var(--sg-warn-border)',
                    color: 'var(--sg-warn)',
                  }}
                >
                  {glass && <PanelLens tint={0.76} />}
                  <span className="flex items-center gap-2 min-w-0">
                    <Shield size={15} className="shrink-0" />
                    <span className="sg-wrap">{certAlert}</span>
                  </span>
                  <span className="shrink-0 inline-flex items-center gap-0.5 font-semibold">
                    {t('查看证书')}
                    <ChevronRight size={14} />
                  </span>
                </button>
              )}
            </div>
          )}

          {/* Pending changes stay with the home status rail, matching ClashGate. */}
          <AnimatePresence>
            {activeTab === 'home' && state.pending_count > 0 && (
              <motion.div
                initial={{ opacity: 0, y: -6 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: reduceMotion ? 0 : 0.18 }}
                id="pending-reload-diff-panel"
                className="sg-pending"
                data-glass-host={glass ? '' : undefined}
              >
                {glass && <PanelLens tint={0.42} />}
                <div className="flex items-center justify-between gap-3 flex-wrap">
                  <div className="flex items-center gap-2 font-semibold">
                    <span className="w-2 h-2 rounded-full bg-amber-500" />
                    <span>
                      {t('待生效变更明细')}（{state.pending_count}）
                    </span>
                  </div>
                  <div className="flex items-center gap-2">
                    <SgButton
                      tone="secondary"
                      size="sm"
                      disabled={busyKey === '/api/discard' || busyKey === '/api/apply'}
                      onClick={handleDiscard}
                      icon={busyKey === '/api/discard' ? <Spinner size={12} /> : <RotateCcw size={12} />}
                    >
                      {busyKey === '/api/discard' ? t('丢弃中…') : t('丢弃草稿')}
                    </SgButton>
                    <SgButton
                      tone="primary"
                      size="sm"
                      disabled={busyKey === '/api/apply' || busyKey === '/api/discard'}
                      onClick={handleApply}
                      icon={busyKey === '/api/apply' ? <Spinner size={12} /> : <Sparkles size={12} />}
                    >
                      {busyKey === '/api/apply' ? t('应用中…') : t('应用配置')}
                    </SgButton>
                  </div>
                </div>
                <div className="sg-pending-list">
                  {state.pending_items.map((item, idx) => (
                    <div
                      key={`${item.op}-${item.name}-${idx}`}
                      className="sg-pending-item"
                    >
                      {formatPendingItem(item)}
                    </div>
                  ))}
                </div>
              </motion.div>
            )}
          </AnimatePresence>
          {/* Active Page */}
          <AnimatePresence mode="wait">
            <motion.div
              key={activeTab}
              initial={{ opacity: 0, y: glass ? 15 : 5 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -4 }}
              transition={{ duration: reduceMotion ? 0 : glass ? 0.32 : 0.16, ease: [0.16, 1, 0.3, 1] }}
            >
              {activeTab === 'home' && (
                <HomePage
                  state={state}
                  busyKey={busyKey}
                  copiedKey={copiedKey}
                  t={t}
                  onCopy={handleCopy}
                  onOpenSubQr={(format: SubscriptionFormat) =>
                    setQrModal({
                      open: true,
                      title: format === 'clash' ? t('Clash 订阅二维码') : t('订阅二维码'),
                      caption:
                        format === 'clash'
                          ? t('使用 Clash / Mihomo 客户端扫码导入订阅')
                          : t('使用 singbox 客户端扫码导入订阅'),
                      value: format === 'clash' ? clashImportURL : subImportURL,
                    })
                  }
                  onRotateSub={handleRotateSub}
                />
              )}

              {activeTab === 'cluster' && <ClusterPage onNotify={showToast} state={state} csrf={state.csrf} t={t} tCode={tCode} ingest={ingestState} />}
              {customServerEnabled && activeTab === 'advanced' && (
                <CustomPage registerUnsavedGuard={registerUnsavedGuard} state={state} ingest={ingestState} t={t} tCode={tCode} />
              )}
              {!state.custom_active && activeTab === 'routing' && <RoutingPage state={state} ingest={ingestState} t={t} lang={lang} registerUnsavedGuard={registerUnsavedGuard} onNotify={showToast} />}
              {!state.custom_active && activeTab === 'outbounds' && (
                <ExitsPage
                  key="outbounds"
                  t={t}
                  tCode={tCode}
                  state={state}
                  ingest={ingestState}
                  onNotify={showToast}
                  onCopy={handleCopy}
                  copiedKey={copiedKey}
                />
              )}
              {!state.custom_active && activeTab === 'nodes' && (
                <NodesPage
                  state={state}
                  busyKey={busyKey}
                  copiedKey={copiedKey}
                  t={t}
                  onClusterAction={runClusterAction}
                  onCopy={handleCopy}
                  onOpenAddModal={() => setAddModalOpen(true)}
                  onOpenEditModal={setEditNode}
                  onDeleteInbound={handleDeleteInbound}
                  onRefreshInbounds={() => void runMutation('/api/inbounds/refresh', {}, '/api/inbounds/refresh')}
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
                  busyKey={busyKey}
                  upgrading={upgrading}
                  t={t}
                  tCode={tCode}
                  onOpenPasswordModal={() => setPwModalOpen(true)}
                  onChangeTheme={handleChangeTheme}
                  onSwitchChannel={confirmChannel}
                  onToggleAutoUpdate={handleToggleAutoUpdate}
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
      <TaskDialog title={busyKey === 'check-update' ? t('检查更新') : 'SingGate'} closeLabel={t('关闭')} message={
        loggingOut ? t('正在退出登录…') : upgrading ? upgradeMessage
          : busyKey === 'check-update' ? t('正在检查更新…')
          : busyKey === '/api/upgrade' ? t('正在提交升级请求…')
          : busyKey === '/api/apply' ? t('正在应用配置…')
          : busyKey === '/api/discard' ? t('正在丢弃草稿…')
          : busyKey === '/api/reset-sub' ? t('正在更换订阅链接…')
          : busyKey === '/api/inbounds/refresh' ? t('正在刷新入站节点…')
          : busyKey.startsWith('del-') ? t('正在删除入站节点…')
          : busyKey === '/api/settings' ? t('正在保存设置…') : ''
      } />
      {nodeTask && (
        <Modal open locked title={t('集群成员节点')} closeLabel={t('关闭')} onClose={() => {}}>
          <div className="space-y-4">
            {nodeTask.name && <ClusterTarget label={nodeTask.name} address={nodeTask.origin} />}
            <TaskProgress message={nodeTask.action === 'all-inventory' ? t('正在获取成员节点列表…')
              : nodeTask.action === 'import-node' ? t('正在将节点添加到本地…') : t('正在移除本地导入的节点…')} />
          </div>
        </Modal>
      )}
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
      <GlassToaster side="top" align="end" offset={24} className="sg-workspace-toast" blur={3} tint={0.68} gather={false} labels={{ less: t('收起'), clear: t('清空') }} />
      </div>
    </ThemeModeProvider>
  )
}
