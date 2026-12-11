import type { ReactNode } from 'react'
import { EmptyState, ErrorState, InsufficientState, LoadingState, StaleState, type EmptyStateProps, type InsufficientStateProps, type StaleStateProps } from './StateViews'
import { cx, dataState } from './stateViewsModel'
import { HelpTip } from './HelpTip'

export type PanelProps = {
  title: ReactNode
  /** 标题旁的补充说明（口径、样本区间等）。 */
  subtitle?: ReactNode
  /** “数据截至”日期：传面板数据本身的截面 / 最新日期（例如接口返回的 asOf）；为空时不显示徽标。 */
  asOf?: string | null
  /** 右侧操作区。 */
  actions?: ReactNode
  /** 面板头下的一行结论（方案 12.3 / 产品原则“结论先行”）：一个词或一句话 + 一个数字；只在有正文时显示。 */
  conclusion?: ReactNode
  loading?: boolean
  loadingLabel?: string
  /** 有值（非空串）时显示错误状态，优先级最高。 */
  error?: unknown
  onRetry?: () => void
  /** 传入时显示空状态（优先级低于错误、加载与数据不足）。 */
  empty?: EmptyStateProps | false | null
  /** 传入时显示“数据不足”（缺什么 · 影响什么 · 怎么补 · 预计多久），替代 0 / “—” 填满的正文。 */
  insufficient?: InsufficientStateProps | false | null
  /** 传入时在正文上方提示数据过期（不阻断正文）。 */
  stale?: Omit<StaleStateProps, 'children'> | false | null
  className?: string
  /** 正文容器的 class；不传时正文直接放在 section 里。 */
  bodyClassName?: string
  'aria-label'?: string
  /** 体验评审脚本定位区块用的标记（docs/ux-review/README.md 第 6 节）。 */
  'data-ux-block'?: string
  /**
   * v4 P3：帮助注册表的键（通常与 data-ux-block 相同）。传了才在标题右侧显示 ⓘ，点开看“这块是什么、怎么帮你买卖、
   * 数据从哪来、战绩在哪看、相关术语”（web/src/help/）；不传时外观与以前完全一样。
   */
  helpKey?: string
  children?: ReactNode
}

/**
 * 统一的面板外壳（Panel v3，方案 12.3）：32px 面板头（标题 13/600 + 元信息 11px + 右侧操作），可选一行结论，
 * 内置加载 / 错误 / 数据不足 / 空 / 过期五种状态。
 */
export function Panel({ title, subtitle, asOf, actions, conclusion, loading, loadingLabel, error, onRetry, empty, insufficient, stale, className = '', bodyClassName, helpKey, children, ...rest }: PanelProps) {
  const status = dataState({ loading, error, insufficient, empty, stale })
  const label = rest['aria-label'] ?? (typeof title === 'string' ? title : undefined)
  let body: ReactNode
  switch (status) {
    case 'error': body = <div className="p-4"><ErrorState error={error} onRetry={onRetry} /></div>; break
    case 'loading': body = <LoadingState inline label={loadingLabel} className="px-4 py-5" />; break
    case 'insufficient': body = insufficient ? <InsufficientState {...insufficient} className={cx('m-3', insufficient.className)} /> : null; break
    case 'empty': body = empty ? <EmptyState {...empty} /> : null; break
    default: {
      const content = bodyClassName ? <div className={bodyClassName}>{children}</div> : children
      body = status === 'stale' && stale ? <StaleState {...stale} className={cx('m-3 mb-0', stale.className)}>{content}</StaleState> : content
    }
  }
  return (
    <section className={cx('panel overflow-hidden', className)} aria-label={label} data-ux-block={rest['data-ux-block']} data-help-key={helpKey}>
      <div className="panel-head border-b border-[var(--line)]">
        <strong>{title}</strong>
        {helpKey && <HelpTip helpKey={helpKey} label={label} />}
        {subtitle && <span className="muted text-xs">{subtitle}</span>}
        {asOf && <span className="tag tag-muted mono" title="本面板所用数据的最新日期">数据截至 {asOf}</span>}
        {actions && <div className="ml-auto flex flex-wrap items-center gap-2">{actions}</div>}
      </div>
      {conclusion && (status === 'ready' || status === 'stale') && <p className="panel-concl" data-ux-block="panel-conclusion">{conclusion}</p>}
      {body}
    </section>
  )
}
