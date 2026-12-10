// K 线渲染器插件：行情页只组装与图表库无关的 KlineData，具体画法由可替换的渲染器实现。
// 新增渲染器 = 实现 KlineProps 组件 + 在 RENDERERS 里登记一行；按需懒加载，不进主包。
import { lazy, useState, type ComponentType, type LazyExoticComponent } from 'react'
import type { Market } from '../marketPalette'
import { readStorage, writeStorage } from '../safeStorage.ts'

export type Num = number | null
export type KlineLine = { name: string; color: string; data: Num[] }
export type KlineBand = { lower: Num[]; upper: Num[]; color: string }
export type KlineTradeFocus = { from: string; to: string; open: boolean }
export type KlinePane = {
  name: string
  lines: KlineLine[]
  bars?: { name: string; values: Num[]; colors: string[] }
  levels?: number[]
}

export type KlineMarker = {
  date: string
  side: 'buy' | 'sell'
  text: string
  price?: number
  detail?: string
}

/** 已按当前复权方式换算好的价格数据，与日期一一对应。 */
export type KlineData = {
  dates: string[]
  close: number[]
  open: Num[] | null // 没有开高低（如场外基金、无扩展数据）时为 null，渲染器画收盘价折线
  high: Num[] | null
  low: Num[] | null
  volume: Num[] | null // 股
  lines: KlineLine[] // 均线等叠加线
  band?: KlineBand
  pane?: KlinePane
  tradeFocus?: KlineTradeFocus
  markers?: KlineMarker[] // 模拟盘成交买卖点等事件标记
  title: string // 主序列名，如 “K 线（前复权）”
  /** 日内 K 线的 Unix 秒（UTC），tz 为显示时相对 UTC 的秒数。 */
  times?: number[]
  tz?: number
  digits?: number // 价格小数位，默认 3
  volUnit?: string // 成交量单位，默认 “股”（按万 / 亿股显示）；给出时按原值加单位显示
}

export type KlineProps = {
  data: KlineData
  height: number
  palette?: Market
  /** 标识同一条标的/周期序列；变化时重置视图，不变时原地更新数据并保持当前视口 */
  seriesKey?: string
  /** 向左拖动接近左边缘时触发，用于无缝自动加载更早的历史 K 线 */
  onReachLeft?: () => void
  /** 正在向左加载更早历史时展示轻量提示 */
  loadingMore?: boolean
  /** 日线及以上周期：可见日期区间回调（渲染器内 rAF 节流）；分时/分钟线不触发。可选，不传时行为不变。 */
  onVisibleRange?: (range: { from: string; to: string } | null) => void
  /** 日线及以上周期：十字光标所在日期，离开图表时为 null。可选，不传时行为不变。 */
  onCrosshairDate?: (date: string | null) => void
}

export type KlineRenderer = {
  id: string
  label: string
  Component: LazyExoticComponent<ComponentType<KlineProps>>
}

export const RENDERERS: KlineRenderer[] = [
  { id: 'lwc', label: 'TradingView', Component: lazy(() => import('./LwcKline')) },
  { id: 'echarts', label: 'ECharts', Component: lazy(() => import('./EChartsKline')) },
]

const KEY = 'mt.klineRenderer'

/** 当前选用的渲染器（记在浏览器本地，默认第一个）。 */
export function useKlineRenderer(): [KlineRenderer, (id: string) => void] {
  const [id, setId] = useState(() => readStorage(KEY) ?? RENDERERS[0].id)
  const r = RENDERERS.find((x) => x.id === id) ?? RENDERERS[0]
  return [r, (next: string) => { writeStorage(KEY, next); setId(next) }]
}

/** A 股习惯：红涨绿跌。 */
export const UP = '#d8453b'
export const DOWN = '#1f8a4c'

export function tradeFocusBounds(data: KlineData) {
  const focus = data.tradeFocus
  if (!focus) return undefined
  const first = data.dates.findIndex((date) => date >= focus.from)
  const last = data.dates.findLastIndex((date) => date <= focus.to)
  if (first < 0 || last < first) return undefined
  return { first, last }
}

/** RL0b：ECharts getOption() 的可见区间取值纯函数；setOption 之前 option 为 undefined，必须判空。 */
export function klineVisibleRange(option: unknown, dates: string[]): { from: string; to: string } | null {
  const opt = option as { dataZoom?: { startValue?: number; endValue?: number }[] } | undefined
  const dz = opt?.dataZoom?.[0]
  if (!dz || typeof dz.startValue !== 'number' || typeof dz.endValue !== 'number' || dates.length === 0) return null
  const n = dates.length
  const first = Math.max(0, Math.min(n - 1, Math.round(dz.startValue)))
  const last = Math.max(0, Math.min(n - 1, Math.round(dz.endValue)))
  if (first > last) return null
  return { from: dates[first], to: dates[last] }
}

/** rAF 节流：同一帧内多次 push 只按最后一个参数执行一次；cancel 用于卸载清理。 */
export function rafThrottle<A>(fn: (arg: A) => void): { push: (arg: A) => void; cancel: () => void } {
  let frame = 0
  let pending: A
  return {
    push(arg: A) {
      pending = arg
      if (frame) return
      frame = requestAnimationFrame(() => {
        frame = 0
        fn(pending)
      })
    },
    cancel() {
      if (frame) cancelAnimationFrame(frame)
      frame = 0
    },
  }
}

/** RM3：K 线 tooltip 价格格式化——按标的精度（data.digits：A 股 2、基金 3、加密按价格量级 2–6）。
 * K 线值为数组时逐项格式化并以双空格连接（与 ECharts 默认分隔一致）；缺失/非法值显示 —。 */
export function klineTooltipPrice(value: unknown, digits: number): string {
  const one = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v.toFixed(digits) : '—')
  return Array.isArray(value) ? value.map(one).join('  ') : one(value)
}

/** RM3：K 线 tooltip 成交量格式化——与 LwcKline fmtVol 同口径：有单位按原值加单位，无单位按万/亿股。
 * 入参已校验为有限数，toFixed 与 fmtNumber 输出一致。 */
export function klineTooltipVol(value: unknown, unit?: string): string {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '—'
  if (unit) return `${value >= 1e4 ? value.toFixed(0) : value.toPrecision(4)} ${unit}`
  return value >= 1e8 ? `${(value / 1e8).toFixed(2)} 亿股` : `${(value / 1e4).toFixed(0)} 万股`
}
