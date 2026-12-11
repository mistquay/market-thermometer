// 导航单一事实来源（P9-B2 起；V7 改为顶部横排一级导航与新路由，方案第 6.1 节）。
// 顶部一级导航、二级子页、面包屑、高亮、模块开关过滤、hash 解析与旧路由别名全部由 WORKSPACES + PAGE_META 推导，
// App / TopNav / WorkspaceSubnav / CommandPalette / 各页面的 hash 解析不再各自维护映射表。
// 注意：本文件需能被 node --test 直接导入（只用可擦除的类型语法，不 import 任何 TSX）。

export type WorkspaceKey = 'today' | 'watch' | 'news' | 'screener' | 'strategy' | 'portfolio' | 'research' | 'system'

export type PageMeta = {
  /** 页面键：组件、AI 上下文、模块开关都按它识别；与 hash 无关，改路由不改它。 */
  path: string
  /** 规范 hash 路由（不含 #/），例如 strategy/backtest。 */
  route: string
  label: string
  workspace: WorkspaceKey
  moduleKey?: string // 对应「系统设置 → 账户 → 功能模块」开关；未设置表示常驻
  crumb?: string // 面包屑末级的简称（缺省用 label）
  /** 只匹配路由本身，不吃后续路径段（研究首页 #/research：#/research/未知 回落首页规范地址）。 */
  exact?: boolean
}

/** primary：顶栏直接平铺；menu：顶栏下拉（研究）；icon：顶栏右侧图标菜单（系统）。 */
export type WorkspaceMeta = { key: WorkspaceKey; label: string; pages: string[]; display: 'primary' | 'menu' | 'icon' }

// 一级导航（顺序即顶栏顺序），pages 为二级子页顺序，第一个是该工作区的默认页。
export const WORKSPACES: WorkspaceMeta[] = [
  { key: 'today', label: '今日', pages: ['overview'], display: 'primary' },
  { key: 'watch', label: '自选与看盘', pages: ['quote', 'funds'], display: 'primary' },
  { key: 'news', label: '资讯', pages: ['news'], display: 'primary' },
  { key: 'screener', label: '选股', pages: ['screener'], display: 'primary' },
  { key: 'strategy', label: '策略与战绩', pages: ['signals', 'backtest'], display: 'primary' },
  { key: 'portfolio', label: '组合与模拟盘', pages: ['sim', 'portfolio', 'calendar'], display: 'primary' },
  { key: 'research', label: '研究', pages: ['research', 'valuation', 'history', 'temperature-lab', 'factors', 'combo', 'ai', 'notes', 'crypto', 'predict'], display: 'menu' },
  { key: 'system', label: '系统', pages: ['data', 'plugins', 'settings'], display: 'icon' },
]

