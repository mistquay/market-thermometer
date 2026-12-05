import { activeWorkspaceKey, breadcrumbGroup, visibleSubpages } from '../navigationModel'

/**
 * P9-B2：多子页工作区的统一二级导航（页头胶囊）。子页列表与模块开关过滤均来自 navigationModel，
 * 只有一个可见子页的工作区不渲染。
 */
export function WorkspaceSubnav({ path, modules, className = '' }: { path: string; modules: Record<string, boolean>; className?: string }) {
  const workspace = activeWorkspaceKey(path)
  const pages = workspace ? visibleSubpages(workspace, modules) : []
  if (pages.length < 2) return null
  return (
    <nav className={`workspace-subnav ${className}`} aria-label={`${breadcrumbGroup(path)}子页面`}>
      {pages.map((page) => {
        const on = page.path === path
        return (
          <a key={page.path} href={`#/${page.path}`} className={on ? 'on' : ''} aria-current={on ? 'page' : undefined}>
            {page.label}
          </a>
        )
      })}
    </nav>
  )
}
