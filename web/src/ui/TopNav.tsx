import { useEffect, useRef, useState, type ReactNode } from 'react'
import { ChevronDown, LogOut, Settings as SettingsIcon } from 'lucide-react'
import { activeWorkspaceKey, pageHref, topNavItems, type TopNavItem } from '../navigationModel'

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

/** 研究 ▾：研究首页与二级入口（估值与历史、温度计实验室、因子研究、多策略母组合、AI 工作台、研究笔记、全球市场），已按模块开关过滤。 */
function ResearchMenu({ item, path, active }: { item: TopNavItem; path: string; active: boolean }) {
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  useDismiss(open, () => setOpen(false), box)
  useEffect(() => { setOpen(false) }, [path])
  return (
    <div ref={box} className="relative">
      <button type="button" className={`topnav-link ${active ? 'on' : ''}`} aria-haspopup="menu" aria-expanded={open}
        aria-current={active ? 'page' : undefined} onClick={() => setOpen((value) => !value)}>
        {item.label}<ChevronDown className="h-3.5 w-3.5" aria-hidden />
      </button>
      {open && (
        <div role="menu" aria-label={item.label} className="topbar-pop left-0 w-48 p-1">
          <MenuLinks item={item} path={path} onPick={() => setOpen(false)} />
        </div>
      )}
    </div>
  )
}

/** 系统 ⚙：数据同步、健康诊断、插件、系统设置，以及退出登录。 */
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
        aria-label="系统：数据同步、健康诊断、插件、系统设置" title="系统" onClick={() => setOpen((value) => !value)}>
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

/** 顶部横排一级导航（≥1024px）：今日、自选与看盘、资讯、选股、策略与战绩、组合与模拟盘、研究 ▾。系统在右侧图标菜单。 */
export function TopNavLinks({ path, modules }: { path: string; modules: Record<string, boolean> }) {
  const active = activeWorkspaceKey(path)
  return (
    <nav className="topnav hidden lg:flex" aria-label="一级导航">
      {topNavItems(modules).filter((item) => item.display !== 'icon').map((item) => item.display === 'menu'
        ? <ResearchMenu key={item.key} item={item} path={path} active={item.key === active} />
        : (
          <a key={item.key} href={pageHref(item.entry)} className={`topnav-link ${item.key === active ? 'on' : ''}`} aria-current={item.key === active ? 'page' : undefined}>
            {item.label}
          </a>
        ))}
    </nav>
  )
}

/** 窄屏（<1024px）菜单内容：8 个一级入口，各自的子页平铺在下面。 */
export function MobileNavList({ path, modules, onPick, footer }: { path: string; modules: Record<string, boolean>; onPick: () => void; footer?: ReactNode }) {
  const active = activeWorkspaceKey(path)
  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-y-auto px-3 py-3">
      <nav aria-label="一级导航" className="flex flex-col gap-0.5">
        {topNavItems(modules).map((item) => (
          <div key={item.key} className="flex flex-col">
            <a href={pageHref(item.entry)} onClick={onPick} aria-current={item.key === active ? 'page' : undefined}
              className={`rounded-lg px-2.5 py-2 text-[13.5px] font-medium no-underline ${item.key === active ? 'bg-[var(--accent-soft)] text-[var(--accent)]' : 'text-[var(--ink)] hover:bg-[var(--panel-2)]'}`}>
              {item.label}
            </a>
            {item.items.length > 1 && (
              <div className="mb-1 ml-3 flex flex-col border-l border-[var(--line)] pl-2">
                {item.items.map((page) => (
                  <a key={page.path} href={pageHref(page.path)} onClick={onPick} aria-current={page.path === path ? 'page' : undefined}
                    className={`rounded-md px-2 py-1.5 text-[12.5px] no-underline ${page.path === path ? 'text-[var(--accent)]' : 'text-[var(--ink-2)] hover:text-[var(--ink)]'}`}>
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
