import { useMemo } from 'react'
import { useTheme, type Theme } from '../theme'
import { CHART_NUMERIC_FONT } from '../chartStyle'

// 本文件刻意不从 EChart.tsx 导入 cssVar，避免把 echarts 拉进主包（ECharts 必须保持单分块）。
function readVar(name: string) {
  if (typeof document === 'undefined') return ''
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim()
}

export type ChartTheme = {
  theme: Theme
  /** 读取任意 CSS 变量（随主题对象一起失效，图表 useMemo 以 chart 为依赖即可在换肤时重算）。 */
  css: (name: string) => string
  ink: string
  ink2: string
  ink3: string
  line: string
  lineStrong: string
  grid: string
  panel: string
  accent: string
  ok: string
  warn: string
  bad: string
  tooltipBg: string
  tooltipBorder: string
  /** WP-9：坐标轴 / 数值标签用的等宽数字字体栈（EChart withTheme 已默认套用到坐标轴）。 */
  mono: string
}

export function buildChartTheme(theme: Theme): ChartTheme {
  const cache = new Map<string, string>()
  const css = (name: string) => {
    let value = cache.get(name)
    if (value === undefined) {
      value = readVar(name)
      cache.set(name, value)
    }
    return value
  }
  return {
    theme,
    css,
    ink: css('--ink'),
    ink2: css('--ink-2'),
    ink3: css('--ink-3'),
    line: css('--line'),
    lineStrong: css('--line-strong'),
    grid: css('--chart-grid') || css('--line'),
    panel: css('--panel'),
    accent: css('--accent'),
    ok: css('--ok'),
    warn: css('--warn'),
    bad: css('--bad'),
    tooltipBg: css('--tooltip-bg') || css('--panel'),
    tooltipBorder: css('--tooltip-border') || css('--line-strong'),
    mono: CHART_NUMERIC_FONT,
  }
}

/**
 * P9-B4：响应式图表色板。主题切换时返回新对象；图表 option 的 useMemo 以 `chart` 为依赖，
 * 用 `chart.css('--var')` 或预取字段取色，不再需要为触发 cssVar 重算而 eslint-disable exhaustive-deps。
 */
export function useChartTheme(): ChartTheme {
  const { theme } = useTheme()
  return useMemo(() => buildChartTheme(theme), [theme])
}
