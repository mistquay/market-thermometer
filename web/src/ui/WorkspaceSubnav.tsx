import { activeWorkspaceKey, breadcrumbGroup, pageHref, visibleSubpages } from '../navigationModel'
import { useNavModules } from './TopNav'

/**
 * P9-B2 / V7：一级导航下的二级导航（页面顶部胶囊，例如“策略回测 | 择时信号”）。子页列表与模块开关过滤均来自 navigationModel，
 * 只有一个可见子页的一级页不渲染。Polymarket 数据源未配置时不列 Polymarket（v4 P5，useNavModules）。
 */
export function WorkspaceSubnav({ path, modules, className = '' }: { path: string; modules: Record<string, boolean>; className?: string }) {
  const workspace = activeWorkspaceKey(path)
  const navModules = useNavModules(modules)
  const pages = workspace ? visibleSubpages(workspace, navModules) : []
  if (pages.length < 2) return null
  return (
    <nav className={`workspace-subnav ${className}`} aria-label={`${breadcrumbGroup(path)}子页面`}>
      {pages.map((page) => {
        const on = page.path === path
        return (
          <a key={page.path} href={pageHref(page.path)} className={on ? 'on' : ''} aria-current={on ? 'page' : undefined}>
            {page.label}
          </a>
        )
      })}
    </nav>
  )
}
