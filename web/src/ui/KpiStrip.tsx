import type { ReactNode } from 'react'
import { signedPct } from '../fmt'
import { cx, kpiToneClass, toneOf, type KpiTone } from './stateViewsModel'

export type { KpiTone }

export type KpiItem = {
  /** React key；默认取字符串 label。 */
  key?: string
  label: ReactNode
  /** 已格式化好的主数值（可以是带次级 span 的 ReactNode）。 */
  value: ReactNode
  /** 涨跌幅（小数，0.012 = 1.2%）：显示在主数值后，带正负号并按 A 股红涨绿跌着色。 */
  delta?: number | null
  deltaDigits?: number
  /** 主数值配色。 */
  tone?: KpiTone
  /** 第二行补充说明。 */
  sub?: ReactNode
  title?: string
}

const VALUE_SIZE = { sm: 'text-lg', md: 'text-xl', lg: 'text-2xl' } as const

export type KpiStripProps = {
  items: KpiItem[]
  /** 网格列与间距，默认两列、xl 四列。 */
  className?: string
  /** 每格是否是独立的 .panel 卡片；嵌在已有面板里时传 false。 */
  card?: boolean
  size?: keyof typeof VALUE_SIZE
  'aria-label'?: string
}

/** 一组关键指标（KPI）：数字等宽（tabular-nums），涨跌带正负号。 */
export function KpiStrip({ items, className = 'grid-cols-2 gap-3.5 xl:grid-cols-4', card = true, size = 'lg', ...rest }: KpiStripProps) {
  return (
    // Tailwind preflight 已把 dl/dd 的外边距清零，这里不再写 m-0，免得和调用方的 mt-4 等外边距冲突。
    <dl className={`grid ${className}`} aria-label={rest['aria-label']}>
      {items.map((item, index) => (
        <div key={item.key ?? (typeof item.label === 'string' ? item.label : index)} className={cx('min-w-0', card && 'panel p-4')} title={item.title}>
          <dt className="text-xs text-[var(--ink-2)]">{item.label}</dt>
          <dd className={cx('mt-1 font-bold tracking-tight mono tabular-nums', VALUE_SIZE[size], kpiToneClass(item.tone))}>
            {item.value}
            {item.delta != null && Number.isFinite(item.delta) && (
              <span className={cx('ml-1.5 text-xs font-medium', kpiToneClass(toneOf(item.delta)))}>{signedPct(item.delta, item.deltaDigits ?? 2)}</span>
            )}
          </dd>
          {item.sub != null && item.sub !== '' && <dd className="mt-1 text-[11.5px] text-[var(--ink-3)] mono tabular-nums">{item.sub}</dd>}
        </div>
      ))}
    </dl>
  )
}
