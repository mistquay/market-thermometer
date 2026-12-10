import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Bell, Bot, Gauge, LogOut, Menu, Monitor, Moon, Search, Sun, X } from 'lucide-react'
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
import { PAGE_META, breadcrumbGroup, disabledModuleOf, isPageEnabled, pageHref, resolveHash, topNavItems } from './navigationModel'
import { defaultModules, withModuleDefaults } from './moduleCatalog'
import { WorkspaceSubnav } from './ui/WorkspaceSubnav'
import { MobileNavList, SystemMenu, TopNavLinks } from './ui/TopNav'
import { MarketStatus } from './ui/MarketStatus'
import { DataStatusDot } from './ui/DataStatusDot'
import { ModuleDisabled } from './ModuleDisabled'
import { CriticalNewsBanner, NewsList, NewsProvider, useNews } from './newsStore'
import { pageTitle } from './pageTitle'
import { nextThemePreference, THEME_PREFERENCE_LABEL } from './themeMode'
import { spriteKey } from './topBarModel'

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
const NewsPage = lazy(() => import('./pages/news/NewsPage'))
const ResearchHome = lazy(() => import('./pages/research/ResearchHome'))
const FactorsPage = lazy(() => import('./pages/research/FactorsPage'))
const ComboPage = lazy(() => import('./pages/research/ComboPage'))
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
  wide?: boolean
  keywords?: string
  moduleKey?: string // 可选功能模块开关名（来自 navigationModel）
  el: () => ReactNode
}

// 页面渲染；名称、路由、归属一级导航与模块开关统一来自 navigationModel（单一事实来源）。
const PAGE_VIEWS: Record<string, Omit<PageDef, 'path' | 'label' | 'group' | 'moduleKey'>> = {
  overview: { keywords: 'today temperature dashboard 今日 温度计 总览 首页 市场', el: () => <Overview /> },
  quote: { wide: true, keywords: 'watch kline stock 自选 股票 看盘 图表 实时 K线', el: () => <Quote /> },
  funds: { keywords: 'funds etf 基金 净值 场外', el: () => <Funds /> },
  news: { keywords: 'news flash 资讯 快讯 公告 新闻', el: () => <NewsPage /> },
  screener: { wide: true, keywords: 'screener filter 选股 筛选 估值', el: () => <Screener /> },
  backtest: { wide: true, keywords: 'strategy backtest robust ablation 回测 策略 战绩', el: () => <Backtest /> },
  signals: { keywords: 'signals events 择时 信号 战绩', el: () => <Signals /> },
  portfolio: { keywords: 'portfolio 组合 定投', el: () => <Portfolio /> },
  sim: { wide: true, keywords: 'paper trading 模拟盘 模拟交易', el: () => <Sim /> },
  calendar: { keywords: 'calendar event 财报 分红 解禁 事件', el: () => <EventCalendar /> },
  research: { keywords: 'research home tools global 研究 首页 工具 全球市场', el: () => <ResearchHome /> },
  history: { keywords: 'research history chart valuation 研究 估值 历史', el: () => <History /> },
  'temperature-lab': { wide: true, keywords: 'research temperature lab 参数 热力图 研究', el: () => <TemperatureLab /> },
  factors: { wide: true, keywords: 'research factor ic 因子 研究 选股', el: () => <FactorsPage /> },
  combo: { wide: true, keywords: 'research combo multi strategy 多策略 母组合 组合回测 研究', el: () => <ComboPage /> },
  ai: { wide: true, keywords: 'research ai copilot chat llm 副驾 对话 问答 大模型 研究', el: () => <AICopilot /> },
  notes: { keywords: 'research notes 笔记 复盘 研究', el: () => <NotesPage /> },
  crypto: { wide: true, keywords: 'global btc eth binance okx 比特币 全球市场 加密', el: () => <Crypto /> },
  predict: { wide: true, keywords: 'global polymarket prediction market 预测 盘口 套利 全球市场', el: () => <Predict /> },
  data: { keywords: 'system sync metrics 数据 同步', el: () => <DataPage /> },
  quality: { keywords: 'system quality check 诊断 缺口 健康', el: () => <Quality /> },
  plugins: { keywords: 'system plugins store market 插件 商店 模块', el: () => <Plugins /> },
  settings: { keywords: 'system notify push modules 设置 推送 密码 代理 ai 模型 model llm key 功能定制 功能模块 模块开关 新手向导 账户', el: () => <Settings /> },
}

