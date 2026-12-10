import type { ReactNode } from 'react'
import { EmptyState, ErrorState, LoadingState, type EmptyStateProps } from './StateViews'
import { cx, panelStatus } from './stateViewsModel'

export type PanelProps = {
  title: ReactNode
  /** 标题旁的补充说明（口径、样本区间等）。 */
  subtitle?: ReactNode
  /** “数据截至”日期：传面板数据本身的截面 / 最新日期（例如接口返回的 asOf）；为空时不显示徽标。 */
  asOf?: string | null
  /** 右侧操作区。 */
  actions?: ReactNode
  loading?: boolean
  loadingLabel?: string
  /** 有值（非空串）时显示错误状态，优先级最高。 */
  error?: unknown
  onRetry?: () => void
  /** 传入时显示空状态（优先级低于错误与加载）。 */
  empty?: EmptyStateProps | false | null
  className?: string
  /** 正文容器的 class；不传时正文直接放在 section 里。 */
  bodyClassName?: string
  'aria-label'?: string
  children?: ReactNode
}

/** 统一的面板外壳：标题 + 数据截至徽标 + 操作区，内置加载 / 错误 / 空三种状态。 */
export function Panel({ title, subtitle, asOf, actions, loading, loadingLabel, error, onRetry, empty, className = '', bodyClassName, children, ...rest }: PanelProps) {
  const status = panelStatus({ loading, error, empty })
  const label = rest['aria-label'] ?? (typeof title === 'string' ? title : undefined)
  let body: ReactNode
  switch (status) {
    case 'error': body = <div className="p-4"><ErrorState error={error} onRetry={onRetry} /></div>; break
    case 'loading': body = <LoadingState inline label={loadingLabel} className="px-4 py-5" />; break
    case 'empty': body = empty ? <EmptyState {...empty} /> : null; break
    default: body = bodyClassName ? <div className={bodyClassName}>{children}</div> : children
  }
  return (
    <section className={cx('panel overflow-hidden', className)} aria-label={label}>
      <div className="panel-head border-b border-[var(--line)]">
        <strong>{title}</strong>
        {subtitle && <span className="muted text-xs">{subtitle}</span>}
        {asOf && <span className="tag tag-muted mono" title="本面板所用数据的最新日期">数据截至 {asOf}</span>}
        {actions && <div className="ml-auto flex flex-wrap items-center gap-2">{actions}</div>}
      </div>
      {body}
    </section>
  )
}