// 全部 23 个路由页（V4 把“数据同步”与“健康诊断”合并为“数据健康”；V16 新增研究首页、因子研究、多策略母组合）。
export const PAGE_META: PageMeta[] = [
  { path: 'overview', route: 'today', label: '今日', workspace: 'today' },
  { path: 'quote', route: 'watch', label: '自选与看盘', workspace: 'watch', crumb: '看盘' },
  { path: 'funds', route: 'watch/funds', label: '场外基金', workspace: 'watch' },
  { path: 'news', route: 'news', label: '资讯', workspace: 'news' },
  { path: 'screener', route: 'screener', label: '选股', workspace: 'screener' },
  { path: 'backtest', route: 'strategy/backtest', label: '策略回测', workspace: 'strategy', moduleKey: 'backtest' },
  // V14：信号战绩总览是“策略与战绩”的第一屏，择时信号并入这一页（页面键沿用 signals，旧链接不变）。
  { path: 'signals', route: 'strategy/signals', label: '信号战绩', workspace: 'strategy' },
  // V15：组合与模拟盘合并，#/portfolio 落在持仓与模拟盘（持仓、风控额度、持仓事件、按建议调仓）；目标组合与定投移到 #/portfolio/plans。
  { path: 'sim', route: 'portfolio', label: '持仓与模拟盘', workspace: 'portfolio', moduleKey: 'sim' },
  { path: 'portfolio', route: 'portfolio/plans', label: '目标组合与定投', workspace: 'portfolio', moduleKey: 'portfolio' },
  { path: 'calendar', route: 'portfolio/calendar', label: '事件日历', workspace: 'portfolio', moduleKey: 'portfolio' },
  // V16：研究区首页（方案第 5、6 节），列出全部研究工具与默认关闭的全球市场。
  { path: 'research', route: 'research', label: '研究首页', workspace: 'research', crumb: '首页', exact: true },
  // V8：旧首页的估值雷达、市场广度、温度计四维、ETF 温度榜、算法推导与盘后简报移到这里，首页只留结论。
  { path: 'valuation', route: 'research/valuation', label: '估值与温度计', workspace: 'research' },
  { path: 'history', route: 'research/history', label: '估值与历史', workspace: 'research' },
  { path: 'temperature-lab', route: 'research/temperature-lab', label: '温度计实验室', workspace: 'research', moduleKey: 'backtest' },
  { path: 'factors', route: 'research/factors', label: '因子研究', workspace: 'research' },
  { path: 'combo', route: 'research/combo', label: '多策略母组合', workspace: 'research', moduleKey: 'backtest' },
  { path: 'ai', route: 'research/ai', label: 'AI 工作台', workspace: 'research' }, // P10-C1 常驻（未配置模型时页面内引导）
  { path: 'notes', route: 'research/notes', label: '研究笔记', workspace: 'research', moduleKey: 'notes' },
  { path: 'crypto', route: 'research/crypto', label: '加密行情', workspace: 'research', moduleKey: 'crypto' },
  { path: 'predict', route: 'research/predict', label: 'Polymarket', workspace: 'research', moduleKey: 'predict' },
  { path: 'data', route: 'system/data', label: '数据健康', workspace: 'system' },
  { path: 'plugins', route: 'system/plugins', label: '插件', workspace: 'system' },
  { path: 'settings', route: 'system/settings', label: '系统设置', workspace: 'system' },
]

/**
 * 旧路由首段 → 新路由前缀。首段之后的路径与查询串原样保留（#/quote/stock/600519 → #/watch/stock/600519，
 * #/predict/<slug> → #/research/predict/<slug>，#/quote?code=… → #/watch?code=…）。
 * watch / strategy / portfolio / screener / system 新旧同名，按新路由解析。旧 #/strategy 指回测：带回测参数（workbench、strategy）
 * 的 #/strategy?… 仍去回测页，只写 #/strategy 的去 V14 的信号战绩总览。
 */
export const LEGACY_ROUTES: Record<string, string> = {
  overview: 'today',
  market: 'today',
  quote: 'watch',
  funds: 'watch/funds',
  backtest: 'strategy/backtest',
  signals: 'strategy/signals',
  sim: 'portfolio',
  calendar: 'portfolio/calendar',
  valuation: 'research/valuation',
  history: 'research/history',
  'temperature-lab': 'research/temperature-lab',
  ai: 'research/ai',
  notes: 'research/notes',
  crypto: 'research/crypto',
  predict: 'research/predict',
  global: 'research/crypto',
  factors: 'research/factors',
  combo: 'research/combo',
  data: 'system/data',
  quality: 'system/data', // V4：健康诊断并入数据健康页（#/system/quality 也回落到 #/system/data）
  plugins: 'system/plugins',
  settings: 'system/settings',
}

/**
 * 新路由内部的子路径别名（整段替换，之后的路径与查询串保留）。
 */
export const SUB_ROUTE_ALIASES: Record<string, string> = {
  'research/global': 'research/crypto',
}

const PAGE_BY_PATH = new Map(PAGE_META.map((page) => [page.path, page]))
const WORKSPACE_BY_KEY = new Map(WORKSPACES.map((workspace) => [workspace.key, workspace]))
// 路由按段数从多到少排列，最长前缀优先（watch/funds 先于 watch）。
const ROUTES = PAGE_META.map((page) => ({ page: page.path, segments: page.route.split('/'), exact: page.exact === true }))
  .sort((a, b) => b.segments.length - a.segments.length)

