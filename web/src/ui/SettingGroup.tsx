import { useId, type ReactNode } from 'react'
import { cx } from './stateViewsModel'

export type SettingGroupSave = {
  onSave: () => void
  /** 为什么这一组要显式保存（例如“改了监听地址需要重启，保存前请核对”）。 */
  reason: ReactNode
  label?: string
  busy?: boolean
  /** 没有改动时禁用保存按钮。 */
  disabled?: boolean
}

export type SettingGroupProps = {
  title: ReactNode
  description?: ReactNode
  /** 显式保存的分组（网络、AI 密钥、口令）：底部只有一个“保存”，旁边写为什么。不传就是即时生效的分组，没有保存按钮。 */
  save?: SettingGroupSave
  /** 危险操作区：红色描边（清空高频库、删除账户数据等，操作本身仍需二次确认）。 */
  danger?: boolean
  /** 标题右侧的附加内容（例如 HelpTip、“恢复默认”链接）。 */
  actions?: ReactNode
  id?: string
  className?: string
  children: ReactNode
}

/**
 * 设置分组（方案 7.10）：小标题 + 一句说明 + 一组 SettingRow，内容最宽 880px。
 * 每组至多一个保存按钮（体验评审自动检查“每组保存按钮 ≤ 1”）。
 */
export function SettingGroup({ title, description, save, danger, actions, id, className, children }: SettingGroupProps) {
  const headingId = useId()
  return (
    <section className={cx('setting-group', danger && 'danger', className)} id={id} aria-labelledby={headingId} data-ux-group={danger ? 'danger' : save ? 'explicit-save' : 'instant'}>
      <div className="setting-group-head flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <h3 id={headingId}>{title}</h3>
          {description && <p>{description}</p>}
        </div>
        {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
      </div>
      <div className="setting-group-body">
        {children}
        {save && (
          <div className="setting-group-save">
            <p>{save.reason}</p>
            <button type="button" className="btn btn-primary" disabled={save.disabled || save.busy} aria-busy={save.busy || undefined} onClick={save.onSave}>
              {save.busy ? '正在保存…' : save.label ?? '保存'}
            </button>
          </div>
        )}
      </div>
    </section>
  )
}
