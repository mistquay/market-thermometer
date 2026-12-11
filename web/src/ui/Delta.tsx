import { dir, signedPct } from '../fmt'
import { cx } from './stateViewsModel'

export type DeltaProps = {
  /** 涨跌幅 / 收益率（小数，0.012 = +1.20%）。 */
  value: number | null | undefined
  digits?: number
  /** 加 ▲ / ▼ 箭头：价格涨跌一律颜色 + 正负号 + 箭头（方案 12.1，照顾色弱用户）；收益率表格可以不加。 */
  arrow?: boolean
  className?: string
}

/** 带符号的涨跌百分比：等宽数字、A 股红涨绿跌；持平与缺值不上色。 */
export function Delta({ value, digits = 2, arrow = false, className }: DeltaProps) {
  const text = signedPct(value, digits)
  const tone = dir(value)
  const mark = arrow && tone ? (tone === 'up' ? '▲' : '▼') : ''
  return (
    <span className={cx('mono tabular-nums whitespace-nowrap', tone || (text === '—' ? 'muted' : ''), className)}>
      {mark && <span aria-hidden>{mark} </span>}
      {text}
    </span>
  )
}
