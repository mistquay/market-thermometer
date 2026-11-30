// TradingView Lightweight Charts 渲染器（Apache-2.0）。按许可要求保留图上的 TradingView 归属标志
// （库的类型说明：保留 attributionLogo 即满足链接要求）。
import { useEffect, useRef, useState } from 'react'
import {
  CandlestickSeries, ColorType, CrosshairMode, HistogramSeries, LineSeries, createChart, createSeriesMarkers,
  type IChartApi, type ISeriesApi, type ISeriesMarkersPluginApi, type LogicalRange, type MouseEventParams, type SeriesMarker, type Time,
} from 'lightweight-charts'
import { cssVar } from '../EChart'
import { useTheme } from '../theme'
import { DOWN, UP, type KlineData, type KlineProps, type Num } from './kline'

type Legend = { date: string; o?: number; h?: number; l?: number; c?: number; v?: number; lines: { name: string; color: string; v: Num }[] }

function legendAt(d: KlineData, i: number): Legend {
  return {
    date: d.dates[i],
    o: d.open?.[i] ?? undefined, h: d.high?.[i] ?? undefined, l: d.low?.[i] ?? undefined, c: d.close[i],
    v: d.volume?.[i] ?? undefined,
    lines: d.lines.map((x) => ({ name: x.name, color: x.color, v: x.data[i] })),
  }
}

const fmt = (x: number | undefined | null, digits = 3) => (x === undefined || x === null ? '—' : x.toFixed(digits))
const fmtVol = (x: number | undefined, unit?: string) => (x === undefined ? '—'
  : unit ? `${x >= 1e4 ? x.toFixed(0) : x.toPrecision(4)} ${unit}`
  : x >= 1e8 ? `${(x / 1e8).toFixed(2)} 亿股` : `${(x / 1e4).toFixed(0)} 万股`)

