import { useEffect, useRef, useState, type ReactNode } from 'react'
import { ChevronDown, LogOut, Settings as SettingsIcon } from 'lucide-react'
import { api } from '../api'
import { activeWorkspaceKey, foldedNavItems, navModules, pageHref, topNavItems, type TopNavItem } from '../navigationModel'

/**
 * v4 P5：Polymarket 数据源配置变化（例如 P15 的页面内“一键启用”写入 polymarket.source 之后）时广播这个事件，
 * 导航会重新查一次数据源是否可用。
 */
export const PREDICT_SOURCE_EVENT = 'mt-predict-source-changed'

// 会话内缓存：顶栏、子页胶囊与命令面板共用一次 GET /api/pm（未配置时后端直接返回 configured: false）。
let predictReadyCache: boolean | undefined
let predictReadyInflight: Promise<boolean> | null = null

function loadPredictReady(): Promise<boolean> {
  predictReadyInflight ??= api.pm().then(
    // v4 P15：内置数据源可用（未启用时页面内一键启用）也算可用，Polymarket 子页不再因为没启用而从导航里消失。
    (state) => { const ready = state.configured || state.available === true; predictReadyCache = ready; return ready },
    () => false, // 查询失败不缓存，下次挂载再查；这次先按不可用处理
  ).finally(() => { predictReadyInflight = null })
  return predictReadyInflight
}

/** Polymarket 数据源是否已配置；模块关闭时不请求，返回 undefined。 */
function usePredictReady(enabled: boolean): boolean | undefined {
  const [ready, setReady] = useState(predictReadyCache)
  useEffect(() => {
    if (!enabled) return
    let alive = true
    const refresh = (force: boolean) => {
      if (force) predictReadyCache = undefined
      if (predictReadyCache !== undefined) { setReady(predictReadyCache); return }
      void loadPredictReady().then((next) => { if (alive) setReady(next) })
    }
    refresh(false)
    const onChanged = () => refresh(true)
    window.addEventListener(PREDICT_SOURCE_EVENT, onChanged)
    return () => { alive = false; window.removeEventListener(PREDICT_SOURCE_EVENT, onChanged) }
  }, [enabled])
  return enabled ? ready : undefined
}

/** 导航用的模块开关：Polymarket 数据源未配置时只在导航里隐藏 Polymarket 子页（navigationModel.navModules）。 */
export function useNavModules(modules: Record<string, boolean>): Record<string, boolean> {
  return navModules(modules, usePredictReady(modules.predict === true))
}

/** 关闭弹出菜单：Escape、点击菜单外部。 */
function useDismiss(open: boolean, close: () => void, box: React.RefObject<HTMLElement | null>) {
  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') close() }
    const onPointer = (event: PointerEvent) => { if (!box.current?.contains(event.target as Node)) close() }
    window.addEventListener('keydown', onKey)
    document.addEventListener('pointerdown', onPointer)
    return () => { window.removeEventListener('keydown', onKey); document.removeEventListener('pointerdown', onPointer) }
  }, [open, close, box])
}

function MenuLinks({ item, path, onPick }: { item: TopNavItem; path: string; onPick: () => void }) {
  return (
    <>
      {item.items.map((page) => (
        <a key={page.path} role="menuitem" href={pageHref(page.path)} onClick={onPick} aria-current={page.path === path ? 'page' : undefined}
          className={`topbar-menu-item ${page.path === path ? 'on' : ''}`}>
          {page.label}
        </a>
      ))}
    </>
  )
}

/**
 * 顶栏下拉菜单。研究 ▾：研究首页与二级入口（估值与温度计、估值与历史、温度计实验室、因子研究、多策略母组合、AI 工作台、研究笔记）；
 * 更多 ▾（窄桌面宽度）：折进来的研究、加密与预测，按一级入口分节。子页都已按模块开关过滤。
 */
