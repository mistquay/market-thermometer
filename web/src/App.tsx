import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode } from 'react'
import {
  Activity,
  Blocks,
  CalendarDays,
  CandlestickChart,
  ChevronRight,
  Coins,
  Database,
  Filter,
  FlaskConical,
  Gauge,
  Layers,
  LogOut,
  Menu,
  Moon,
  NotebookPen,
  PanelLeftClose,
  PanelLeftOpen,
  PieChart,
  Radio,
  Search,
  Settings as SettingsIcon,
  ShieldCheck,
  Sparkles,
  Sun,
  TrendingUp,
  Wallet,
  X,
} from 'lucide-react'
import { api, setUnauthorizedHandler } from './api'
import { useTheme } from './theme'
import CommandPalette, { type PaletteAction } from './CommandPalette'
import Login from './Login'
import { OnboardingModal } from './OnboardingModal'
import { ErrorBoundary } from './ui/ErrorBoundary'
import { OverviewDataContext } from './overviewContext'
import type { Overview as OverviewData } from './api'
import { AlertCenter } from './PriceAlerts'
import JobStatusPill from './JobStatusPill'
import { rememberPaletteVisit } from './paletteRoutes'
import { useToast } from './ui/Feedback'
import { HASH_ALIASES, visibleWorkspaceNavigation } from './navigationModel'
import { CriticalNewsBanner, NewsList, NewsProvider, useNews } from './newsStore'

const Overview = lazy(() => import('./Overview'))
const History = lazy(() => import('./History'))
const DataPage = lazy(() => import('./DataPage'))
const Signals = lazy(() => import('./Signals'))
const Backtest = lazy(() => import('./Backtest'))
const TemperatureLab = lazy(() => import('./TemperatureLab'))
const Funds = lazy(() => import('./Funds'))
const Settings = lazy(() => import('./Settings'))
const Quality = lazy(() => import('./Quality'))
const Plugins = lazy(() => import('./Plugins'))
const Portfolio = lazy(() => import('./Portfolio'))
const Quote = lazy(() => import('./Quote'))
const Screener = lazy(() => import('./Screener'))
const Sim = lazy(() => import('./Sim'))
const NotesPage = lazy(() => import('./NotesPage'))
const Crypto = lazy(() => import('./Crypto'))
const Predict = lazy(() => import('./Predict'))
const EventCalendar = lazy(() => import('./EventCalendar'))

type Auth = 'checking' | 'setup' | 'in' | 'out'

type PageDef = {
  path: string
  label: string
  group: string
  icon: ComponentType<{ className?: string }>
  wide?: boolean
  keywords?: string
  moduleKey?: string // 可选侧栏功能模块开关名
  parentPath?: string // 子页面归属的侧栏高亮项（不单独占据侧栏入口）
  el: () => ReactNode
}

