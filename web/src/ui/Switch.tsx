import { cx } from './stateViewsModel'

export type SwitchProps = {
  checked: boolean
  onChange: (next: boolean) => void
  disabled?: boolean
  /** 保存中：保持当前外观、不响应点击，读屏报告“忙”。 */
  busy?: boolean
  size?: 'md' | 'sm'
  id?: string
  title?: string
  className?: string
  'aria-label'?: string
  'aria-labelledby'?: string
  'aria-describedby'?: string
  /** 设置项路径（例如 news.llmTags），供 ⌘K 搜索与体验评审定位。 */
  'data-setting-key'?: string
}

/**
 * 开关（方案 7.10：布尔项一律用开关，不用复选框）。原生 <button role="switch">：Tab 可达，空格与回车切换。
 * 纯受控：调用方负责即时保存与撤销（见 hooks/useConfigPatch）。
 */
export function Switch({ checked, onChange, disabled, busy, size = 'md', className, ...rest }: SwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-busy={busy || undefined}
      disabled={disabled}
      className={cx('mt-switch', size === 'sm' && 'sm', className)}
      onClick={() => { if (!busy) onChange(!checked) }}
      {...rest}
    />
  )
}