function NavMenu({ label, sections, path, active }: { label: string; sections: TopNavItem[]; path: string; active: boolean }) {
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  useDismiss(open, () => setOpen(false), box)
  useEffect(() => { setOpen(false) }, [path])
  const grouped = sections.length > 1
  return (
    <div ref={box} className="relative">
      <button type="button" className={`topnav-link ${active ? 'on' : ''}`} aria-haspopup="menu" aria-expanded={open}
        aria-current={active ? 'page' : undefined} onClick={() => setOpen((value) => !value)}>
        {label}<ChevronDown className="h-3.5 w-3.5" aria-hidden />
      </button>
      {open && (
        <div role="menu" aria-label={label} className="topbar-pop left-0 w-48 p-1">
          {sections.map((section, index) => (
            <div key={section.key} role={grouped ? 'group' : undefined} aria-label={grouped ? section.label : undefined}>
              {grouped && (
                <div className={`px-2.5 pb-1 pt-1.5 text-[11px] font-medium text-[var(--ink-3)] ${index ? 'mt-1 border-t border-[var(--line)]' : ''}`} aria-hidden>
                  {section.label}
                </div>
              )}
              <MenuLinks item={section} path={path} onPick={() => setOpen(false)} />
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

/** 系统 ⚙：数据健康、插件、系统设置，以及退出登录。 */
export function SystemMenu({ path, modules, onLogout }: { path: string; modules: Record<string, boolean>; onLogout: () => void }) {
  const item = topNavItems(modules).find((nav) => nav.key === 'system')!
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  useDismiss(open, () => setOpen(false), box)
  useEffect(() => { setOpen(false) }, [path])
  const active = activeWorkspaceKey(path) === 'system'
  return (
    <div ref={box} className="relative">
      <button type="button" className={`topbar-btn w-8 justify-center px-0 ${active ? 'on' : ''}`} aria-haspopup="menu" aria-expanded={open}
        aria-label="系统：数据健康、插件、系统设置" title="系统" onClick={() => setOpen((value) => !value)}>
        <SettingsIcon className="h-4 w-4" aria-hidden />
      </button>
      {open && (
        <div role="menu" aria-label="系统" className="topbar-pop right-0 w-44 p-1">
          <MenuLinks item={item} path={path} onPick={() => setOpen(false)} />
          <div className="my-1 border-t border-[var(--line)]" role="separator" />
          <button type="button" role="menuitem" className="topbar-menu-item w-full text-left hover:text-[var(--bad)]" onClick={() => { setOpen(false); onLogout() }}>
            <LogOut className="h-3.5 w-3.5" aria-hidden />退出登录
          </button>
        </div>
      )}
    </div>
  )
}

/**
 * 顶部横排一级导航（≥1024px）：今日、自选与看盘、资讯、选股、策略与战绩、组合与模拟盘、加密与预测（模块打开时）、研究 ▾。系统在右侧图标菜单。
 * v4 P5（方案 6.1）：宽度不到 1440px 时，“加密与预测”和“研究”折进“更多 ▾”（只有一个可折叠入口时不折）；
 * 断点写在类名里（min-[1440px]:，Tailwind 只认静态类名），改阈值时两处一起改。<1024px 沿用菜单按钮（MobileNavList）。
 */
export function TopNavLinks({ path, modules }: { path: string; modules: Record<string, boolean> }) {
  const active = activeWorkspaceKey(path)
  const items = topNavItems(useNavModules(modules)).filter((item) => item.display !== 'icon')
  const folded = foldedNavItems(items)
  const foldedKeys = new Set(folded.map((item) => item.key))
  return (
    <nav className="topnav hidden lg:flex" aria-label="一级导航" data-ux-block="top-nav">
      {items.map((item) => {
        const node = item.display === 'menu'
          ? <NavMenu label={item.label} sections={[item]} path={path} active={item.key === active} />
          : (
            <a href={pageHref(item.entry)} className={`topnav-link ${item.key === active ? 'on' : ''}`} aria-current={item.key === active ? 'page' : undefined}>
              {item.label}
            </a>
          )
        return foldedKeys.has(item.key)
          ? <span key={item.key} className="hidden min-[1440px]:contents">{node}</span>
          : <span key={item.key} className="contents">{node}</span>
      })}
      {folded.length > 0 && (
        <span className="contents min-[1440px]:hidden" data-ux-block="top-nav-more">
          <NavMenu label="更多" sections={folded} path={path} active={active !== undefined && foldedKeys.has(active)} />
        </span>
      )}
    </nav>
  )
}

/** 窄屏（<1024px）菜单内容：一级入口（加密与预测只在模块打开时出现），各自的子页平铺在下面。 */
export function MobileNavList({ path, modules, onPick, footer }: { path: string; modules: Record<string, boolean>; onPick: () => void; footer?: ReactNode }) {
  const active = activeWorkspaceKey(path)
  const items = topNavItems(useNavModules(modules))
  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-y-auto px-3 py-3">
      <nav aria-label="一级导航" className="flex flex-col gap-0.5">
        {items.map((item) => (
          <div key={item.key} className="flex flex-col">
            <a href={pageHref(item.entry)} onClick={onPick} aria-current={item.key === active ? 'page' : undefined}
              className={`rounded-lg px-2.5 py-2 text-[13px] font-medium no-underline ${item.key === active ? 'bg-[var(--accent-soft)] text-[var(--accent)]' : 'text-[var(--ink)] hover:bg-[var(--panel-2)]'}`}>
              {item.label}
            </a>
            {item.items.length > 1 && (
              <div className="mb-1 ml-3 flex flex-col border-l border-[var(--line)] pl-2">
                {item.items.map((page) => (
                  <a key={page.path} href={pageHref(page.path)} onClick={onPick} aria-current={page.path === path ? 'page' : undefined}
                    className={`rounded-md px-2 py-1.5 text-sm no-underline ${page.path === path ? 'text-[var(--accent)]' : 'text-[var(--ink-2)] hover:text-[var(--ink)]'}`}>
                    {page.label}
                  </a>
                ))}
              </div>
            )}
          </div>
        ))}
      </nav>
      {footer}
    </div>
  )
}
