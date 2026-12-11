import { useId, type ReactNode } from 'react'
import { Switch } from './Switch'
import { cx } from './stateViewsModel'

export type SettingRowProps = {
  /** 设置项名称（14px）。 */
  title: ReactNode
  /** 一句说明（12px 灰）：这项是做什么的、改了会怎样。 */
  description?: ReactNode
  /** 右侧控件（Switch、Segmented、带单位的数字框、按钮）。 */
  control?: ReactNode
  /** 控件的 id：传了就把标题渲染成 <label for>，点标题也能聚焦或切换控件。 */
  htmlFor?: string
  /** 标题旁的小标记，例如“需重启”“出厂默认：关”。 */
  badge?: ReactNode
  /** 设置项路径（例如 news.sources），供 ⌘K 搜索与体验评审定位。 */
  settingKey?: string
  /** 行下方的整行内容（展开的高级项、列表等）。 */
  children?: ReactNode
  id?: string
  className?: string
  titleId?: string
  descriptionId?: string
}

/**
 * 设置行（方案 7.10）：左边标题 + 一句说明，右边控件，同一行、行高 56px、控件距右 24px。
 * 窄屏时控件折到下一行右侧，不会被挤出屏幕。
 */
export function SettingRow({ title, description, control, htmlFor, badge, settingKey, children, id, className, titleId, descriptionId }: SettingRowProps) {
  return (
    <div className={cx('setting-row', className)} id={id} data-setting-key={settingKey}>
      <div className="setting-row-text">
        <div className="setting-row-title" id={titleId}>
          {htmlFor ? <label htmlFor={htmlFor}>{title}</label> : <span>{title}</span>}
          {badge && <span className="setting-row-badge">{badge}</span>}
        </div>
        {description && <p className="setting-row-desc" id={descriptionId}>{description}</p>}
      </div>
      {control && <div className="setting-row-control">{control}</div>}
      {children && <div className="setting-row-extra">{children}</div>}
    </div>
  )
}

export type SwitchRowProps = Omit<SettingRowProps, 'control' | 'htmlFor' | 'titleId' | 'descriptionId'> & {
  checked: boolean
  onChange: (next: boolean) => void
  disabled?: boolean
  busy?: boolean
}

/** 最常见的“名称 + 说明 + 右侧开关”一行：开关由标题命名、由说明描述（读屏读出“资讯自动打标，开关，已开启，……”）。 */
export function SwitchRow({ checked, onChange, disabled, busy, settingKey, ...row }: SwitchRowProps) {
  const base = useId()
  const titleId = `${base}-t`
  const descriptionId = row.description ? `${base}-d` : undefined
  return (
    <SettingRow {...row} settingKey={settingKey} titleId={titleId} descriptionId={descriptionId}
      control={<Switch checked={checked} onChange={onChange} disabled={disabled} busy={busy} aria-labelledby={titleId} aria-describedby={descriptionId} data-setting-key={settingKey} />} />
  )
}
