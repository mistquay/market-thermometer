import { useRef, type KeyboardEvent, type ReactNode } from 'react'
import { nextEnabledIndex, segKeyDelta, segTabStop } from './controlsModel'
import { cx } from './stateViewsModel'

export type SegmentedOption<T extends string> = { value: T; label: ReactNode; title?: string; disabled?: boolean }

export type SegmentedProps<T extends string> = {
  options: SegmentedOption<T>[]
  value: T | null | undefined
  onChange: (value: T) => void
  /** 单选组的可读名称（没有可见标题时必填）。 */
  'aria-label'?: string
  'aria-labelledby'?: string
  disabled?: boolean
  size?: 'md' | 'sm'
  className?: string
  id?: string
  'data-setting-key'?: string
}

/**
 * 分段选择（方案 7.10：选项 ≤ 4 个用分段，> 4 个用下拉）。WAI-ARIA 单选组：Tab 只停在选中项，
 * 方向键 / Home / End 在可用选项间移动并选中，空格与回车选中当前项。
 */
export function Segmented<T extends string>({ options, value, onChange, disabled, size = 'md', className, id, ...rest }: SegmentedProps<T>) {
  const refs = useRef<(HTMLButtonElement | null)[]>([])
  const off = options.map((o) => !!(disabled || o.disabled))
  const stop = segTabStop(options.map((o) => o.value), off, value)
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const delta = segKeyDelta(event.key)
    if (delta == null) return
    event.preventDefault()
    const current = refs.current.findIndex((el) => el === event.target)
    const next = nextEnabledIndex(off, current, delta)
    if (next < 0) return
    refs.current[next]?.focus()
    if (options[next].value !== value) onChange(options[next].value)
  }
  return (
    <div role="radiogroup" id={id} aria-disabled={disabled || undefined} className={cx('mt-seg', size === 'sm' && 'sm', className)} onKeyDown={onKeyDown}
      aria-label={rest['aria-label']} aria-labelledby={rest['aria-labelledby']} data-setting-key={rest['data-setting-key']}>
      {options.map((o, i) => (
        <button key={o.value} ref={(el) => { refs.current[i] = el }} type="button" role="radio" aria-checked={o.value === value}
          tabIndex={i === stop ? 0 : -1} disabled={off[i]} title={o.title} onClick={() => { if (o.value !== value) onChange(o.value) }}>
          {o.label}
        </button>
      ))}
    </div>
  )
}
