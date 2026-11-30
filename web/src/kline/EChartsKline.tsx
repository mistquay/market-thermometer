// ECharts 渲染器：K 线 + 成交量双网格，或收盘价折线，支持模拟盘买卖点叠加与向左拖动无限加载。
import { useCallback, useMemo, useRef } from 'react'
import type * as echarts from 'echarts/core'
import EChart, { cssVar, type EChartsOption } from '../EChart'
import { useTheme } from '../theme'
import { DOWN, UP, type KlineProps } from './kline'

export default function EChartsKline({ data, height, seriesKey, onReachLeft, loadingMore }: KlineProps) {
  const { theme } = useTheme()
  const onReachLeftRef = useRef(onReachLeft)
  onReachLeftRef.current = onReachLeft

  const zoomRef = useRef<{ startValue: number; endValue: number } | null>(null)
  const prevKeyRef = useRef<string | undefined>(undefined)
  const prevFirstRef = useRef<string>('')
  const prevLenRef = useRef<number>(0)

  const curKey = seriesKey ?? data.title
  if (prevKeyRef.current !== curKey) {
    prevKeyRef.current = curKey
    zoomRef.current = null
    prevFirstRef.current = ''
    prevLenRef.current = 0
  }

  const handleReady = useCallback((chart: echarts.ECharts) => {
    const onZoom = () => {
      const opt = chart.getOption() as { dataZoom?: { start?: number; end?: number; startValue?: number; endValue?: number }[] }
      const dz = opt.dataZoom?.[0]
      if (!dz) return
      if (typeof dz.startValue === 'number' && typeof dz.endValue === 'number') {
        zoomRef.current = { startValue: dz.startValue, endValue: dz.endValue }
      }
      if ((typeof dz.start === 'number' && dz.start <= 5) || (typeof dz.startValue === 'number' && dz.startValue <= 30)) {
        onReachLeftRef.current?.()
      }
    }
    chart.on('datazoom', onZoom)
    return () => {
      chart.off('datazoom', onZoom)
    }
  }, [])

  const option = useMemo<EChartsOption>(() => {
    const n = data.dates.length
    const first = data.dates[0] ?? ''
    let zoom: { startValue: number; endValue: number }
    if (zoomRef.current && prevFirstRef.current && first !== prevFirstRef.current) {
      const idx = data.dates.indexOf(prevFirstRef.current)
      const shift = idx >= 0 ? idx : Math.max(0, n - prevLenRef.current)
      zoom = {
        startValue: Math.min(n - 1, zoomRef.current.startValue + shift),
        endValue: Math.min(n - 1, zoomRef.current.endValue + shift),
      }
      zoomRef.current = zoom
    } else if (zoomRef.current) {
      zoom = {
        startValue: Math.min(n - 1, Math.max(0, zoomRef.current.startValue)),
        endValue: Math.min(n - 1, Math.max(0, zoomRef.current.endValue)),
      }
    } else {
      zoom = { startValue: Math.max(0, n - 250), endValue: Math.max(0, n - 1) }
      zoomRef.current = zoom
    }
    prevFirstRef.current = first
    prevLenRef.current = n

    const ink = cssVar('--ink-2'), inkMain = cssVar('--ink'), line = cssVar('--chart-grid') || cssVar('--line')
    const tooltipBase = {
      trigger: 'axis' as const,
      backgroundColor: cssVar('--tooltip-bg') || cssVar('--panel'),
      borderColor: cssVar('--tooltip-border') || cssVar('--line-strong'),
      borderWidth: 1,
      textStyle: { color: inkMain, fontSize: 12 },
    }
    const lines = data.lines.map((l) => ({
      name: l.name, type: 'line', data: l.data, showSymbol: false,
      lineStyle: { width: 1.1, color: l.color }, itemStyle: { color: l.color },
    }))
    const dateIdx = new Map(data.dates.map((d, i) => [d, i]))
    const markData = (data.markers ?? [])
      .map((m) => {
        const idx = dateIdx.get(m.date)
        if (idx === undefined) return null
        const y = m.side === 'buy' ? (data.low?.[idx] ?? data.close[idx]) : (data.high?.[idx] ?? data.close[idx])
        return {
          coord: [m.date, y],
          symbol: m.side === 'buy' ? 'triangle' : 'path://M0,0 L10,0 L5,10 Z',
          symbolSize: 11,
          symbolOffset: [0, m.side === 'buy' ? 12 : -12],
          itemStyle: { color: m.side === 'buy' ? UP : DOWN },
          label: { show: true, formatter: m.text, color: m.side === 'buy' ? UP : DOWN, fontSize: 10, position: m.side === 'buy' ? 'bottom' : 'top' },
          name: m.detail || `${m.date} ${m.text}`,
        }
      })
      .filter((x): x is NonNullable<typeof x> => x !== null)

    const markPoint = markData.length
      ? { data: markData, tooltip: { formatter: (p: { name: string }) => p.name } }
      : undefined

    const { open, high, low, volume } = data
    if (open && high && low) {
      const k = data.dates.map((_, i) => {
        const o = open[i], h = high[i], l = low[i]
        return o === null || h === null || l === null ? ['-', '-', '-', '-'] : [o, data.close[i], l, h]
      })
      const vols = data.dates.map((_, i) => {
        const v = volume?.[i]
        if (v === null || v === undefined) return null
        return { value: v / 100, itemStyle: { color: data.close[i] >= (open[i] ?? 0) ? UP : DOWN } }
      })
      return {
        animation: false,
        tooltip: { ...tooltipBase, axisPointer: { type: 'cross' } },
        legend: { top: 0, left: 0, textStyle: { color: ink, fontSize: 12 }, itemWidth: 14, itemHeight: 2 },
        axisPointer: { link: [{ xAxisIndex: 'all' }] },
        grid: [{ left: 64, right: 24, top: 34, height: '60%' }, { left: 64, right: 24, top: '75%', bottom: 48 }],
        xAxis: [
          { type: 'category', data: data.dates, axisLine: { lineStyle: { color: line } }, axisLabel: { show: false }, axisTick: { show: false } },
          { type: 'category', gridIndex: 1, data: data.dates, axisLine: { lineStyle: { color: line } }, axisLabel: { color: ink, fontSize: 11 } },
        ],
        yAxis: [
          { type: 'value', scale: true, splitLine: { lineStyle: { color: line, type: 'dashed' } }, axisLabel: { color: ink, fontSize: 11 } },
          { type: 'value', gridIndex: 1, splitLine: { show: false }, axisLabel: { color: ink, fontSize: 11, formatter: (v: number) => (v >= 1e4 ? `${(v / 1e4).toFixed(0)}万` : `${v}`) } },
        ],
        dataZoom: [
          { type: 'inside', xAxisIndex: [0, 1], ...zoom },
          { type: 'slider', xAxisIndex: [0, 1], height: 18, bottom: 8, borderColor: cssVar('--line'), textStyle: { color: ink }, ...zoom },
        ],
        series: [
          { name: data.title, type: 'candlestick', data: k, itemStyle: { color: UP, color0: DOWN, borderColor: UP, borderColor0: DOWN }, markPoint },
          ...lines,
          { name: '成交量（手）', type: 'bar', xAxisIndex: 1, yAxisIndex: 1, data: vols },
        ],
      }
    }
    return {
      animation: false,
      grid: { left: 64, right: 24, top: 36, bottom: 54 },
      tooltip: { ...tooltipBase, valueFormatter: (v: unknown) => (typeof v === 'number' ? v.toFixed(data.digits ?? 3) : '—') },
      legend: { top: 0, left: 0, textStyle: { color: ink, fontSize: 12 }, itemWidth: 14, itemHeight: 2 },
      xAxis: { type: 'category', data: data.dates, boundaryGap: false, axisLine: { lineStyle: { color: line } }, axisLabel: { color: ink, fontSize: 11 } },
      yAxis: { type: 'value', scale: true, splitLine: { lineStyle: { color: line, type: 'dashed' } }, axisLabel: { color: ink, fontSize: 11 } },
      dataZoom: [
        { type: 'inside', ...zoom },
        { type: 'slider', height: 18, bottom: 8, borderColor: cssVar('--line'), textStyle: { color: ink }, ...zoom },
      ],
      series: [
        { name: data.title, type: 'line', data: data.close, showSymbol: false, lineStyle: { width: 1.6, color: cssVar('--accent') }, itemStyle: { color: cssVar('--accent') }, markPoint },
        ...lines,
      ],
    }
  }, [data, theme])

  return (
    <div className="relative">
      {loadingMore && (
        <div className="pointer-events-none absolute top-2 left-3 z-10 inline-flex items-center gap-1.5 rounded-full border border-[var(--line-strong)] bg-[var(--panel)]/90 px-2.5 py-1 text-[11px] text-[var(--ink-2)] shadow-sm backdrop-blur-sm">
          <span className="h-2 w-2 animate-ping rounded-full bg-[var(--accent)]" />
          正在加载更早历史…
        </div>
      )}
      <EChart option={option} height={height} onReady={handleReady} />
    </div>
  )
}
