import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode } from 'react'
import {
  Activity,
  Blocks,
  Bot,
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
  Monitor,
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
import type { PaletteAction } from './CommandPalette'
import Login from './Login'
import { ErrorBoundary } from './ui/ErrorBoundary'
import { SpinnerBlock } from './ui/StateViews'
import { OverviewDataContext } from './overviewContext'
import type { Overview as OverviewData } from './api'
import { AlertCenter } from './PriceAlerts'
import JobStatusPill from './JobStatusPill'
import { rememberPaletteVisit } from './paletteRoutes'
import { AI_MODEL_SETTINGS_HREF } from './settingsTab'
import { useToast } from './ui/Feedback'
import { PAGE_META, activeWorkspaceKey, breadcrumbGroup, breadcrumbLabel, canonicalPath, disabledModuleOf, isPageEnabled, visibleWorkspaces, type WorkspaceKey } from './navigationModel'
import { defaultModules, withModuleDefaults } from './moduleCatalog'
import { WorkspaceSubnav } from './ui/WorkspaceSubnav'
import { ModuleDisabled } from './ModuleDisabled'
import { CriticalNewsBanner, NewsList, NewsProvider, useNews } from './newsStore'
import { pageTitle } from './pageTitle'
import { nextThemePreference, THEME_PREFERENCE_LABEL } from './themeMode'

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
const AICopilot = lazy(() => import('./AICopilot'))
// P10-C1：AI 副驾抽屉只在打开时加载。
const AIDrawer = lazy(() => import('./ui/AIDrawer'))
// P9-B4：命令面板与新手引导只在打开时加载。
const CommandPalette = lazy(() => import('./CommandPalette'))
const OnboardingModal = lazy(() => import('./OnboardingModal').then((m) => ({ default: m.OnboardingModal })))

type Auth = 'checking' | 'setup' | 'in' | 'out'

type PageDef = {
  path: string
  label: string
  group: string
  icon: ComponentType<{ className?: string }>
  wide?: boolean
  keywords?: string
  moduleKey?: string // 可选功能模块开关名（来自 navigationModel）
  el: () => ReactNode
}

// 页面渲染与图标；名称、归属工作区与模块开关统一来自 navigationModel（P9-B2 单一事实来源）。
const PAGE_VIEWS: Record<string, Omit<PageDef, 'path' | 'label' | 'group' | 'moduleKey'>> = {
  overview: { icon: Gauge, keywords: 'temperature dashboard 温度计 总览 首页', el: () => <Overview /> },
  history: { icon: Activity, keywords: 'history chart 历史', el: () => <History /> },
  signals: { icon: Radio, keywords: 'signals events 信号', el: () => <Signals /> },
  quote: { icon: CandlestickChart, wide: true, keywords: 'kline stock 股票 看盘 图表 实时', el: () => <Quote /> },
  funds: { icon: Layers, keywords: 'funds etf 基金 净值', el: () => <Funds /> },
  screener: { icon: Filter, wide: true, keywords: 'screener filter 选股 自选 估值', el: () => <Screener /> },
  backtest: { icon: FlaskConical, wide: true, keywords: 'backtest robust ablation 回测', el: () => <Backtest /> },
  'temperature-lab': { icon: FlaskConical, wide: true, keywords: 'temperature lab 参数 热力图', el: () => <TemperatureLab /> },
  ai: { icon: Bot, wide: true, keywords: 'ai copilot chat llm 副驾 对话 问答 大模型', el: () => <AICopilot /> },
  notes: { icon: NotebookPen, keywords: 'notes 笔记 复盘', el: () => <NotesPage /> },
  portfolio: { icon: PieChart, keywords: 'portfolio 组合 定投', el: () => <Portfolio /> },
  sim: { icon: Wallet, wide: true, keywords: 'paper trading 模拟盘', el: () => <Sim /> },
  calendar: { icon: CalendarDays, keywords: 'calendar event 财报 分红 解禁', el: () => <EventCalendar /> },
  crypto: { icon: Coins, wide: true, keywords: 'btc eth binance okx 比特币', el: () => <Crypto /> },
  predict: { icon: TrendingUp, wide: true, keywords: 'prediction market 预测 盘口 套利', el: () => <Predict /> },
  data: { icon: Database, keywords: 'sync metrics 数据 同步', el: () => <DataPage /> },
  quality: { icon: ShieldCheck, keywords: 'quality check 诊断 缺口', el: () => <Quality /> },
  plugins: { icon: Blocks, keywords: 'plugins store market 插件 商店 模块', el: () => <Plugins /> },
  settings: { icon: SettingsIcon, keywords: 'notify push 设置 推送 密码 代理 ai 模型 model llm key', el: () => <Settings /> },
}

const ALL_PAGES: PageDef[] = PAGE_META.map((meta) => ({
  ...PAGE_VIEWS[meta.path],
  path: meta.path,
  label: meta.label,
  group: breadcrumbGroup(meta.path),
  moduleKey: meta.moduleKey,
}))

// 一级侧栏工作区图标。
const WORKSPACE_ICON: Record<WorkspaceKey, ComponentType<{ className?: string }>> = {
  market: Gauge,
  watch: CandlestickChart,
  screener: Filter,
  strategy: FlaskConical,
  portfolio: Wallet,
  global: TrendingUp,
  system: SettingsIcon,
}

// 面包屑分组 = 页面所属工作区（与侧栏、二级子导航同源）。
const BREADCRUMB_GROUP: Record<string, string> = Object.fromEntries(PAGE_META.map((meta) => [meta.path, breadcrumbGroup(meta.path)]))

const BREADCRUMB_LABEL: Record<string, string> = Object.fromEntries(PAGE_META.map((meta) => [meta.path, breadcrumbLabel(meta.path)]))

function currentPath() {
  return canonicalPath(location.hash.replace(/^#\/?/, '').split(/[/?]/)[0])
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
  const [modules, setModules] = useState<Record<string, boolean>>(defaultModules)
  const [modulesLoaded, setModulesLoaded] = useState(false)
  const { preference, cyclePreference } = useTheme()
  const nextPreference = nextThemePreference(preference)
  const toast = useToast()

  const loadModules = useCallback(() => {
    api.uiModules().then(
      (next) => { setModules(withModuleDefaults(next)); setModulesLoaded(true) },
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
      if (detail) { setModules(withModuleDefaults(detail)); setModulesLoaded(true) }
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

  // WP-8 U14：标签页标题跟随当前页面。
  useEffect(() => { document.title = pageTitle(path, auth === 'in') }, [auth, path])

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
    () => visibleWorkspaces(modules).map((workspace) => ({ key: workspace.key, path: workspace.entry, label: workspace.label, icon: WORKSPACE_ICON[workspace.key] })),
    [modules],
  )

  const cmdItems = useMemo(
    () => ALL_PAGES.filter((p) => isPageEnabled(p.path, modules)),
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
    { key: 'sync', title: '同步今日数据（首页与自选）', search: 'sync refresh 数据同步 极速刷新首页与自选', run: () => {
      api.startSyncFast().then(job => {
        location.hash = `#/overview?sync=${job.id}`
        toast.info('正在同步今日数据')
      }, (err: Error) => toast.error(err.message))
    } },
    // WP-5 U1：AI Key / 模型配置直达，已在设置页时由 Settings 监听 hashchange 切换 tab。
    { key: 'ai-settings', title: 'AI 模型配置', search: 'ai 模型 大模型 model llm key api 密钥 副驾 投研配置 设置 settings', run: () => { location.hash = AI_MODEL_SETTINGS_HREF } },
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
    { key: 'theme', title: `主题切换为${THEME_PREFERENCE_LABEL[nextPreference]}`, search: 'theme dark light system 明暗主题 切换暗亮主题 跟随系统 深色 浅色', run: cyclePreference },
  ]

  if (auth === 'checking') {
    return <SpinnerBlock className="min-h-screen bg-[var(--bg)]" label="正在验证登录状态" />
  }
  if (auth === 'out' || auth === 'setup') return <Login needsSetup={auth === 'setup'} onDone={() => setAuth('in')} />

  const page = ALL_PAGES.find((x) => x.path === path) ?? ALL_PAGES[0]
  // V3：模块关闭时深链就地显示“未启用 → 启用”，不再静默跳回首页；模块设置读完之前先不判断，避免已启用的页面闪一下。
  const disabledModule = disabledModuleOf(page.path, modules)
  const activeNav = activeWorkspaceKey(page.path)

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
              const active = item.key === activeNav
              return (
                <a
                  key={item.key}
                  href={`#/${item.path}`}
                  onClick={inDrawer ? () => setMobileOpen(false) : undefined}
                  title={compact ? item.label : undefined}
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
            aria-label="收起侧边栏"
            aria-pressed={collapsed}
            className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--ink-2)] transition-colors hover:bg-[var(--panel-2)] hover:text-[var(--ink)]"
          >
            {collapsed ? <PanelLeftOpen className="h-4 w-4" /> : <PanelLeftClose className="h-4 w-4" />}
          </button>
          <button
            type="button"
            onClick={() => api.logout().finally(() => setAuth('out'))}
            title="退出登录"
            aria-label="退出登录"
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
            <WorkspaceSubnav path={page.path} modules={modules} className="ml-1 hidden md:inline-flex" />
          </div>

          <div className="flex items-center gap-2">
            <JobStatusPill />
            <NewsButton />
            <AIButton />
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
              onClick={cyclePreference}
              title={`主题：${THEME_PREFERENCE_LABEL[preference]}（点击切换为${THEME_PREFERENCE_LABEL[nextPreference]}）`}
              aria-label={`主题：${THEME_PREFERENCE_LABEL[preference]}，点击切换为${THEME_PREFERENCE_LABEL[nextPreference]}`}
              className="flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] text-[var(--ink-2)] transition-colors hover:border-[var(--ink-3)] hover:text-[var(--ink)]"
            >
              {preference === 'system' ? <Monitor className="h-4 w-4" /> : preference === 'dark' ? <Moon className="h-4 w-4" /> : <Sun className="h-4 w-4" />}
            </button>
          </div>
        </header>

        <main className={`mx-auto w-full flex-1 px-4 py-5 lg:px-6 lg:py-6 ${page.wide ? 'max-w-[1680px]' : 'max-w-[1320px]'}`}>
          <WorkspaceSubnav path={page.path} modules={modules} className="mb-3 md:hidden" />
          <CriticalNewsBanner />
          <ErrorBoundary resetKey={path}>
            <Suspense
              fallback={<SpinnerBlock className="min-h-[260px]" label="正在加载页面" />}
            >
              {disabledModule
                ? (modulesLoaded
                    ? <ModuleDisabled moduleKey={disabledModule} pageLabel={page.label} onEnabled={(next) => setModules(withModuleDefaults(next))} />
                    : <SpinnerBlock className="min-h-[260px]" label="正在读取功能模块设置" />)
                : page.el()}
            </Suspense>
          </ErrorBoundary>
        </main>
      </div>

      {cmdOpen && <Suspense fallback={null}><CommandPalette onClose={() => setCmdOpen(false)} items={cmdItems} actions={actions} /></Suspense>}

      {guideOpen && (
        <Suspense fallback={null}>
          <OnboardingModal
            open={guideOpen}
            onClose={() => setGuideOpen(false)}
            modules={modules}
            onModulesChange={setModules}
          />
        </Suspense>
      )}
    </div>
    </OverviewDataContext.Provider>
    </NewsProvider>
  )
}

function NewsButton() {
  const { unread, setDrawerOpen } = useNews()
  const [open, setOpen] = useState(false)
  const drawerRef = useRef<HTMLElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    const handler = () => setOpen(true)
    window.addEventListener('mt-open-news', handler)
    return () => window.removeEventListener('mt-open-news', handler)
  }, [])
  // P9-B3：抽屉打开期间不累计未读；Escape 与点击抽屉外部关闭。
  useEffect(() => {
    setDrawerOpen(open)
    if (!open) return
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') setOpen(false) }
    const onPointer = (event: PointerEvent) => {
      const target = event.target as Node | null
      if (!target || drawerRef.current?.contains(target) || buttonRef.current?.contains(target)) return
      setOpen(false)
    }
    window.addEventListener('keydown', onKey)
    document.addEventListener('pointerdown', onPointer)
    return () => {
      window.removeEventListener('keydown', onKey)
      document.removeEventListener('pointerdown', onPointer)
    }
  }, [open, setDrawerOpen])
  useEffect(() => () => setDrawerOpen(false), [setDrawerOpen])
  return <>
    <button ref={buttonRef} type="button" className="btn btn-ghost relative text-xs" aria-expanded={open} onClick={() => setOpen(value => !value)}>快讯{unread > 0 && <span className="ml-1 rounded-full bg-[var(--bad)] px-1.5 text-[10px] text-white">{unread > 99 ? '99+' : unread}</span>}</button>
    {open && <aside ref={drawerRef} aria-label="实时快讯" className="fixed right-3 top-16 z-50 flex max-h-[calc(100vh-5.5rem)] w-[min(420px,calc(100vw-1.5rem))] flex-col rounded-xl border border-[var(--line-strong)] bg-[var(--panel)] p-4 shadow-xl">
      <div className="mb-3 flex shrink-0 items-center justify-between"><strong>实时快讯</strong><button type="button" className="btn btn-ghost h-7 px-2 text-xs" onClick={() => setOpen(false)}>关闭</button></div>
      <NewsList scroll />
    </aside>}
  </>
}

// P10-C1：顶栏「AI 副驾」按钮与抽屉外壳（Escape / 点击外部关闭；抽屉内容懒加载）。
function AIButton() {
  const [open, setOpen] = useState(false)
  const drawerRef = useRef<HTMLElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') setOpen(false) }
    const onPointer = (event: PointerEvent) => {
      const target = event.target as Node | null
      if (!target || drawerRef.current?.contains(target) || buttonRef.current?.contains(target)) return
      // 确认框等挂在 body 上的浮层不算外部点击
      if (target instanceof Element && target.closest('[role="dialog"],[role="alertdialog"]')) return
      setOpen(false)
    }
    window.addEventListener('keydown', onKey)
    document.addEventListener('pointerdown', onPointer)
    return () => {
      window.removeEventListener('keydown', onKey)
      document.removeEventListener('pointerdown', onPointer)
    }
  }, [open])
  return <>
    <button ref={buttonRef} type="button" className="btn btn-ghost gap-1 text-xs" aria-expanded={open} aria-label="打开 AI 副驾" onClick={() => setOpen(value => !value)}><Bot className="h-3.5 w-3.5 text-[var(--accent)]" /><span className="hidden sm:inline">AI 副驾</span></button>
    {open && <aside ref={drawerRef} aria-label="AI 副驾" className="fixed right-3 top-16 z-50 flex max-h-[calc(100dvh-5rem)] w-[min(460px,calc(100vw-1.5rem))] flex-col overflow-y-auto overscroll-contain rounded-xl border border-[var(--line-strong)] bg-[var(--panel)] p-4 shadow-xl">
      <Suspense fallback={<SpinnerBlock className="h-24" size="sm" label="正在加载 AI 副驾" />}>
        <AIDrawer onClose={() => setOpen(false)} />
      </Suspense>
    </aside>}
  </>
}