export default function LwcKline({ data, height, seriesKey, onReachLeft, loadingMore }: KlineProps) {
  const box = useRef<HTMLDivElement>(null)
  const [legend, setLegend] = useState<Legend | null>(null)
  const { theme } = useTheme()

  const chartRef = useRef<IChartApi | null>(null)
  const mainRef = useRef<ISeriesApi<'Candlestick'> | ISeriesApi<'Line'> | null>(null)
  const lineRefs = useRef<ISeriesApi<'Line'>[]>([])
  const volRef = useRef<ISeriesApi<'Histogram'> | null>(null)
  const markersRef = useRef<ISeriesMarkersPluginApi<Time> | null>(null)
  const dataRef = useRef<KlineData>(data)
  const indexRef = useRef<Map<string, number>>(new Map())
  const onReachLeftRef = useRef(onReachLeft)
  const suppressReachRef = useRef(false)
  const initializedRangeRef = useRef(false)
  const prevFirstKeyRef = useRef('')
  const prevLenRef = useRef(0)

  onReachLeftRef.current = onReachLeft

  const hasCandle = !!(data.open && data.high && data.low)
  const hasVolume = !!data.volume
  const hasTimes = !!data.times
  const lineCount = data.lines.length
  const lineColors = data.lines.map((l) => l.color).join(',')
  const digits = data.digits ?? 3
  const chartKey = `${seriesKey ?? data.title}|${theme}|${hasCandle ? 1 : 0}|${hasVolume ? 1 : 0}|${hasTimes ? 1 : 0}|${lineCount}|${lineColors}|${digits}`

  // 1. 图表实例仅在标的/周期/主题/结构变化时重建；加载更早数据时不销毁图表
  useEffect(() => {
    const el = box.current
    if (!el) return
    const ink = cssVar('--ink-2'), line = cssVar('--chart-grid') || cssVar('--line')
    const chart: IChartApi = createChart(el, {
      autoSize: true,
      layout: {
        background: { type: ColorType.Solid, color: 'transparent' },
        textColor: ink,
        fontSize: 12,
        panes: { separatorColor: line, separatorHoverColor: line },
      },
      grid: { vertLines: { color: line }, horzLines: { color: line } },
      crosshair: { mode: CrosshairMode.Normal },
      rightPriceScale: { borderColor: line, scaleMargins: { top: 0.1, bottom: 0.08 } },
      timeScale: { borderColor: line, rightOffset: 5, timeVisible: hasTimes, secondsVisible: false },
      localization: { locale: 'zh-CN', dateFormat: 'yyyy-MM-dd' },
    })

    const priceFormat = { type: 'price' as const, precision: digits, minMove: 10 ** -digits }
    const mainSeries = hasCandle
      ? chart.addSeries(CandlestickSeries, {
          upColor: UP, downColor: DOWN, borderUpColor: UP, borderDownColor: DOWN, wickUpColor: UP, wickDownColor: DOWN,
          priceLineVisible: false, priceFormat,
        }, 0)
      : chart.addSeries(LineSeries, { color: cssVar('--accent'), lineWidth: 2, priceLineVisible: false, priceFormat }, 0)

    const lines = data.lines.map((l) =>
      chart.addSeries(LineSeries, { color: l.color, lineWidth: 1, priceLineVisible: false, lastValueVisible: false, crosshairMarkerVisible: false }, 0),
    )

    let vol: ISeriesApi<'Histogram'> | null = null
    if (hasVolume) {
      vol = chart.addSeries(HistogramSeries, { priceFormat: { type: 'volume' }, priceLineVisible: false, lastValueVisible: false }, 1)
      chart.panes()[1]?.setStretchFactor(0.28)
    }

    chartRef.current = chart
    mainRef.current = mainSeries
    lineRefs.current = lines
    volRef.current = vol
    markersRef.current = null
    initializedRangeRef.current = false
    prevFirstKeyRef.current = ''
    prevLenRef.current = 0

    const onMove = (p: MouseEventParams) => {
      const d = dataRef.current
      if (!d.dates.length) return
      const i = p.time === undefined ? d.dates.length - 1 : indexRef.current.get(String(p.time))
      if (i !== undefined && i >= 0 && i < d.dates.length) setLegend(legendAt(d, i))
    }
    const onRangeChange = (range: LogicalRange | null) => {
      if (suppressReachRef.current || !range) return
      if (range.from < 40) {
        onReachLeftRef.current?.()
      }
    }
    chart.subscribeCrosshairMove(onMove)
    chart.timeScale().subscribeVisibleLogicalRangeChange(onRangeChange)

    return () => {
      chart.unsubscribeCrosshairMove(onMove)
      chart.timeScale().unsubscribeVisibleLogicalRangeChange(onRangeChange)
      chart.remove()
      chartRef.current = null
      mainRef.current = null
      lineRefs.current = []
      volRef.current = null
      markersRef.current = null
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [chartKey])

  // 2. 数据更新原地写入，向左追加更早历史时精准平移逻辑视口，保持画面零跳动
  useEffect(() => {
    const chart = chartRef.current
    const mainSeries = mainRef.current
    if (!chart || !mainSeries || data.dates.length === 0) return

    const tz = -new Date().getTimezoneOffset() * 60
    const { times, open, high, low, volume } = data
    const t = (i: number) => (times ? times[i] + tz : data.dates[i]) as Time
    const n = data.dates.length
    const newFirstKey = String(t(0))
    const prevFirstKey = prevFirstKeyRef.current
    const prevLen = prevLenRef.current
    const prevRange = initializedRangeRef.current ? chart.timeScale().getVisibleLogicalRange() : null

    suppressReachRef.current = true
    try {
      if (open && high && low) {
        ;(mainSeries as ISeriesApi<'Candlestick'>).setData(
          data.dates.map((_, i) => {
            const o = open[i], h = high[i], l = low[i]
            return o === null || h === null || l === null ? { time: t(i) } : { time: t(i), open: o, high: h, low: l, close: data.close[i] }
          }),
        )
      } else {
        ;(mainSeries as ISeriesApi<'Line'>).setData(data.dates.map((_, i) => ({ time: t(i), value: data.close[i] })))
      }

      if (!times) {
        const dateSet = new Set(data.dates)
        const ms: SeriesMarker<Time>[] = (data.markers ?? [])
          .filter((m) => dateSet.has(m.date))
          .slice()
          .sort((a, b) => a.date.localeCompare(b.date))
          .map((m) => ({
            time: m.date as Time,
            position: m.side === 'buy' ? 'belowBar' : 'aboveBar',
            color: m.side === 'buy' ? UP : DOWN,
            shape: m.side === 'buy' ? 'arrowUp' : 'arrowDown',
            text: m.text,
            size: 1.2,
          }))
        if (markersRef.current) {
          markersRef.current.setMarkers(ms)
        } else if (ms.length > 0) {
          markersRef.current = createSeriesMarkers(mainSeries, ms)
        }
      }

      data.lines.forEach((l, idx) => {
        const s = lineRefs.current[idx]
        if (s) s.setData(l.data.map((v, i) => (v === null ? { time: t(i) } : { time: t(i), value: v })))
      })

      if (volume && volRef.current) {
        volRef.current.setData(
          volume.map((v, i) =>
            v === null
              ? { time: t(i) }
              : { time: t(i), value: v, color: data.close[i] >= (open?.[i] ?? data.close[i]) ? UP : DOWN },
          ),
        )
      }

      const idxMap = new Map<string, number>()
      for (let i = 0; i < n; i++) idxMap.set(String(t(i)), i)
      indexRef.current = idxMap
      dataRef.current = data

      if (!initializedRangeRef.current) {
        chart.timeScale().setVisibleLogicalRange({ from: Math.max(0, n - 250), to: n + 5 })
        initializedRangeRef.current = true
      } else if (prevRange && prevFirstKey && newFirstKey !== prevFirstKey) {
        // 左侧追加更早历史：平移逻辑视口保持画面不动
        const shiftedIdx = idxMap.get(prevFirstKey)
        const shift = shiftedIdx !== undefined ? shiftedIdx : Math.max(0, n - prevLen)
        if (shift > 0) {
          chart.timeScale().setVisibleLogicalRange({ from: prevRange.from + shift, to: prevRange.to + shift })
        }
      } else if (prevRange && n > prevLen && prevFirstKey === newFirstKey) {
        // 右侧追加实时新 K 线：若用户正停留在最右侧则自动跟随，若在回看历史则保持不动
        const added = n - prevLen
        const atRightEdge = prevRange.to >= prevLen - 2
        if (atRightEdge) {
          chart.timeScale().setVisibleLogicalRange({ from: prevRange.from + added, to: prevRange.to + added })
        } else {
          chart.timeScale().setVisibleLogicalRange(prevRange)
        }
      } else if (prevRange) {
        chart.timeScale().setVisibleLogicalRange(prevRange)
      }

      prevFirstKeyRef.current = newFirstKey
      prevLenRef.current = n
      setLegend(legendAt(data, n - 1))
    } finally {
      // 延迟一帧释放，避免 setVisibleLogicalRange 触发的回调误判为用户拖动
      requestAnimationFrame(() => {
        suppressReachRef.current = false
      })
    }
  }, [data, chartKey])

  const barH = 30
  return (
    <div className="flex flex-col" style={{ height }}>
      {/* 独立顶部 OHLCV 信息条，避免遮挡 K 线顶部价格刻度 */}
      {legend && (
        <div className="flex min-h-[30px] flex-wrap items-center gap-x-3 gap-y-1 border-b border-[var(--line)] bg-[var(--bg-subtle)]/60 px-3 py-1 text-xs mono">
          <span className="font-medium text-[var(--ink)]">{legend.date}</span>
          <span className="muted">{data.title}</span>
          {legend.o !== undefined && (
            <span className="text-[var(--ink-2)]">
              开 <strong className="text-[var(--ink)]">{fmt(legend.o, data.digits)}</strong>{' '}
              高 <strong className="up">{fmt(legend.h, data.digits)}</strong>{' '}
              低 <strong className="down">{fmt(legend.l, data.digits)}</strong>
            </span>
          )}
          <span className="text-[var(--ink-2)]">
            收 <strong className="text-[var(--ink)]">{fmt(legend.c, data.digits)}</strong>
          </span>
          {legend.lines.map((x) => (
            <span key={x.name} style={{ color: x.color }}>
              {x.name} {fmt(x.v, data.digits)}
            </span>
          ))}
          {legend.v !== undefined && <span className="muted">量 {fmtVol(legend.v, data.volUnit)}</span>}
        </div>
      )}
      <div className="relative flex-1" style={{ minHeight: Math.max(200, height - barH) }}>
        {loadingMore && (
          <div className="pointer-events-none absolute top-2 left-3 z-10 inline-flex items-center gap-1.5 rounded-full border border-[var(--line-strong)] bg-[var(--panel)]/90 px-2.5 py-1 text-[11px] text-[var(--ink-2)] shadow-sm backdrop-blur-sm">
            <span className="h-2 w-2 animate-ping rounded-full bg-[var(--accent)]" />
            正在加载更早历史…
          </div>
        )}
        <div ref={box} className="absolute inset-0 px-2 pb-1" />
      </div>
    </div>
  )
}