export function pageMeta(path: string): PageMeta | undefined {
  return PAGE_BY_PATH.get(path)
}

export function workspaceOf(path: string): WorkspaceMeta | undefined {
  const page = PAGE_BY_PATH.get(path)
  return page ? WORKSPACE_BY_KEY.get(page.workspace) : undefined
}

/** 面包屑一级分组：页面所属工作区名称。 */
export function breadcrumbGroup(path: string): string {
  return workspaceOf(path)?.label ?? ''
}

/** 面包屑末级：页面简称。 */
export function breadcrumbLabel(path: string): string {
  const page = PAGE_BY_PATH.get(path)
  return page?.crumb ?? page?.label ?? path
}

export function isPageEnabled(path: string, modules: Record<string, boolean>): boolean {
  const page = PAGE_BY_PATH.get(path)
  if (!page) return false
  return !page.moduleKey || modules[page.moduleKey] === true
}

/** 目标页所属模块已关闭时返回该模块键（深链就地显示“未启用 → 启用”，不静默跳转）；否则返回 null。 */
export function disabledModuleOf(path: string, modules: Record<string, boolean>): string | null {
  const page = PAGE_BY_PATH.get(path)
  if (!page?.moduleKey) return null
  return modules[page.moduleKey] === true ? null : page.moduleKey
}

/** 工作区内按模块开关过滤后的二级子页（保持声明顺序）。 */
export function visibleSubpages(workspace: WorkspaceKey, modules: Record<string, boolean>): PageMeta[] {
  const meta = WORKSPACE_BY_KEY.get(workspace)
  if (!meta) return []
  return meta.pages.filter((path) => isPageEnabled(path, modules)).map((path) => PAGE_BY_PATH.get(path)!)
}

export type TopNavItem = WorkspaceMeta & {
  /** 点击一级入口去的页面：第一个启用的子页；全部关闭时指向默认页（显示“未启用 → 启用”）。 */
  entry: string
  href: string
  /** 下拉 / 图标菜单里列出的子页（已按模块过滤）。 */
  items: PageMeta[]
}

/**
 * 顶栏一级导航。今日、自选与看盘、资讯、选股、策略与战绩、组合与模拟盘、研究、系统 8 项始终显示：
 * 模块全部关闭的一级页（例如组合与模拟盘）点进去显示启用提示，而不是从导航里消失、让用户找不到。
 */
export function topNavItems(modules: Record<string, boolean>): TopNavItem[] {
  return WORKSPACES.map((workspace) => {
    const items = visibleSubpages(workspace.key, modules)
    const entry = items[0]?.path ?? workspace.pages[0]
    return { ...workspace, entry, href: pageHref(entry), items }
  })
}

/** 当前路由高亮的一级导航 key。 */
export function activeWorkspaceKey(path: string): WorkspaceKey | undefined {
  return PAGE_BY_PATH.get(path)?.workspace
}

/**
 * 从顶栏到目标页的点击次数：平铺的一级入口正好是目标页为 1；
 * 研究 / 系统菜单里的页面、或一级页里的其他子页（页头二级导航）为 2；模块关闭的页面不可达。
 */
export function clicksToReach(path: string, modules: Record<string, boolean>): number {
  const page = PAGE_BY_PATH.get(path)
  if (!page || !isPageEnabled(path, modules)) return Infinity
  const nav = topNavItems(modules).find((item) => item.key === page.workspace)
  if (!nav) return Infinity
  if (nav.display === 'primary' && nav.entry === path) return 1
  return 2
}

// ---------- hash 路由 ----------

export type ResolvedRoute = {
  /** 页面键（PageMeta.path）。 */
  page: string
  /** 页面路由之后的路径段（例如看盘的 stock/600519、Polymarket 的事件 slug），已 decodeURIComponent。 */
  rest: string[]
  /** 查询串（不含 ?）。 */
  query: string
  /** 规范 hash（#/新路由[/rest][?query]）。与当前 hash 不同时应 replaceState 成它。 */
  canonical: string
  /** 只写了一级工作区（#/strategy、#/research），按工作区默认页解析；App 会在默认页关闭时改去第一个启用的子页。 */
  bare: boolean
}