const ALL_PAGES: PageDef[] = PAGE_META.map((meta) => ({
  ...PAGE_VIEWS[meta.path],
  path: meta.path,
  label: meta.label,
  group: breadcrumbGroup(meta.path),
  moduleKey: meta.moduleKey,
}))

/** 当前 hash 对应的页面；旧路由与只写了一级的路由就地改写成规范路由（replaceState：不新增历史、不触发 hashchange）。 */
function syncRoute(modules: Record<string, boolean>): string {
  const route = resolveHash(location.hash)
  let canonical = route.canonical
  let page = route.page
  // #/strategy、#/portfolio 这类只写一级的地址：默认页关闭时改去该一级导航第一个启用的子页（与点顶栏一致）。
  if (route.bare && !isPageEnabled(page, modules)) {
    const nav = topNavItems(modules).find((item) => item.pages.includes(page))
    if (nav && nav.entry !== page) {
      page = nav.entry
      canonical = pageHref(page, route.query)
    }
  }
  if (canonical !== location.hash) {
    try { history.replaceState(history.state, '', canonical) } catch { /* 个别嵌入环境禁止改写历史，页面照常渲染 */ }
  }
  return page
}

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  return target.isContentEditable || target.closest('input, textarea, select, [contenteditable="true"], [role="textbox"], [role="combobox"]') !== null
}

