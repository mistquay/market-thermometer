import type { EChartsOption } from './echarts'

// WP-9：ECharts 外观收尾的纯逻辑（不 import echarts 运行时，保证 ECharts 单分块且可在 Node 测试）。
// EChart.tsx 的 withTheme 用它给所有图表统一：主题色、等宽数字坐标轴、虚线网格、面积渐变。
// 各图表显式写了的字段一律优先，这里只补默认值。

/** 坐标轴字体：数字走等宽（JetBrains Mono 自托管），中文类目标签回落到系统中文无衬线，而不是宋体等宽。 */
export const CHART_NUMERIC_FONT = '"JetBrains Mono", ui-monospace, "Cascadia Mono", Consolas, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'

type ChartComponent = Record<string, unknown>
type CssReader = (name: string) => string

function record(value: unknown): ChartComponent {
  return value && typeof value === 'object' && !Array.isArray(value) ? (value as ChartComponent) : {}
}

function mapComponent(value: unknown, apply: (value: ChartComponent) => ChartComponent): unknown {
  if (Array.isArray(value)) return value.map(part => apply(record(part)))
  return value == null ? value : apply(record(value))
}

/** 把 #rgb / #rrggbb / rgb() / rgba() 转成同色全透明；无法解析时返回 null。 */
export function transparentOf(color: string): string | null {
  const c = color.trim()
  let m = /^#([0-9a-f]{3})$/i.exec(c)
  if (m) {
    const [r, g, b] = [...m[1]].map(h => parseInt(h + h, 16))
    return `rgba(${r}, ${g}, ${b}, 0)`
  }
  m = /^#([0-9a-f]{6})(?:[0-9a-f]{2})?$/i.exec(c)
  if (m) {
    const [r, g, b] = [0, 2, 4].map(i => parseInt(m![1].slice(i, i + 2), 16))
    return `rgba(${r}, ${g}, ${b}, 0)`
  }
  m = /^rgba?\(\s*([\d.]+)[\s,]+([\d.]+)[\s,]+([\d.]+)/i.exec(c)
  if (m) return `rgba(${m[1]}, ${m[2]}, ${m[3]}, 0)`
  return null
}

export type LinearGradient = {
  type: 'linear'
  x: number
  y: number
  x2: number
  y2: number
  colorStops: { offset: number; color: string }[]
}

/**
 * 竖直面积渐变：靠近曲线一侧为原色，远离一侧淡出到同色透明（淡出到 'transparent' 在 canvas 上会发灰）。
 * inverted 用于全在 0 轴下方的序列（如水下回撤），让颜色在曲线一侧（下方）最浓。
 */
export function areaGradient(color: string, inverted = false): LinearGradient | null {
  const clear = transparentOf(color)
  if (!clear) return null
  const stops = [{ offset: 0, color }, { offset: 1, color: clear }]
  return { type: 'linear', x: 0, y: 0, x2: 0, y2: 1, colorStops: inverted ? [{ offset: 0, color: clear }, { offset: 1, color }] : stops }
}

function pointValue(point: unknown): unknown {
  if (Array.isArray(point)) return point[point.length - 1]
  if (point && typeof point === 'object') {
    const value = (point as { value?: unknown }).value
    return Array.isArray(value) ? value[value.length - 1] : value
  }
  return point
}

/** 序列的有效数值全部 ≤ 0（回撤类）。 */
export function allNonPositive(data: unknown): boolean {
  if (!Array.isArray(data)) return false
  let seen = false
  for (const point of data) {
    const v = pointValue(point)
    if (typeof v !== 'number' || !Number.isFinite(v)) continue
    if (v > 0) return false
    seen = true
  }
  return seen
}

/** 给单色面积的折线序列套上渐变；堆叠面积、隐形边界带（布林带等）和已自定义的渐变保持原样。 */
export function withAreaGradient(series: ChartComponent): ChartComponent {
  if (series.type !== 'line' || !series.areaStyle || series.stack != null) return series
  const area = record(series.areaStyle)
  const lineStyle = record(series.lineStyle)
  if (lineStyle.opacity === 0) return series
  if (area.color != null && typeof area.color !== 'string') return series
  const color = [area.color, lineStyle.color, record(series.itemStyle).color].find((c): c is string => typeof c === 'string' && c !== '')
  const gradient = color ? areaGradient(color, allNonPositive(series.data)) : null
  return gradient ? { ...series, areaStyle: { ...area, color: gradient } } : series
}

/** EChart.tsx withTheme 的实现：按当前主题 CSS 变量补齐坐标轴 / 图例 / 提示框 / 面积的默认外观。 */
export function applyChartTheme(option: EChartsOption, css: CssReader): EChartsOption {
  const ink = css('--ink-2')
  const grid = css('--chart-grid')
  const border = css('--line-strong')
  const axis = (item: ChartComponent) => ({ ...item,
    axisLabel: { color: ink, fontFamily: CHART_NUMERIC_FONT, ...record(item.axisLabel) },
    nameTextStyle: { color: ink, ...record(item.nameTextStyle) },
    axisLine: { ...record(item.axisLine), lineStyle: { color: border, ...record(record(item.axisLine).lineStyle) } },
    splitLine: { ...record(item.splitLine), lineStyle: { color: grid, type: 'dashed', ...record(record(item.splitLine).lineStyle) } },
  })
  return { ...option, textStyle: { color: ink, ...record(option.textStyle) },
    xAxis: mapComponent(option.xAxis, axis), yAxis: mapComponent(option.yAxis, axis),
    legend: mapComponent(option.legend, legend => ({ pageIconColor: ink, pageIconInactiveColor: border, ...legend,
      textStyle: { color: ink, ...record(legend.textStyle) }, pageTextStyle: { color: ink, ...record(legend.pageTextStyle) } })),
    tooltip: mapComponent(option.tooltip, tooltip => ({ backgroundColor: css('--tooltip-bg'), borderColor: css('--tooltip-border'), ...tooltip,
      textStyle: { color: css('--ink'), ...record(tooltip.textStyle) } })),
    ...(option.series == null ? {} : { series: mapComponent(option.series, withAreaGradient) }),
  } as EChartsOption
}
