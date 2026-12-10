import type { ReactNode } from 'react'
import { AlertTriangle, RotateCw } from 'lucide-react'
import { cx, errorMessage, hashHref, type HashHref } from './stateViewsModel'

// 全站共享的空 / 错 / 加载状态。外观沿用现有 .empty / .error / 骨架屏样式（token 不变）。

/** 主操作：站内链接（只允许 "#/…"）或按钮回调。 */
export type StateAction =
  | { label: string; href: HashHref }
  | { label: string; onClick: () => void; disabled?: boolean }

export function StateActionButton({ action, primary = true }: { action: StateAction; primary?: boolean }) {
  const className = `btn ${primary ? 'btn-primary' : 'btn-ghost'}`
  if ('href' in action) return <a className={className} href={hashHref(action.href)}>{action.label}</a>
  return <button type="button" className={className} disabled={action.disabled} onClick={action.onClick}>{action.label}</button>
}

/**
 * 转圈动画。给了 label 时作为独立的加载提示（role="status"），否则只是装饰。
 * 原先 App.tsx（3 处）与 predictShared 各写了一份。
 */
export function Spinner({ size = 'md', label }: { size?: 'sm' | 'md'; label?: string }) {
  const dim = size === 'sm' ? 'h-5 w-5' : 'h-6 w-6'
  return (
    <div
      className={`${dim} animate-spin rounded-full border-2 border-[var(--line-strong)] border-t-[var(--accent)] motion-reduce:animate-none`}
      {...(label ? { role: 'status', 'aria-label': label } : { 'aria-hidden': true })}
    />
  )
}

/** 居中的 Spinner 占位（懒加载页面 / Tab 面板的 Suspense fallback）。 */
export function SpinnerBlock({ className = 'min-h-[200px]', size = 'md', label = '加载中' }: { className?: string; size?: 'sm' | 'md'; label?: string }) {
  return (
    <div className={`flex items-center justify-center ${className}`}>
      <Spinner size={size} label={label} />
    </div>
  )
}

export type EmptyStateProps = {
  title: ReactNode
  hint?: ReactNode
  action?: StateAction
  /** 次要操作（ghost 按钮），例如“查看说明”。 */
  secondary?: StateAction
  className?: string
}

/** 空状态：说明为什么是空的，并给出下一步（例如“去数据同步”）。 */
export function EmptyState({ title, hint, action, secondary, className = '' }: EmptyStateProps) {
  return (
    <div className={cx('empty grid justify-items-center gap-2', className)} role="status">
      <strong className="text-sm font-semibold text-[var(--ink)]">{title}</strong>
      {hint && <p className="m-0 max-w-xl">{hint}</p>}
      {(action || secondary) && (
        <div className="mt-2 flex flex-wrap justify-center gap-2">
          {action && <StateActionButton action={action} />}
          {secondary && <StateActionButton action={secondary} primary={false} />}
        </div>
      )}
    </div>
  )
}

export type ErrorStateProps = {
  error: unknown
  onRetry?: () => void
  /** 错误摘要前的说明，例如“首页数据加载失败”。 */
  title?: ReactNode
  retryLabel?: string
  className?: string
}

/** 错误状态：错误摘要 + 重试。 */
export function ErrorState({ error, onRetry, title, retryLabel = '重试', className = '' }: ErrorStateProps) {
  const message = errorMessage(error)
  return (
    <div className={cx('error flex flex-wrap items-center gap-x-3 gap-y-2', className)} role="alert">
      <AlertTriangle className="h-4 w-4 shrink-0" aria-hidden />
      <span className="min-w-0 flex-1 break-words">
        {title && <strong className="font-semibold">{title}{message ? '：' : ''}</strong>}
        {message}
      </span>
      {onRetry && (
        <button type="button" className="btn btn-ghost" onClick={onRetry}>
          <RotateCw className="h-3.5 w-3.5" aria-hidden />
          {retryLabel}
        </button>
      )}
    </div>
  )
}

export type LoadingStateProps = {
  /** 骨架块数量（不含首块的标题条）；inline 模式下忽略。 */
  rows?: number
  label?: string
  /** 行内模式：小 Spinner + 文案，用于面板内部的短加载。 */
  inline?: boolean
  className?: string
}

/** 加载状态：默认是骨架屏（参考首页 OverviewSkeleton），inline 时是一行 Spinner + 文案。 */
export function LoadingState({ rows = 2, label = '正在加载…', inline = false, className = '' }: LoadingStateProps) {
  if (inline) {
    return (
      <div className={cx('flex items-center gap-2 text-xs text-[var(--ink-2)]', className)} role="status">
        <Spinner size="sm" />
        <span>{label}</span>
      </div>
    )
  }
  const blocks = Math.max(0, Math.floor(rows))
  return (
    <div className={cx('grid gap-4', className)} role="status" aria-busy="true">
      <span className="sr-only">{label}</span>
      <div className="grid gap-4 animate-pulse motion-reduce:animate-none" aria-hidden>
        <div className="h-28 rounded-2xl border border-[var(--line)] bg-[var(--panel)]" />
        {Array.from({ length: blocks }, (_, i) => (
          <div key={i} className={cx(i === 0 ? 'h-60' : 'h-36', 'rounded-xl border border-[var(--line)] bg-[var(--panel)]')} />
        ))}
      </div>
    </div>
  )
}