function splitHash(hash: string): { segments: string[]; query: string } {
  const body = String(hash ?? '').replace(/^#/, '').replace(/^\/+/, '')
  const mark = body.indexOf('?')
  const path = mark < 0 ? body : body.slice(0, mark)
  const query = mark < 0 ? '' : body.slice(mark + 1)
  return { segments: path.split('/').filter(Boolean), query }
}

function decodeSegment(segment: string): string {
  try {
    return decodeURIComponent(segment)
  } catch {
    return segment
  }
}

function buildHash(route: string, rest: string[], query: string): string {
  const tail = rest.length ? `/${rest.map((segment) => encodeURIComponent(segment)).join('/')}` : ''
  return `#/${route}${tail}${query ? `?${query}` : ''}`
}

/**
 * V15 之前组合工作区的地址：#/portfolio/sim（V7 的模拟盘规范地址）→ 持仓与模拟盘；
 * #/portfolio?id=N（组合详情；选股“存为组合”、研究笔记仍这样链接）→ 目标组合与定投。
 */
function portfolioCompat(segments: string[], query: string): string[] {
  if (segments[0] !== 'portfolio') return segments
  if (segments[1] === 'sim') return ['portfolio', ...segments.slice(2)]
  if (segments.length === 1 && new URLSearchParams(query).has('id')) return ['portfolio', 'plans']
  return segments
}

/**
 * 解析任意 hash（新路由、旧路由、空 hash、未知路由）为页面键与规范 hash。
 * 未知路由回落“今日”；已知工作区下的未知子路由回落该工作区默认页。
 */
export function resolveHash(hash: string): ResolvedRoute {
  const { segments: raw, query } = splitHash(hash)
  let segments = raw
  const legacy = raw.length ? LEGACY_ROUTES[raw[0]] : undefined
  if (legacy) segments = [...legacy.split('/'), ...raw.slice(1)]
  const sub = segments.length >= 2 ? SUB_ROUTE_ALIASES[`${segments[0]}/${segments[1]}`] : undefined
  if (sub) segments = [...sub.split('/'), ...segments.slice(2)]
  segments = portfolioCompat(segments, query)
  // 多策略母组合只在研究区（V14 后续）：回测页旧链接 ?workbench=combo 改去 #/research/combo。
  if (segments[0] === 'strategy' && (segments.length === 1 || segments[1] === 'backtest') && /(^|&)workbench=combo(&|$)/.test(query)) {
    return resolveHash('#/research/combo')
  }
  for (const route of ROUTES) {
    if (route.segments.length > segments.length) continue
    if (route.exact && route.segments.length !== segments.length) continue
    if (route.segments.every((segment, index) => segments[index] === segment)) {
      const rest = segments.slice(route.segments.length).map(decodeSegment)
      const page = PAGE_BY_PATH.get(route.page)!
      return { page: page.path, rest, query, canonical: buildHash(page.route, rest, query), bare: false }
    }
  }
  const workspace = segments.length ? WORKSPACE_BY_KEY.get(segments[0] as WorkspaceKey) : undefined
  const legacyBacktest = workspace?.key === 'strategy' && segments.length === 1 && /(^|&)(workbench|strategy)=/.test(query)
  const page = PAGE_BY_PATH.get(legacyBacktest ? 'backtest' : workspace ? workspace.pages[0] : 'overview')!
  return { page: page.path, rest: [], query, canonical: buildHash(page.route, [], query), bare: true }
}

/** 页面的规范链接：pageHref('backtest', 'workbench=custom') → #/strategy/backtest?workbench=custom。 */
export function pageHref(path: string, query?: string | URLSearchParams | Record<string, string>): string {
  const route = PAGE_BY_PATH.get(path)?.route ?? 'today'
  const search = query == null ? '' : typeof query === 'string' ? query.replace(/^\?/, '') : new URLSearchParams(query).toString()
  return `#/${route}${search ? `?${search}` : ''}`
}

/** hash 是否指向某个页面（新旧路由都认）。 */
export function isPageHash(hash: string, path: string): boolean {
  return resolveHash(hash).page === path
}