export default function App() {
  const [auth, setAuth] = useState<Auth>('checking')
  const [modules, setModules] = useState<Record<string, boolean>>(defaultModules)
  const [modulesLoaded, setModulesLoaded] = useState(false)
  const modulesRef = useRef(modules)
  const [path, setPath] = useState(() => syncRoute(modulesRef.current))
  const [mobileOpen, setMobileOpen] = useState(false)
  const mobileDrawer = useRef<HTMLDialogElement>(null)
  const [cmdOpen, setCmdOpen] = useState(false)
  // 键盘精灵：命令面板懒加载期间继续敲的字符先攒在这里，面板挂载后一次性带进搜索框。
  const paletteSeed = useRef<string | null>(null)
  const [newAlertOpen, setNewAlertOpen] = useState(false)
  const [guideOpen, setGuideOpen] = useState(false)
  const [overviewData, setOverviewData] = useState<OverviewData>()
  const { preference, cyclePreference } = useTheme()
  const nextPreference = nextThemePreference(preference)
  const toast = useToast()

  useEffect(() => { modulesRef.current = modules }, [modules])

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
      const next = syncRoute(modulesRef.current)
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
    // 设置页“新手向导与功能定制”按钮（V7 起顶栏不再放“功能定制”）。
    const onGuide = () => setGuideOpen(true)
    window.addEventListener('hashchange', onHash)
    window.addEventListener('mt-modules-changed', onMods)
    window.addEventListener('mt-open-guide', onGuide)
    return () => {
      window.removeEventListener('hashchange', onHash)
      window.removeEventListener('mt-modules-changed', onMods)
      window.removeEventListener('mt-open-guide', onGuide)
    }
  }, [loadModules])

  useEffect(() => {
    if (auth === 'in') loadModules()
  }, [auth, loadModules])

  // 模块开关读到后重新解析一次：#/strategy 等一级地址在默认页关闭时改去第一个启用的子页。
  useEffect(() => {
    if (modulesLoaded) setPath(syncRoute(modules))
  }, [modules, modulesLoaded])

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
    if (auth !== 'in') return
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        paletteSeed.current = null
        setCmdOpen((v) => !v)
        return
      }
      // 面板还在加载：继续攒字符，避免快速敲 600519 时丢位。
      if (paletteSeed.current !== null) {
        if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
          e.preventDefault()
          paletteSeed.current += e.key
        }
        return
      }
      const key = spriteKey({
        key: e.key, ctrlKey: e.ctrlKey, metaKey: e.metaKey, altKey: e.altKey, isComposing: e.isComposing, defaultPrevented: e.defaultPrevented,
        editable: isEditableTarget(e.target) || isEditableTarget(document.activeElement),
        dialogOpen: document.querySelector('dialog[open], [role="dialog"], [role="alertdialog"], [aria-modal="true"]') !== null,
        pageOwnsLetters: document.querySelector('[data-letter-hotkeys]') !== null,
      })
      if (!key) return
      e.preventDefault()
      paletteSeed.current = key
      setCmdOpen(true)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [auth])

  const cmdItems = useMemo(
    () => ALL_PAGES.filter((p) => isPageEnabled(p.path, modules)),
    [modules],
  )

  useEffect(() => {
    if (auth !== 'in' || location.hash.includes('?')) return
    const visit = ALL_PAGES.find(item => item.path === path)
    if (visit) rememberPaletteVisit({ href: pageHref(visit.path), title: visit.label, detail: visit.group })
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

  const logout = () => { api.logout().finally(() => setAuth('out')) }
  const closePalette = useCallback(() => { paletteSeed.current = null; setCmdOpen(false) }, [])

  const actions: PaletteAction[] = [
    { key: 'sync', title: '同步今日数据（首页与自选）', search: 'sync refresh 数据同步 极速刷新首页与自选', run: () => {
      api.startSyncFast().then(job => {
        location.hash = pageHref('overview', { sync: String(job.id) })
        toast.info('正在同步今日数据')
      }, (err: Error) => toast.error(err.message))
    } },
    // WP-5 U1：AI Key / 模型配置直达，已在设置页时由 Settings 监听 hashchange 切换 tab。
    { key: 'ai-settings', title: 'AI 模型配置', search: 'ai 模型 大模型 model llm key api 密钥 副驾 投研配置 设置 settings', run: () => { location.hash = AI_MODEL_SETTINGS_HREF } },
    { key: 'alert', title: '新建盯盘告警', search: 'alert 报警 提醒 规则', run: () => setNewAlertOpen(true) },
    { key: 'brief', title: '生成今日盘后简报', search: 'brief report 研究报告 盘后', run: () => {
      toast.info('正在生成盘后简报')
      api.researchBrief(false).then(report => {
        location.hash = pageHref('overview', { tab: 'brief', date: report.date, revision: String(Date.now()) })
      }, (err: Error) => toast.error(err.message))
    } },
    { key: 'guide', title: '新手向导与功能定制', search: 'guide onboarding modules 新手 向导 功能定制 模块', run: () => setGuideOpen(true) },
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
  // 模块关闭时就地显示“未启用 → 启用”，不再静默跳回首页；模块设置读完之前先不判断，避免已启用的页面闪一下。
  // 前端默认值可能与后端不一致（以后端为准）：带模块开关的页面等模块设置读到再渲染，避免已关闭的页面先露出来。
  const waitingModules = !modulesLoaded && page.moduleKey !== undefined
  const disabledModule = modulesLoaded ? disabledModuleOf(page.path, modules) : null

  const brand = (full: boolean) => (
    <a href={pageHref('overview')} className="flex shrink-0 items-center gap-2 text-[var(--ink)] no-underline" aria-label="脉图投研 · 今日">
      <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md"
        style={{ background: 'linear-gradient(135deg, var(--t-cold-2) 0%, var(--accent) 52%, var(--t-hot-2) 100%)' }} aria-hidden>
        <Gauge className="h-3.5 w-3.5 text-white" />
      </span>
      <span className={`${full ? '' : 'hidden sm:inline'} text-[14px] font-bold tracking-tight whitespace-nowrap`}>脉图投研</span>
    </a>
  )

  return (
    <NewsProvider>
    <OverviewDataContext.Provider value={{ data: overviewData, setData: setOverviewData }}>
    <div className="flex min-h-screen flex-col bg-[var(--bg)] text-[var(--ink)]">
      <header className="topbar">
        <button
          type="button"
          onClick={() => setMobileOpen(true)}
          className="topbar-btn w-8 justify-center px-0 lg:hidden"
          aria-label="打开菜单"
          aria-expanded={mobileOpen}
          aria-controls={mobileOpen ? 'mobile-navigation' : undefined}
        >
          <Menu className="h-4 w-4" />
        </button>
        {brand(false)}
        <TopNavLinks path={page.path} modules={modules} />

        <div className="topbar-right">
          <button
            type="button"
            onClick={() => { paletteSeed.current = null; setCmdOpen(true) }}
            aria-label="搜索证券（代码、名称、拼音首字母）或执行指令"
            title="搜索代码 / 名称 / 拼音，或执行指令（Ctrl K；页面任意位置直接敲代码也可以）"
            className="topbar-search"
            data-ux-block="search"
          >
            <Search className="h-3.5 w-3.5 shrink-0 text-[var(--ink-3)]" aria-hidden />
            <span className="hidden truncate xl:inline">代码 / 名称 / 拼音</span>
            <kbd className="mono hidden shrink-0 rounded border border-[var(--line)] bg-[var(--bg-subtle)] px-1 text-[10px] text-[var(--ink-3)] xl:inline">Ctrl K</kbd>
          </button>
          <MarketStatus className="hidden md:flex" />
          <DataStatusDot />
          <NewsButton />
          <AIButton />
          <JobStatusPill />
          <AlertCenter createOpen={newAlertOpen} onCreateClose={() => setNewAlertOpen(false)} />
          <button
            type="button"
            onClick={cyclePreference}
            title={`主题：${THEME_PREFERENCE_LABEL[preference]}（点击切换为${THEME_PREFERENCE_LABEL[nextPreference]}）`}
            aria-label={`主题：${THEME_PREFERENCE_LABEL[preference]}，点击切换为${THEME_PREFERENCE_LABEL[nextPreference]}`}
            className="topbar-btn w-8 justify-center px-0"
          >
            {preference === 'system' ? <Monitor className="h-4 w-4" /> : preference === 'dark' ? <Moon className="h-4 w-4" /> : <Sun className="h-4 w-4" />}
          </button>
          <span className="hidden lg:contents"><SystemMenu path={page.path} modules={modules} onLogout={logout} /></span>
        </div>
      </header>

      {/* 窄屏（<1024px）菜单 */}
      {mobileOpen && (
        <dialog ref={mobileDrawer} id="mobile-navigation" aria-label="站点导航" className="mobile-drawer"
          onCancel={event => { event.preventDefault(); setMobileOpen(false) }} onClick={event => {
            if (event.target === mobileDrawer.current && event.clientX > event.currentTarget.getBoundingClientRect().right) setMobileOpen(false)
          }}>
          <div className="flex h-full min-h-0 flex-col">
            <div className="flex h-12 items-center justify-between border-b border-[var(--line)] px-4">
              {brand(true)}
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
            <MobileNavList path={page.path} modules={modules} onPick={() => setMobileOpen(false)} />
            <div className="border-t border-[var(--line)] p-3">
              <button
                type="button"
                onClick={logout}
                className="flex w-full items-center justify-center gap-2 rounded-lg border border-[var(--line-strong)] py-2 text-xs font-medium text-[var(--ink-2)] hover:text-[var(--bad)]"
              >
                <LogOut className="h-3.5 w-3.5" />
                退出登录
              </button>
            </div>
          </div>
        </dialog>
      )}

      <main className={`mx-auto w-full flex-1 px-4 py-4 lg:px-6 lg:py-5 ${page.wide ? 'max-w-[1680px]' : 'max-w-[1320px]'}`}>
        <WorkspaceSubnav path={page.path} modules={modules} className="mb-3" />
        <CriticalNewsBanner />
        <ErrorBoundary resetKey={path}>
          <Suspense
            fallback={<SpinnerBlock className="min-h-[260px]" label="正在加载页面" />}
          >
            {waitingModules
              ? <SpinnerBlock className="min-h-[260px]" label="正在读取功能模块设置" />
              : disabledModule
                ? <ModuleDisabled moduleKey={disabledModule} pageLabel={page.label} onEnabled={(next) => setModules(withModuleDefaults(next))} />
                : page.el()}
          </Suspense>
        </ErrorBoundary>
      </main>

      {cmdOpen && <Suspense fallback={null}><CommandPalette onClose={closePalette} items={cmdItems} actions={actions} seed={paletteSeed} /></Suspense>}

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

// V7：顶栏资讯铃铛（未读数）。点开是快讯弹层，弹层里可去资讯页；V11 换成分级通知中心。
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
    // 点资讯里的相关股票跳到看盘页后收起弹层，不再盖住落地页（V0 评审 S4）。
    const onHash = () => setOpen(false)
    window.addEventListener('keydown', onKey)
    window.addEventListener('hashchange', onHash)
    document.addEventListener('pointerdown', onPointer)
    return () => {
      window.removeEventListener('keydown', onKey)
      window.removeEventListener('hashchange', onHash)
      document.removeEventListener('pointerdown', onPointer)
    }
  }, [open, setDrawerOpen])
  useEffect(() => () => setDrawerOpen(false), [setDrawerOpen])
  const label = unread > 0 ? `资讯，${unread} 条未读` : '资讯'
  return <>
    <button ref={buttonRef} type="button" className="topbar-btn relative w-8 justify-center px-0" aria-expanded={open} aria-label={label} title={label}
      data-ux-block="news-bell" onClick={() => setOpen(value => !value)}>
      <Bell className="h-4 w-4" aria-hidden />
      {unread > 0 && <span className="topbar-badge mono">{unread > 99 ? '99+' : unread}</span>}
    </button>
    {open && <aside ref={drawerRef} aria-label="实时资讯" data-ux-block="news-panel" className="fixed right-3 top-14 z-50 flex max-h-[calc(100vh-5rem)] w-[min(420px,calc(100vw-1.5rem))] flex-col rounded-xl border border-[var(--line-strong)] bg-[var(--panel)] p-4 shadow-xl">
      <div className="mb-3 flex shrink-0 items-center justify-between gap-2">
        <strong>实时资讯</strong>
        <span className="flex items-center gap-1">
          <a className="btn btn-ghost h-7 px-2 text-xs no-underline" href={pageHref('news')} onClick={() => setOpen(false)}>资讯页 →</a>
          <button type="button" className="btn btn-ghost h-7 px-2 text-xs" onClick={() => setOpen(false)}>关闭</button>
        </span>
      </div>
      <NewsList scroll />
    </aside>}
  </>
}

// P10-C1：顶栏「问 AI」按钮与抽屉外壳（Escape / 点击外部关闭；抽屉内容懒加载）。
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
    <button ref={buttonRef} type="button" className="topbar-btn" aria-expanded={open} aria-label="问 AI：打开 AI 副驾" title="问 AI" onClick={() => setOpen(value => !value)}>
      <Bot className="h-3.5 w-3.5 text-[var(--accent)]" aria-hidden /><span className="hidden xl:inline">问 AI</span>
    </button>
    {open && <aside ref={drawerRef} aria-label="AI 副驾" className="fixed right-3 top-14 z-50 flex max-h-[calc(100dvh-4.5rem)] w-[min(460px,calc(100vw-1.5rem))] flex-col overflow-y-auto overscroll-contain rounded-xl border border-[var(--line-strong)] bg-[var(--panel)] p-4 shadow-xl">
      <Suspense fallback={<SpinnerBlock className="h-24" size="sm" label="正在加载 AI 副驾" />}>
        <AIDrawer onClose={() => setOpen(false)} />
      </Suspense>
    </aside>}
  </>
}