const ALL_PAGES: PageDef[] = [
  // 核心看盘（常驻精简入口，子视图通过页内胶囊无缝切换）
  { path: 'overview', label: '今日市场', group: '核心看盘', icon: Gauge, keywords: 'temperature dashboard 温度计 总览 首页', el: () => <Overview /> },
  { path: 'history', label: '历史走势', group: '核心看盘', icon: Activity, parentPath: 'overview', keywords: 'history chart 历史', el: () => <History /> },
  { path: 'signals', label: '择时信号', group: '核心看盘', icon: Radio, parentPath: 'overview', keywords: 'signals events 信号', el: () => <Signals /> },

  { path: 'screener', label: '选股筛选', group: '核心看盘', icon: Filter, wide: true, keywords: 'screener filter 选股 自选 估值', el: () => <Screener /> },
  { path: 'quote', label: 'K线看盘', group: '核心看盘', icon: CandlestickChart, wide: true, keywords: 'kline stock 股票 看盘 图表 实时', el: () => <Quote /> },
  { path: 'funds', label: '场外基金', group: '核心看盘', icon: Layers, keywords: 'funds etf 基金 净值', el: () => <Funds /> },

  // 进阶投研（全部支持在「插件与模块」按需启用/隐藏）
  { path: 'backtest', label: '策略回测', group: '进阶投研', icon: FlaskConical, wide: true, moduleKey: 'backtest', keywords: 'backtest robust ablation 回测', el: () => <Backtest /> },
  { path: 'temperature-lab', label: '温度计实验室', group: '进阶投研', icon: FlaskConical, wide: true, moduleKey: 'backtest', keywords: 'temperature lab 参数 热力图', el: () => <TemperatureLab /> },
  { path: 'portfolio', label: '组合与定投', group: '进阶投研', icon: PieChart, moduleKey: 'portfolio', keywords: 'portfolio 组合 定投', el: () => <Portfolio /> },
  { path: 'sim', label: '模拟交易', group: '进阶投研', icon: Wallet, wide: true, moduleKey: 'sim', keywords: 'paper trading 模拟盘', el: () => <Sim /> },
  { path: 'notes', label: '研究笔记', group: '进阶投研', icon: NotebookPen, moduleKey: 'notes', keywords: 'notes 笔记 复盘', el: () => <NotesPage /> },
  { path: 'calendar', label: '事件日历', group: '进阶投研', icon: CalendarDays, moduleKey: 'portfolio', keywords: 'calendar event 财报 分红 解禁', el: () => <EventCalendar /> },

  // 全球扩展（默认关闭，安装对应插件或手动启用后才在侧栏显示）
  { path: 'crypto', label: '加密行情', group: '全球扩展', icon: Coins, wide: true, moduleKey: 'crypto', keywords: 'btc eth binance okx 比特币', el: () => <Crypto /> },
  { path: 'predict', label: 'Polymarket', group: '全球扩展', icon: TrendingUp, wide: true, moduleKey: 'predict', keywords: 'prediction market 预测 盘口 套利', el: () => <Predict /> },

  // 管理与设置
  { path: 'plugins', label: '插件与模块', group: '管理与设置', icon: Blocks, keywords: 'plugins store market 插件 商店 模块', el: () => <Plugins /> },
  { path: 'data', label: '数据同步', group: '管理与设置', icon: Database, keywords: 'sync metrics 数据 同步', el: () => <DataPage /> },
  { path: 'quality', label: '数据健康诊断', group: '管理与设置', icon: ShieldCheck, parentPath: 'data', keywords: 'quality check 诊断 缺口', el: () => <Quality /> },
  { path: 'settings', label: '系统设置', group: '管理与设置', icon: SettingsIcon, keywords: 'notify push 设置 推送 密码 代理', el: () => <Settings /> },
]

const WORKSPACE_NAV: PageDef[] = [
  { path: 'overview', label: '市场', group: '投研工作区', icon: Gauge, keywords: 'market overview history signals 市场 历史 信号', el: () => <Overview /> },
  { path: 'quote', label: '看盘', group: '投研工作区', icon: CandlestickChart, keywords: 'quote kline funds 看盘 K线 基金', el: () => <Quote /> },
  { path: 'screener', label: '选股', group: '投研工作区', icon: Filter, wide: true, keywords: 'screener 选股', el: () => <Screener /> },
  { path: 'backtest', label: '策略工作台', group: '投研工作区', icon: FlaskConical, wide: true, moduleKey: 'backtest', keywords: 'backtest strategy 策略', el: () => <Backtest /> },
  { path: 'portfolio', label: '组合与模拟盘', group: '投研工作区', icon: Wallet, wide: true, moduleKey: 'portfolio', keywords: 'portfolio sim 组合 模拟', el: () => <Portfolio /> },
  { path: 'crypto', label: '全球市场', group: '投研工作区', icon: TrendingUp, wide: true, moduleKey: 'global', keywords: 'crypto polymarket 全球', el: () => <Crypto /> },
  { path: 'data', label: '系统', group: '投研工作区', icon: SettingsIcon, keywords: 'data quality plugins settings 系统', el: () => <DataPage /> },
]

const BREADCRUMB_GROUP: Record<string, string> = {
  overview: '市场', history: '市场', signals: '市场',
  quote: '看盘', funds: '看盘', screener: '选股',
  backtest: '策略工作台', 'temperature-lab': '策略工作台', portfolio: '策略工作台', sim: '策略工作台', notes: '策略工作台',
  calendar: '策略工作台',
  crypto: '全球市场', predict: '全球市场',
  plugins: '系统', data: '系统', quality: '系统', settings: '系统',
}

const BREADCRUMB_LABEL: Record<string, string> = { quote: 'K 线' }

