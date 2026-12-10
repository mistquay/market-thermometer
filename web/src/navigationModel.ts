// P9-B2：导航单一事实来源。侧栏一级工作区、二级子页、面包屑分组、侧栏高亮与模块开关过滤
// 全部由 WORKSPACES + PAGE_META 推导，App / WorkspaceSubnav / CommandPalette 不再各自维护映射表。
// 注意：本文件需能被 node --test 直接导入（只用可擦除的类型语法，不 import 任何 TSX）。

export type NavigationEntry = { path: string; moduleKey?: string }

export type WorkspaceKey = 'market' | 'watch' | 'screener' | 'strategy' | 'portfolio' | 'global' | 'system'

export type PageMeta = {
  path: string
  label: string
  workspace: WorkspaceKey
  moduleKey?: string // 对应「插件与模块」开关；未设置表示常驻
  crumb?: string // 面包屑末级的简称（缺省用 label）
}

export type WorkspaceMeta = { key: WorkspaceKey; label: string; pages: string[] }

// 一级侧栏工作区（顺序即侧栏顺序），pages 为二级子页顺序。
export const WORKSPACES: WorkspaceMeta[] = [
  { key: 'market', label: '市场', pages: ['overview', 'history', 'signals'] },
  { key: 'watch', label: '看盘', pages: ['quote', 'funds'] },
  { key: 'screener', label: '选股', pages: ['screener'] },
  { key: 'strategy', label: '策略工作台', pages: ['backtest', 'temperature-lab', 'ai', 'notes'] },
  { key: 'portfolio', label: '组合与模拟盘', pages: ['portfolio', 'sim', 'calendar'] },
  { key: 'global', label: '全球市场', pages: ['crypto', 'predict'] },
  { key: 'system', label: '系统', pages: ['data', 'quality', 'plugins', 'settings'] },
]

// 全部 19 个路由页。
export const PAGE_META: PageMeta[] = [
  { path: 'overview', label: '今日市场', workspace: 'market' },
  { path: 'history', label: '历史走势', workspace: 'market' },
  { path: 'signals', label: '择时信号', workspace: 'market' },
  { path: 'quote', label: 'K线看盘', workspace: 'watch', crumb: 'K 线' },
  { path: 'funds', label: '场外基金', workspace: 'watch' },
  { path: 'screener', label: '选股筛选', workspace: 'screener' },
  { path: 'backtest', label: '策略回测', workspace: 'strategy', moduleKey: 'backtest' },
  { path: 'temperature-lab', label: '温度计实验室', workspace: 'strategy', moduleKey: 'backtest' },
  { path: 'ai', label: 'AI 投研副驾', workspace: 'strategy', crumb: 'AI 副驾' }, // P10-C1 常驻（未配置模型时页面内引导）
  { path: 'notes', label: '研究笔记', workspace: 'strategy', moduleKey: 'notes' },
  { path: 'portfolio', label: '组合与定投', workspace: 'portfolio', moduleKey: 'portfolio' },
  { path: 'sim', label: '模拟交易', workspace: 'portfolio', moduleKey: 'sim' },
  { path: 'calendar', label: '事件日历', workspace: 'portfolio', moduleKey: 'portfolio' },
  { path: 'crypto', label: '加密行情', workspace: 'global', moduleKey: 'crypto' },
  { path: 'predict', label: 'Polymarket', workspace: 'global', moduleKey: 'predict' },
  { path: 'data', label: '数据同步', workspace: 'system' },
  { path: 'quality', label: '健康诊断', workspace: 'system' },
  { path: 'plugins', label: '插件与模块', workspace: 'system' },
  { path: 'settings', label: '系统设置', workspace: 'system' },
]

// 旧版一级入口别名（#/market 等）映射到实际页面。
export const HASH_ALIASES: Record<string, string> = {
  market: 'overview',
  watch: 'quote',
  strategy: 'backtest',
  global: 'crypto',
  system: 'data',
}

const PAGE_BY_PATH = new Map(PAGE_META.map((page) => [page.path, page]))
const WORKSPACE_BY_KEY = new Map(WORKSPACES.map((workspace) => [workspace.key, workspace]))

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

/** 工作区内按模块开关过滤后的二级子页（保持声明顺序）。 */
export function visibleSubpages(workspace: WorkspaceKey, modules: Record<string, boolean>): PageMeta[] {
  const meta = WORKSPACE_BY_KEY.get(workspace)
  if (!meta) return []
  return meta.pages.filter((path) => isPageEnabled(path, modules)).map((path) => PAGE_BY_PATH.get(path)!)
}

/** 侧栏可见的一级工作区：至少有一个子页启用；入口指向第一个启用的子页。 */
export function visibleWorkspaces(modules: Record<string, boolean>): (WorkspaceMeta & { entry: string })[] {
  return WORKSPACES.flatMap((workspace) => {
    const pages = visibleSubpages(workspace.key, modules)
    return pages.length ? [{ ...workspace, entry: pages[0].path }] : []
  })
}

/** 当前路由在侧栏高亮的工作区 key。 */
export function activeWorkspaceKey(path: string): WorkspaceKey | undefined {
  return PAGE_BY_PATH.get(path)?.workspace
}

/** 页面因模块关闭不可用时的去处：同工作区第一个启用的子页，否则首页。 */
export function fallbackPath(path: string, modules: Record<string, boolean>): string {
  const page = PAGE_BY_PATH.get(path)
  const sibling = page ? visibleSubpages(page.workspace, modules)[0] : undefined
  return sibling?.path ?? 'overview'
}

/** V3：目标页所属模块已关闭时返回该模块键（深链就地显示“未启用 → 启用”，不再静默跳回首页）；否则返回 null。 */
export function disabledModuleOf(path: string, modules: Record<string, boolean>): string | null {
  const page = PAGE_BY_PATH.get(path)
  if (!page?.moduleKey) return null
  return modules[page.moduleKey] === true ? null : page.moduleKey
}

/** 规范化 hash 首段（含旧别名），未知路由回落首页。 */
export function canonicalPath(segment: string): string {
  const canonical = HASH_ALIASES[segment] ?? segment
  return PAGE_BY_PATH.has(canonical) ? canonical : 'overview'
}

/** 从侧栏到目标页需要的点击次数：工作区入口即目标页为 1，否则经二级子导航为 2。 */
export function clicksToReach(path: string, modules: Record<string, boolean>): number {
  const page = PAGE_BY_PATH.get(path)
  if (!page || !isPageEnabled(path, modules)) return Infinity
  const workspace = visibleWorkspaces(modules).find((item) => item.key === page.workspace)
  if (!workspace) return Infinity
  return workspace.entry === path ? 1 : 2
}

// 兼容旧接口：按 moduleKey 过滤任意导航条目（'global' 表示加密或预测任一启用）。
export function isNavigationEnabled(item: NavigationEntry, modules: Record<string, boolean>) {
  if (!item.moduleKey) return true
  if (item.moduleKey === 'global') return !!(modules.crypto || modules.predict)
  return modules[item.moduleKey] === true
}

export function visibleWorkspaceNavigation<T extends NavigationEntry>(items: T[], modules: Record<string, boolean>) {
  return items.filter((item) => isNavigationEnabled(item, modules))
}