function currentPath() {
  const p = location.hash.replace(/^#\/?/, '').split(/[/?]/)[0]
  const canonical = HASH_ALIASES[p] ?? p
  return ALL_PAGES.some((x) => x.path === canonical) ? canonical : ALL_PAGES[0].path
}

function initialCollapsed() {
  try {
    return localStorage.getItem('mt-sidebar-collapsed') === '1'
  } catch {
    return false
  }
}

export default function App() {
  const [auth, setAuth] = useState<Auth>('checking')
  const [path, setPath] = useState(currentPath)
  const [collapsed, setCollapsed] = useState(initialCollapsed)
  const [mobileOpen, setMobileOpen] = useState(false)
  const mobileDrawer = useRef<HTMLDialogElement>(null)
  const [cmdOpen, setCmdOpen] = useState(false)
  const [newAlertOpen, setNewAlertOpen] = useState(false)
  const [guideOpen, setGuideOpen] = useState(false)
  const [overviewData, setOverviewData] = useState<OverviewData>()
  const [modules, setModules] = useState<Record<string, boolean>>({
    backtest: true,
    portfolio: true,
    sim: true,
    notes: true,
    crypto: false,
    predict: false,
    tdxUnusual: true,
    tdxTopBoard: true,
  })
  const [modulesLoaded, setModulesLoaded] = useState(false)
  const { theme, toggleTheme } = useTheme()
  const toast = useToast()

  const loadModules = useCallback(() => {
    api.uiModules().then(
      (next) => { setModules({ tdxUnusual: true, tdxTopBoard: true, ...next }); setModulesLoaded(true) },
      () => setModulesLoaded(true),
    )
  }, [])

  useEffect(() => {
    setUnauthorizedHandler(() => setAuth('out'))
    api.authStatus().then(
      (r) => setAuth(!r.initialized ? 'setup' : r.authenticated ? 'in' : 'out'),
      () =>
        api.me().then(
          () => setAuth('in'),
          () => setAuth('out'),
        ),
    )
    const onHash = () => {
      const next = currentPath()
      setPath((previous) => {
        if (previous !== next) window.scrollTo({ top: 0, behavior: 'instant' as ScrollBehavior })
        return next
      })
      setMobileOpen(false)
    }
    const onMods = (ev: Event) => {
      const detail = (ev as CustomEvent<Record<string, boolean>>).detail
      if (detail) { setModules({ tdxUnusual: true, tdxTopBoard: true, ...detail }); setModulesLoaded(true) }
      else loadModules()
    }
    window.addEventListener('hashchange', onHash)
    window.addEventListener('mt-modules-changed', onMods)
    return () => {
      window.removeEventListener('hashchange', onHash)
      window.removeEventListener('mt-modules-changed', onMods)
    }
  }, [loadModules])

  useEffect(() => {
    if (auth === 'in') loadModules()
  }, [auth, loadModules])

  // 登录后检查是否需要弹出新手 3 步引导
  useEffect(() => {
    if (auth !== 'in') return
    try {
      if (localStorage.getItem('mt-onboarded-v1') === '1') return
    } catch {
      return
    }
    if (overviewData === undefined || overviewData.last) return
    setGuideOpen(true)
  }, [auth, overviewData])

  useEffect(() => {
    if (auth !== 'in' || !modulesLoaded) return
    const selected = ALL_PAGES.find((item) => item.path === path)
    if (!selected?.moduleKey) return
    const enabled = selected.moduleKey === 'global'
      ? modules.crypto || modules.predict
      : modules[selected.moduleKey]
    if (enabled) return
    if (path === 'crypto' && modules.predict) {
      location.hash = '#/predict'
      return
    }
    location.hash = '#/overview'
    toast.info(`${selected.label}模块已关闭，已返回首页`)
  }, [auth, modules, modulesLoaded, path, toast])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setCmdOpen((v) => !v)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const toggleCollapse = () => {
    setCollapsed((v) => {
      const next = !v
      try {
        localStorage.setItem('mt-sidebar-collapsed', next ? '1' : '0')
      } catch {
        // ignore
      }
      return next
    })
  }

  const sidebarItems = useMemo(
    () => visibleWorkspaceNavigation(WORKSPACE_NAV, modules),
    [modules],
  )

  const cmdItems = useMemo(
    () => ALL_PAGES.filter((p) => !p.moduleKey || modules[p.moduleKey]),
    [modules],
  )

  useEffect(() => {
    if (auth !== 'in' || location.hash.includes('?')) return
    const visit = ALL_PAGES.find(item => item.path === path)
    if (visit) rememberPaletteVisit({ href: `#/${visit.path}`, title: visit.label, detail: visit.group })
  }, [auth, path])

  useEffect(() => {
    const dialog = mobileDrawer.current
    if (!mobileOpen || auth !== 'in' || !dialog) return
    const desktop = window.matchMedia('(min-width: 1024px)')
    const closeOnDesktop = () => { if (desktop.matches) setMobileOpen(false) }
    dialog.showModal()
    desktop.addEventListener('change', closeOnDesktop)
    return () => { dialog.close(); desktop.removeEventListener('change', closeOnDesktop) }
  }, [auth, mobileOpen])

  const actions: PaletteAction[] = [
    { key: 'sync', title: '极速刷新首页与自选', search: 'sync refresh 数据同步', run: () => {
      api.startSyncFast().then(job => {
        location.hash = `#/overview?sync=${job.id}`
        toast.info('正在刷新首页与自选')
      }, (err: Error) => toast.error(err.message))
    } },
    { key: 'alert', title: '新建盯盘告警', search: 'alert 报警 提醒 规则', run: () => setNewAlertOpen(true) },
    { key: 'brief', title: '生成今日盘后简报', search: 'brief report 研究报告 盘后', run: () => {
      toast.info('正在生成盘后简报')
      api.researchBrief(false).then(report => {
        location.hash = `#/overview?${new URLSearchParams({ tab: 'brief', date: report.date, revision: String(Date.now()) })}`
      }, (err: Error) => toast.error(err.message))
    } },
    { key: 'workspace', title: '导出投研工作区 JSON', search: 'export workspace 备份 下载', run: () => {
      const link = document.createElement('a')
      link.href = '/api/workspace/export'
      link.download = 'market-thermometer-workspace.json'
      link.click()
    } },
    { key: 'theme', title: theme === 'dark' ? '切换为浅色主题' : '切换为深色主题', search: 'theme dark light 明暗主题 切换暗亮主题', run: toggleTheme },
  ]

  if (auth === 'checking') {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg)]">
        <div className="h-6 w-6 animate-spin rounded-full border-2 border-[var(--line-strong)] border-t-[var(--accent)]" />
      </div>
    )
  }
  if (auth === 'out' || auth === 'setup') return <Login needsSetup={auth === 'setup'} onDone={() => setAuth('in')} />

  const page = ALL_PAGES.find((x) => x.path === path) ?? ALL_PAGES[0]
  const activeNavPath = ({
    history: 'overview', signals: 'overview', funds: 'quote', notes: 'backtest', sim: 'portfolio', predict: 'crypto',
    quality: 'data', plugins: 'data', settings: 'data',
  } as Record<string, string>)[path] ?? page.parentPath ?? page.path

  const renderNav = (compact: boolean, inDrawer = false) => (
    <div className="flex flex-1 flex-col gap-5 overflow-y-auto px-3 py-4">
      <div className="flex flex-col gap-1">
        {!compact && (
          <div className="px-2.5 pb-1 text-[11px] font-semibold tracking-wider text-[var(--ink-3)] uppercase">
            投研工作区
          </div>
        )}
        {sidebarItems.map((item) => {
              const Icon = item.icon
              const active = item.path === activeNavPath
              return (
                <a
                  key={item.path}
                  href={`#/${item.path}`}
                  onClick={inDrawer ? () => setMobileOpen(false) : undefined}
                  title={compact ? `${item.group} · ${item.label}` : undefined}
                  aria-current={active ? 'page' : undefined}
                  className={`group flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13.5px] font-medium no-underline transition-colors ${
                    compact ? 'justify-center px-0' : ''
                  } ${
                    active
                      ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'text-[var(--ink-2)] hover:bg-[var(--panel-2)] hover:text-[var(--ink)]'
                  }`}
                >
                  <Icon
                    className={`h-4 w-4 shrink-0 transition-colors ${
                      active ? 'text-[var(--accent)]' : 'text-[var(--ink-3)] group-hover:text-[var(--ink)]'
                    }`}
                  />
                  {!compact && <span className="truncate">{item.label}</span>}
                </a>
              )
            })}
      </div>
    </div>
  )

  return (
    <NewsProvider>
    <OverviewDataContext.Provider value={{ data: overviewData, setData: setOverviewData }}>
    <div className="flex min-h-screen bg-[var(--bg)] text-[var(--ink)]">
      {/* 桌面端左侧栏 */}
      <aside
        className={`sticky top-0 hidden h-screen shrink-0 flex-col border-r border-[var(--line)] bg-[var(--bg-subtle)] transition-[width] duration-200 lg:flex ${
          collapsed ? 'w-16' : 'w-56'
        }`}
      >
        <div className={`flex h-14 items-center border-b border-[var(--line)] ${collapsed ? 'justify-center px-2' : 'justify-between px-4'}`}>
          <a href="#/overview" className="flex items-center gap-2.5 text-[var(--ink)] no-underline">
            <span
              className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg shadow-sm"
              style={{ background: 'linear-gradient(135deg, var(--t-cold-2) 0%, var(--accent) 52%, var(--t-hot-2) 100%)' }}
              aria-hidden
            >
              <Gauge className="h-4 w-4 text-white" />
            </span>
            {!collapsed && (
              <div className="flex flex-col leading-tight">
                <span className="text-[14.5px] font-bold tracking-tight">脉图投研</span>
                <span className="text-[10px] font-medium tracking-wider text-[var(--ink-3)] uppercase">Market Terminal</span>
              </div>
            )}
          </a>
        </div>

        {renderNav(collapsed)}

        <div className={`flex items-center border-t border-[var(--line)] p-2.5 ${collapsed ? 'flex-col gap-1.5' : 'justify-between'}`}>
          <button
            type="button"
            onClick={toggleCollapse}
            title={collapsed ? '展开侧边栏' : '收起侧边栏'}
            className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--ink-2)] transition-colors hover:bg-[var(--panel-2)] hover:text-[var(--ink)]"
          >
            {collapsed ? <PanelLeftOpen className="h-4 w-4" /> : <PanelLeftClose className="h-4 w-4" />}
          </button>
          <button
            type="button"
            onClick={() => api.logout().finally(() => setAuth('out'))}
            title="退出登录"
            className={`flex h-8 items-center gap-1.5 rounded-lg text-xs font-medium text-[var(--ink-2)] transition-colors hover:bg-[var(--panel-2)] hover:text-[var(--bad)] ${
              collapsed ? 'w-8 justify-center' : 'px-2.5'
            }`}
          >
            <LogOut className="h-3.5 w-3.5" />
            {!collapsed && <span>退出</span>}
          </button>
        </div>
      </aside>

      {/* 移动端抽屉侧边栏 */}
      {mobileOpen && (
        <dialog ref={mobileDrawer} id="mobile-navigation" aria-label="站点导航" className="mobile-drawer"
          onCancel={event => { event.preventDefault(); setMobileOpen(false) }} onClick={event => {
            if (event.target === mobileDrawer.current && event.clientX > event.currentTarget.getBoundingClientRect().right) setMobileOpen(false)
          }}>
          <div className="flex h-full min-h-0 flex-col">
            <div className="flex h-14 items-center justify-between border-b border-[var(--line)] px-4">
              <div className="flex min-w-0 items-center gap-2.5">
                <span
                  className="flex h-7 w-7 items-center justify-center rounded-lg"
                  style={{ background: 'linear-gradient(135deg, var(--t-cold-2) 0%, var(--accent) 52%, var(--t-hot-2) 100%)' }}
                >
                  <Gauge className="h-4 w-4 text-white" />
                </span>
                <span className="truncate font-semibold">脉图投研</span>
              </div>
              <button
                type="button"
                autoFocus
                onClick={() => setMobileOpen(false)}
                className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--ink-2)] hover:bg-[var(--panel-2)]"
                aria-label="关闭菜单"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            {renderNav(false, true)}
            <div className="border-t border-[var(--line)] p-3">
              <button
                type="button"
                onClick={() => api.logout().finally(() => setAuth('out'))}
                className="flex w-full items-center justify-center gap-2 rounded-lg border border-[var(--line-strong)] py-2 text-xs font-medium text-[var(--ink-2)] hover:text-[var(--bad)]"
              >
                <LogOut className="h-3.5 w-3.5" />
                退出登录
              </button>
            </div>
          </div>
        </dialog>
      )}

      {/* 右侧主区域 */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex min-h-14 flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b border-[var(--line)] bg-[var(--bg)]/85 px-3 py-2 backdrop-blur-md sm:px-4 lg:px-6">
          <div className="flex min-w-0 items-center gap-2.5">
            <button
              type="button"
              onClick={() => setMobileOpen(true)}
              className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--ink-2)] hover:bg-[var(--panel-2)] hover:text-[var(--ink)] lg:hidden"
              aria-label="打开菜单"
              aria-expanded={mobileOpen}
              aria-controls={mobileOpen ? 'mobile-navigation' : undefined}
            >
              <Menu className="h-4 w-4" />
            </button>
            <div className="flex min-w-0 items-center gap-1.5 text-sm">
              <span className="hidden text-[var(--ink-3)] sm:inline">{BREADCRUMB_GROUP[page.path] ?? page.group}</span>
              <ChevronRight className="hidden h-3.5 w-3.5 text-[var(--ink-3)] sm:inline" />
              <span className="truncate font-semibold text-[var(--ink)]">{BREADCRUMB_LABEL[page.path] ?? page.label}</span>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <JobStatusPill />
            <NewsButton />
            <AlertCenter createOpen={newAlertOpen} onCreateClose={() => setNewAlertOpen(false)} />
            <button
              type="button"
              onClick={() => setGuideOpen(true)}
              title="打开新手向导与模块定制"
              className="flex h-8 items-center gap-1.5 rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] px-2.5 text-xs text-[var(--ink-2)] transition-colors hover:border-[var(--accent)] hover:text-[var(--accent)]"
            >
              <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" />
              <span className="hidden md:inline">功能定制</span>
            </button>

            <button
              type="button"
              onClick={() => setCmdOpen(true)}
              aria-label="打开投研命令面板"
              className="flex h-8 shrink-0 items-center gap-2 whitespace-nowrap rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] px-2.5 text-xs text-[var(--ink-2)] transition-colors hover:border-[var(--ink-3)] hover:text-[var(--ink)] sm:w-56 sm:justify-between"
            >
              <span className="flex items-center gap-2 whitespace-nowrap">
                <Search className="h-3.5 w-3.5 shrink-0 text-[var(--ink-3)]" />
                <span className="hidden sm:inline">搜索或执行指令…</span>
              </span>
              <kbd className="mono hidden shrink-0 rounded border border-[var(--line)] bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[10px] text-[var(--ink-3)] sm:inline">
                Ctrl K
              </kbd>
            </button>

            <button
              type="button"
              onClick={toggleTheme}
              title={theme === 'dark' ? '切换为清爽浅色' : '切换为暗色终端'}
              aria-label="切换明暗主题"
              className="flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] text-[var(--ink-2)] transition-colors hover:border-[var(--ink-3)] hover:text-[var(--ink)]"
            >
              {theme === 'dark' ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </button>
          </div>
        </header>

        <main className={`mx-auto w-full flex-1 px-4 py-5 lg:px-6 lg:py-6 ${page.wide ? 'max-w-[1680px]' : 'max-w-[1320px]'}`}>
          <CriticalNewsBanner />
          <ErrorBoundary resetKey={path}>
            <Suspense
              fallback={
                <div className="flex min-h-[260px] items-center justify-center">
                  <div className="h-6 w-6 animate-spin rounded-full border-2 border-[var(--line-strong)] border-t-[var(--accent)]" />
                </div>
              }
            >
              {page.el()}
            </Suspense>
          </ErrorBoundary>
        </main>
      </div>

      {cmdOpen && <CommandPalette onClose={() => setCmdOpen(false)} items={cmdItems} actions={actions} />}

      <OnboardingModal
        open={guideOpen}
        onClose={() => setGuideOpen(false)}
        modules={modules}
        onModulesChange={setModules}
      />
    </div>
    </OverviewDataContext.Provider>
    </NewsProvider>
  )
}

function NewsButton() {
  const { unread, markRead } = useNews(); const [open, setOpen] = useState(false)
  useEffect(() => {
    const handler = () => { setOpen(true); markRead() }
    window.addEventListener('mt-open-news', handler)
    return () => window.removeEventListener('mt-open-news', handler)
  }, [markRead])
  return <><button type="button" className="btn btn-ghost relative text-xs" onClick={() => { setOpen(value => !value); markRead() }}>快讯{unread > 0 && <span className="ml-1 rounded-full bg-[var(--bad)] px-1.5 text-[10px] text-white">{unread > 99 ? '99+' : unread}</span>}</button>{open && <aside className="fixed right-3 top-16 z-50 w-[min(420px,calc(100vw-1.5rem))] rounded-xl border border-[var(--line-strong)] bg-[var(--panel)] p-4 shadow-xl"><div className="mb-3 flex items-center justify-between"><strong>实时快讯</strong><button type="button" className="btn btn-ghost h-7 px-2 text-xs" onClick={() => setOpen(false)}>关闭</button></div><NewsList /></aside>}</>
}
