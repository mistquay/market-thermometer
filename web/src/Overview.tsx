import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  AlertTriangle,
  ArrowDownRight,
  ArrowRight,
  ArrowUpRight,
  ChevronDown,
  ChevronRight,
  Compass,
  Flame,
  Lightbulb,
  Minus,
  Radio,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Thermometer,
  TrendingUp,
  Wallet,
} from 'lucide-react'
import { api, type DayScore, type MarketBreadth, type Num, type Overview as OverviewData, type RadarResp, type SectorETFRow } from './api'
import ResearchBrief from './ResearchBrief'
import EChart, { cssVar, type EChartsOption } from './EChart'
import ERPChart from './ERPChart'
import { EVENT_TEXT, fmt, humanizeReason, PHASE_HINT, PHASE_TEXT, TIER_COLOR, TIER_SHORT, TIER_TEXT, VALUATION_ANCHORS, zoneOf } from './temperature'
import { useTheme } from './theme'
import MarketBreadthPanel from './MarketBreadth'

type GaugeZone = { from: number; to: number; color: string; label?: string }

function GaugeMeter({
  value,
  prev,
  color,
  zones,
  marks,
}: {
  value: Num
  prev: Num
  color: string
  zones: GaugeZone[]
  marks: number[]
}) {
  const clamped = value !== null ? Math.min(100, Math.max(0, value)) : null
  const cx = 140
  const cy = 122
  const r = 92
  const strokeW = 13

  const polar = (v: number, rad = r) => {
    const radAngle = Math.PI * (1 - v / 100)
    return { x: cx + rad * Math.cos(radAngle), y: cy - rad * Math.sin(radAngle) }
  }

  const arcPath = (from: number, to: number) => {
    const gap = 0.7
    const a = Math.min(to, from + (from === 0 ? 0 : gap))
    const b = Math.max(a, to - (to === 100 ? 0 : gap))
    const p1 = polar(a)
    const p2 = polar(b)
    return `M ${p1.x.toFixed(2)} ${p1.y.toFixed(2)} A ${r} ${r} 0 0 1 ${p2.x.toFixed(2)} ${p2.y.toFixed(2)}`
  }

  const needle = clamped !== null ? polar(clamped, r) : null
  const needleTip = clamped !== null ? polar(clamped, r - 18) : null

  return (
    <div className="relative mx-auto flex w-full max-w-[300px] flex-col items-center pt-1">
      <svg viewBox="0 0 280 148" className="h-[144px] w-full overflow-visible" aria-hidden>
        <path
          d={`M ${cx - r} ${cy} A ${r} ${r} 0 0 1 ${cx + r} ${cy}`}
          fill="none"
          stroke="var(--line)"
          strokeWidth={strokeW}
          strokeLinecap="round"
        />
        {zones.map((z) => (
          <path
            key={`${z.from}-${z.to}`}
            d={arcPath(z.from, z.to)}
            fill="none"
            stroke={z.color}
            strokeWidth={strokeW}
            strokeLinecap="butt"
            opacity={0.85}
          />
        ))}
        {[0, ...marks, 100].map((m) => {
          const pIn = polar(m, r - strokeW / 2 - 3)
          const pOut = polar(m, r + strokeW / 2 + 2)
          const pLbl = polar(m, r + strokeW / 2 + 13)
          return (
            <g key={m}>
              <line
                x1={pIn.x}
                y1={pIn.y}
                x2={pOut.x}
                y2={pOut.y}
                stroke="var(--line-strong)"
                strokeWidth={m === 0 || m === 100 ? 1 : 1.5}
              />
              <text
                x={pLbl.x}
                y={pLbl.y + 3}
                textAnchor="middle"
                fill="var(--ink-3)"
                fontSize="10"
                className="mono"
              >
                {m}
              </text>
            </g>
          )
        })}
        {needle && needleTip && (
          <g>
            <line
              x1={needleTip.x}
              y1={needleTip.y}
              x2={needle.x}
              y2={needle.y}
              stroke={color}
              strokeWidth={3}
              strokeLinecap="round"
            />
            <circle
              cx={needle.x}
              cy={needle.y}
              r={7.5}
              fill={color}
              stroke="var(--panel)"
              strokeWidth={3}
              style={{ filter: `drop-shadow(0 0 6px ${color})` }}
            />
          </g>
        )}
      </svg>

      <div className="-mt-[68px] flex flex-col items-center">
        <span className="text-[42px] leading-none font-bold tracking-tight mono" style={{ color }}>
          {fmt(value)}°
        </span>
        <div className="mt-1.5">
          <Delta cur={value} prev={prev} />
        </div>
      </div>
    </div>
  )
}

function Delta({ cur, prev }: { cur: Num; prev: Num }) {
  if (cur === null || prev === null) return null
  const d = cur - prev
  if (Math.abs(d) < 0.05) {
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-[var(--panel-2)] px-2 py-0.5 text-xs text-[var(--ink-2)] mono">
        <Minus className="h-3 w-3" />
        较前日持平
      </span>
    )
  }
  const up = d > 0
  return (
    <span
      className={`inline-flex items-center gap-0.5 rounded-full px-2 py-0.5 text-xs font-medium mono ${
        up
          ? 'bg-[color-mix(in_srgb,var(--t-hot-2)_14%,transparent)] text-[var(--t-hot-2)]'
          : 'bg-[color-mix(in_srgb,var(--t-cold-2)_14%,transparent)] text-[var(--t-cold-2)]'
      }`}
    >
      {up ? <ArrowUpRight className="h-3.5 w-3.5" /> : <ArrowDownRight className="h-3.5 w-3.5" />}
      {up ? '+' : ''}
      {d.toFixed(1)}
      <span className="ml-0.5 text-[10px] opacity-80">较前日</span>
    </span>
  )
}

type Dim = { name: string; code: string; score: Num; weight: number; raw: string; enabled: boolean; hint: string }

function dims(d: DayScore, weights: number[]): Dim[] {
  return [
    {
      name: '资金交投热度',
      code: '热度',
      score: d.t[0],
      weight: weights[0] ?? 0,
      enabled: weights[0] > 0,
      raw: `换手率 ${fmt(d.heat, 2, '%')}`,
      hint: '全市场成交活跃度相对近 3 年的分位位置',
    },
    {
      name: '两融杠杆情绪',
      code: '杠杆',
      score: d.t[1],
      weight: weights[1] ?? 0,
      enabled: weights[1] > 0,
      raw: `融资买入占比 ${fmt(d.leverage, 1, '%')}`,
      hint: '融资资金追涨意愿，越低说明散户杠杆越谨慎',
    },
    {
      name: '个股赚钱效应（广度）',
      code: '广度',
      score: d.t[2],
      weight: weights[2] ?? 0,
      enabled: weights[2] > 0,
      raw: `站上半年/年线 ${fmt(d.breadth, 1, '%')}`,
      hint: '全市场站上自身 200 日均线的股票比例',
    },
    {
      name: '指数价格趋势',
      code: '动量',
      score: d.t[3],
      weight: weights[3] ?? 0,
      enabled: weights[3] > 0,
      raw: `日 RSI ${fmt(d.rsiD, 0)} / 周 RSI ${fmt(d.rsiW, 0)}`,
      hint: '日线与周线强弱指标综合得分',
    },
  ]
}

function OverviewSkeleton() {
  return (
    <div className="page animate-pulse">
      <div className="h-28 rounded-2xl border border-[var(--line)] bg-[var(--panel)]" />
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div className="h-60 rounded-xl border border-[var(--line)] bg-[var(--panel)]" />
        <div className="h-60 rounded-xl border border-[var(--line)] bg-[var(--panel)]" />
      </div>
      <div className="h-36 rounded-xl border border-[var(--line)] bg-[var(--panel)]" />
    </div>
  )
}

export default function Overview() {
  const [data, setData] = useState<OverviewData | null>(null)
  const [radar, setRadar] = useState<RadarResp | null>(null)
  const [sectors, setSectors] = useState<{ asOf: string; items: SectorETFRow[] } | null>(null)
  const [breadth, setBreadth] = useState<MarketBreadth>()
  const [breadthError, setBreadthError] = useState('')
  const [radarBusy, setRadarBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [syncError, setSyncError] = useState('')
  const [proOpen, setProOpen] = useState(false)
  const [erpOpen, setERPOpen] = useState(false)
  const [error, setError] = useState('')
  const { theme } = useTheme()
  const overviewRequest = useRef(0)

  const loadRadar = useCallback((refresh = false) => {
    setRadarBusy(true)
    api
      .radar(refresh)
      .then(setRadar, () => {})
      .finally(() => setRadarBusy(false))
  }, [])

  const loadOverview = useCallback(() => {
    const request = ++overviewRequest.current
    api.overview().then((result) => {
      if (request !== overviewRequest.current) return
      setData(result)
      setError('')
    }, (e: Error) => {
      if (request === overviewRequest.current) setError(e.message)
    })
  }, [])

  const reloadAll = useCallback((refreshRadar = false) => {
    loadOverview()
    api.sectorETFs().then(setSectors, () => {})
    api.marketBreadth().then((result) => { setBreadth(result); setBreadthError('') }, (e: Error) => setBreadthError(e.message))
    loadRadar(refreshRadar)
  }, [loadOverview, loadRadar])

  useEffect(() => {
    reloadAll(false)
    let active = true
    let timer: ReturnType<typeof window.setTimeout>
    let watching = 0
    let scored = false
    const watchStartup = async (remaining: number) => {
      try {
        const job = await api.currentJob()
        if (!active) return
        if (job?.kind === 'sync-fast' && job.state === 'running') {
          watching = job.id
          if (job.phase === 'watchlist' && !scored) {
            scored = true
            loadOverview()
          }
        } else if (watching || job?.kind === 'sync-fast') {
          reloadAll(false)
          return
        }
        if (remaining > 0) timer = window.setTimeout(() => void watchStartup(remaining - 1), 800)
      } catch {
        // 首页数据的请求独立处理错误。
      }
    }
    timer = window.setTimeout(() => void watchStartup(12), 800)
    return () => {
      active = false
      window.clearTimeout(timer)
    }
  }, [loadOverview, reloadAll])

  const quickSyncToday = async () => {
    if (syncing) return
    setSyncing(true)
    try {
      setSyncError('')
      const started = await api.startSyncFast()
      for (let i = 0; i < 30; i++) {
        await new Promise((r) => setTimeout(r, 600))
        const j = await api.currentJob()
        if (j?.id === started.id && j.state === 'failed') setSyncError('同步失败，请在数据同步页查看任务日志。')
        if (j?.id === started.id && j.state === 'partial') setSyncError('部分数据未能更新，请在数据同步页查看任务日志。')
        if (!j || j.id !== started.id || j.state !== 'running') break
      }
      reloadAll(true)
    } catch (e) {
      setSyncError(e instanceof Error ? e.message : String(e))
    } finally {
      setSyncing(false)
    }
  }

  const radarOption = useMemo<EChartsOption | null>(() => {
    if (!radar?.items?.length) return null
    const valid = radar.items.filter((x) => !x.error && x.pePct10Y !== null && x.ma200Dist !== null)
    if (valid.length === 0) return null
    const ink = cssVar('--ink-2')
    const inkMain = cssVar('--ink')
    const line = cssVar('--chart-grid') || cssVar('--line')
    const cold = cssVar('--t-cold-2')
    const hot = cssVar('--t-hot-2')
    const accent = cssVar('--accent')
    const pts = valid.map((x) => {
      const pct10 = x.pePct10Y!
      const dist = +(x.ma200Dist! * 100).toFixed(1)
      const erp = x.erp ?? 3
      const color = pct10 <= 30 ? cold : pct10 >= 70 ? hot : accent
      return {
        name: x.name,
        value: [+pct10.toFixed(1), dist, +erp.toFixed(2), x.pe ?? 0, x.pePct5Y ?? 0, (x.ret60d ?? 0) * 100],
        symbolSize: Math.max(14, Math.min(34, 12 + Math.max(0, erp) * 2.4)),
        itemStyle: { color, opacity: 0.86, borderColor: cssVar('--panel'), borderWidth: 2 },
        label: { position: x.isTR ? ('bottom' as const) : ('top' as const) },
      }
    })
    const yVals = pts.map((p) => p.value[1])
    const yMin = Math.min(-10, Math.floor((Math.min(...yVals) - 6) / 5) * 5)
    const yMax = Math.max(10, Math.ceil((Math.max(...yVals) + 6) / 5) * 5)

    return {
      animation: false,
      grid: { left: 52, right: 26, top: 28, bottom: 42 },
      tooltip: {
        trigger: 'item',
        backgroundColor: cssVar('--tooltip-bg') || cssVar('--panel'),
        borderColor: cssVar('--tooltip-border') || cssVar('--line-strong'),
        borderWidth: 1,
        textStyle: { color: inkMain, fontSize: 12 },
        formatter: (p: unknown) => {
          const d = p as { name: string; value: number[] }
          return [
            `<strong>${d.name}</strong>`,
            `10年 PE 分位：<b>${d.value[0]}%</b>（5年 ${d.value[4].toFixed(0)}%）`,
            `距 MA200：<b>${d.value[1] >= 0 ? '+' : ''}${d.value[1]}%</b>`,
            `PE(TTM)：${d.value[3].toFixed(2)} · 股债利差：${d.value[2].toFixed(2)}%`,
            `60日涨跌：${d.value[5] >= 0 ? '+' : ''}${d.value[5].toFixed(1)}%`,
          ].join('<br/>')
        },
      },
      xAxis: {
        type: 'value',
        name: '10年估值分位（越左越便宜）',
        nameLocation: 'middle',
        nameGap: 24,
        nameTextStyle: { color: ink, fontSize: 11 },
        min: 0,
        max: 100,
        splitLine: { lineStyle: { color: line, type: 'dashed' } },
        axisLabel: { color: ink, fontSize: 11, formatter: (v: number) => `${v}%` },
      },
      yAxis: {
        type: 'value',
        name: '距 200日均线 (%)',
        nameTextStyle: { color: ink, fontSize: 11 },
        min: yMin,
        max: yMax,
        splitLine: { lineStyle: { color: line, type: 'dashed' } },
        axisLabel: { color: ink, fontSize: 11, formatter: (v: number) => `${v > 0 ? '+' : ''}${v}%` },
      },
      series: [
        {
          type: 'scatter',
          data: pts,
          label: { show: true, formatter: '{b}', position: 'top', distance: 5, color: inkMain, fontSize: 11, fontWeight: 500 },
          markArea: {
            silent: true,
            data: [
              [{ xAxis: 0, itemStyle: { color: cssVar('--t-cold-bg') } }, { xAxis: 30 }],
              [{ xAxis: 70, itemStyle: { color: cssVar('--t-hot-bg') } }, { xAxis: 100 }],
            ],
          },
          markLine: {
            silent: true,
            symbol: 'none',
            lineStyle: { color: cssVar('--line-strong'), type: 'dashed', width: 1 },
            label: { color: cssVar('--ink-3'), fontSize: 10 },
            data: [
              { xAxis: 30, label: { formatter: '低估区 30%', position: 'insideEndTop' } },
              { xAxis: 70, label: { formatter: '高估区 70%', position: 'insideEndTop' } },
              { yAxis: 0, label: { formatter: 'MA200 均线', position: 'insideEndTop' } },
            ],
          },
        },
      ],
    }
  }, [radar, theme])

  const chartOption = useMemo<EChartsOption | null>(() => {
    if (!data?.recent?.length) return null
    const ink = cssVar('--ink-2')
    const inkMain = cssVar('--ink')
    const line = cssVar('--chart-grid') || cssVar('--line')
    const accent = cssVar('--accent')
    const tooltipBg = cssVar('--tooltip-bg') || cssVar('--panel')
    const tooltipBorder = cssVar('--tooltip-border') || cssVar('--line-strong')

    return {
      animation: false,
      grid: { left: 42, right: 58, top: 34, bottom: 28 },
      tooltip: {
        trigger: 'axis',
        backgroundColor: tooltipBg,
        borderColor: tooltipBorder,
        borderWidth: 1,
        textStyle: { color: inkMain, fontSize: 12 },
      },
      legend: { top: 0, right: 0, textStyle: { color: ink, fontSize: 12 }, itemWidth: 14, itemHeight: 3 },
      xAxis: {
        type: 'category',
        data: data.recent.map((r) => r.date),
        boundaryGap: false,
        axisLine: { lineStyle: { color: line } },
        axisTick: { show: false },
        axisLabel: { color: ink, fontSize: 11 },
      },
      yAxis: [
        {
          type: 'value',
          min: 0,
          max: 100,
          interval: 20,
          splitLine: { lineStyle: { color: line, type: 'dashed' } },
          axisLabel: { color: ink, fontSize: 11, formatter: (v: number) => `${v}°` },
        },
        {
          type: 'value',
          scale: true,
          splitLine: { show: false },
          axisLabel: { color: ink, fontSize: 11 },
        },
      ],
      series: [
        {
          name: '市场温度',
          type: 'line',
          showSymbol: false,
          smooth: 0.15,
          data: data.recent.map((r) => r.tS),
          lineStyle: { width: 2.2, color: accent },
          itemStyle: { color: accent },
          areaStyle: {
            color: {
              type: 'linear',
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: theme === 'dark' ? 'rgba(59, 130, 246, 0.24)' : 'rgba(37, 99, 235, 0.16)' },
                { offset: 1, color: 'rgba(59, 130, 246, 0.00)' },
              ],
            },
          },
          markArea: {
            silent: true,
            data: [
              [{ yAxis: 0, itemStyle: { color: cssVar('--t-cold-bg') } }, { yAxis: 20 }],
              [{ yAxis: 80, itemStyle: { color: cssVar('--t-hot-bg') } }, { yAxis: 100 }],
            ],
          },
        },
        {
          name: `${data.index} 收盘`,
          type: 'line',
          yAxisIndex: 1,
          showSymbol: false,
          data: data.recent.map((r) => r.close),
          lineStyle: { width: 1.4, color: ink, opacity: 0.75 },
          itemStyle: { color: ink },
        },
      ],
    }
  }, [data, theme])

  if (error) return <div className="error" role="alert">{error}</div>
  if (!data) return <OverviewSkeleton />
  const d = data.last
  if (!d) {
    return (
      <div className="page">
        <div className="page-head">
          <div>
            <h1>今日市场</h1>
            <p className="sub">首次启动尚未拉取行情数据，同步完成后即可生成今日温度与仓位结论。</p>
          </div>
        </div>
        <div className="panel flex flex-col items-center justify-center gap-4 py-16 text-center">
          <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-[var(--accent-soft)] text-[var(--accent)]">
            <Sparkles className="h-6 w-6" />
          </span>
          <div>
            <div className="text-base font-semibold text-[var(--ink)]">只需一步：同步核心指数与市场指标</div>
            <p className="mt-1 mb-0 text-xs text-[var(--ink-2)]">同步核心指数与市场指标后，首页会显示温度和仓位参考。</p>
          </div>
          <button type="button" className="btn btn-primary" disabled={syncing} onClick={quickSyncToday}>
            {syncing ? '正在同步…' : '刷新首页与自选（极速）'}
          </button>
          {syncError && <p className="error" role="alert">{syncError}</p>}
        </div>
        <MarketBreadthPanel data={breadth} error={breadthError} />
        <ResearchBrief />
      </div>
    )
  }

  const p = data.params
  const valuationMode = p.valuationMode ?? 'erp'
  const zone = zoneOf(d.tS)
  const tierColor = TIER_COLOR[d.tier] ?? 'var(--ink-2)'
  const dimList = dims(d, p.weights)
  const posBasePct = data.position ? Math.round(data.position.base * 100) : 0
  const posOverlayPct = data.position ? Math.round(data.position.overlay * 100) : 0
  const posFinalPct = data.position ? Math.round(data.position.weight * 100) : 0

  return (
    <div className="page">
      {/* 顶栏标题 + 一站式子视图切换（不占左侧栏空间） */}
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="m-0">今日市场 · 大盘温度计</h1>
            <span className="rounded-md border border-[var(--line-strong)] bg-[var(--panel)] px-2 py-0.5 text-xs font-medium text-[var(--ink-2)] mono">
              {data.index} · {d.close?.toLocaleString('zh-CN', { minimumFractionDigits: 2 })}
            </span>
            <span className="text-xs text-[var(--ink-3)] mono">数据截至 {d.date}</span>
            <button
              type="button"
              className="btn btn-ghost h-7 px-2.5 text-xs"
              disabled={syncing}
              onClick={quickSyncToday}
              title="更新大盘温度、自选、模拟盘标的和核心 ETF"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${syncing ? 'animate-spin' : ''}`} />
              {syncing ? '正在同步…' : '刷新首页与自选（极速）'}
            </button>
          </div>
        </div>
        <div className="seg">
          <a href="#/overview" className="on px-3 py-1.5 text-xs font-medium no-underline text-[var(--accent)]">今日市场</a>
          <a href="#/history" className="px-3 py-1.5 text-xs no-underline text-[var(--ink-2)] hover:text-[var(--ink)]">历史走势</a>
          <a href="#/signals" className="px-3 py-1.5 text-xs no-underline text-[var(--ink-2)] hover:text-[var(--ink)]">择时信号</a>
        </div>
      </div>

      {syncError && <p className="error" role="alert">{syncError}</p>}

      {d.degraded && (
        <div className="notice flex items-center gap-2.5" role="status">
          <AlertTriangle className="h-4 w-4 shrink-0" />
          <span>今日有 1 个辅助指标尚未披露，当前温度已按其余指标平滑估算，不影响长期参考。</span>
        </div>
      )}

      {/* 3 秒看懂：傻瓜化核心结论大卡片 */}
      <section className="panel relative overflow-hidden p-5">
        <div
          className="pointer-events-none absolute inset-x-0 top-0 h-[3px]"
          style={{ background: 'linear-gradient(90deg, var(--t-cold-2) 0%, var(--accent) 50%, var(--t-hot-2) 100%)' }}
          aria-hidden
        />
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-[1.2fr_1fr]">
          <div className="space-y-3">
            <div className="flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center gap-1.5 rounded-full bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-semibold text-[var(--accent)]">
                <Lightbulb className="h-3.5 w-3.5" />
                今日一句话结论
              </span>
              {zone && (
                <span
                  className="tag"
                  style={{ color: zone.color, background: `color-mix(in srgb, ${zone.color} 14%, transparent)` }}
                >
                  情绪：{zone.label}（{fmt(d.tS)}°）
                </span>
              )}
              {d.tier && (
                <span
                  className="tag"
                  style={{ color: tierColor, background: `color-mix(in srgb, ${tierColor} 14%, transparent)` }}
                >
                  估值：{TIER_TEXT[d.tier]}
                </span>
              )}
            </div>

            <div className="text-base leading-relaxed font-semibold text-[var(--ink)]">
              {zone?.advice ?? '等待市场数据完善。'}
            </div>

            <p className="m-0 text-xs leading-relaxed text-[var(--ink-2)]">
              <strong className="text-[var(--ink)]">择时阶段（{PHASE_TEXT[data.phase ?? 'IDLE'] ?? '平稳观望'}）：</strong>
              {PHASE_HINT[data.phase ?? 'IDLE'] ?? PHASE_HINT.IDLE}
            </p>
          </div>

          {/* 右侧：参考仓位水位卡 */}
          {data.position && (
            <div className="flex flex-col justify-between rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4">
              <div className="flex items-center justify-between">
                <span className="flex items-center gap-1.5 text-xs font-semibold text-[var(--ink-2)]">
                  <ShieldCheck className="h-4 w-4 text-[var(--accent)]" />
                  当前模型参考总仓位
                </span>
                <span className="text-2xl font-bold tracking-tight text-[var(--accent)] mono">{posFinalPct}%</span>
              </div>
              <div className="my-2.5 flex h-3 w-full overflow-hidden rounded-full border border-[var(--line)] bg-[var(--panel)]">
                <div
                  className="h-full transition-all duration-300"
                  style={{ width: `${Math.min(posFinalPct, posBasePct)}%`, background: tierColor }}
                  title={`估值底仓 ${posBasePct}%`}
                />
                {posOverlayPct > 0 && (
                  <div
                    className="h-full transition-all duration-300"
                    style={{ width: `${Math.max(0, posFinalPct - posBasePct)}%`, background: 'var(--accent)' }}
                    title={`择时信号加仓 +${posOverlayPct}%`}
                  />
                )}
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--ink-2)]">
                <span>
                  {TIER_TEXT[data.position.tier] ?? '合理'}底仓 <strong className="mono text-[var(--ink)]">{posBasePct}%</strong>
                </span>
                <span>
                  温度信号调节{' '}
                  <strong className={`mono ${posOverlayPct > 0 ? 'text-[var(--accent)]' : posOverlayPct < 0 ? 'val-hot' : ''}`}>
                    {posOverlayPct >= 0 ? `+${posOverlayPct}%` : `${posOverlayPct}%`}
                  </strong>
                </span>
                <span>
                  现金留存 <strong className="mono text-[var(--ink)]">{Math.max(0, 100 - posFinalPct)}%</strong>
                </span>
              </div>
              <div className="mt-3 flex items-center justify-between border-t border-[var(--line)] pt-2.5">
                <span className="text-[11px] text-[var(--ink-3)]">将此目标仓位带入模拟盘测算应买/应卖股数</span>
                <a href="#/sim?action=rebalance" className="inline-flex items-center gap-1 text-xs font-semibold text-[var(--accent)] no-underline hover:underline">
                  <Wallet className="h-3.5 w-3.5" />
                  一键跟单调仓 →
                </a>
              </div>
            </div>
          )}
        </div>
      </section>

      {/* 温度计与估值双半圆仪表盘 */}
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <section className="panel relative overflow-hidden p-5">
          <div className="pointer-events-none absolute inset-x-0 top-0 h-[2px]" style={{ background: zone?.color ?? 'var(--accent)' }} aria-hidden />
          <div className="flex items-center justify-between">
            <span className="flex items-center gap-1.5 text-xs font-semibold text-[var(--ink-2)]">
              <Thermometer className="h-3.5 w-3.5 text-[var(--accent)]" />
              短期市场情绪温度（0°冰点 ~ 100°过热）
            </span>
            {zone && (
              <span className="tag" style={{ color: zone.color, background: `color-mix(in srgb, ${zone.color} 14%, transparent)` }}>
                {zone.label}
              </span>
            )}
          </div>

          <GaugeMeter
            value={d.tS}
            prev={data.prev?.tS ?? null}
            color={zone?.color ?? 'var(--ink-2)'}
            marks={[20, 35, 70, 80]}
            zones={[
              { from: 0, to: 20, color: 'var(--t-cold-2)' },
              { from: 20, to: 35, color: 'var(--t-cold-1)' },
              { from: 35, to: 70, color: 'var(--t-neutral)' },
              { from: 70, to: 80, color: 'var(--t-hot-1)' },
              { from: 80, to: 100, color: 'var(--t-hot-2)' },
            ]}
          />

          <p className="mt-3 mb-0 text-center text-xs leading-relaxed text-[var(--ink-2)]">
            ≤20° 极寒冰点（机会区） · ≥80° 极度过热（风险区）
          </p>
        </section>

        <section className="panel relative overflow-hidden p-5">
          <div className="pointer-events-none absolute inset-x-0 top-0 h-[2px]" style={{ background: tierColor }} aria-hidden />
          <div className="flex items-center justify-between">
            <span className="flex items-center gap-1.5 text-xs font-semibold text-[var(--ink-2)]">
              <TrendingUp className="h-3.5 w-3.5 text-[var(--accent)]" />
              估值水位 · {VALUATION_ANCHORS[valuationMode]}
            </span>
            {d.tier && (
              <span className="tag" style={{ color: tierColor, background: `color-mix(in srgb, ${tierColor} 14%, transparent)` }}>
                {TIER_TEXT[d.tier]}
              </span>
            )}
          </div>

          <GaugeMeter
            value={d.v}
            prev={data.prev?.v ?? null}
            color={tierColor}
            marks={[p.cheapBelow, p.expensiveAbove]}
            zones={[
              { from: 0, to: p.cheapBelow, color: 'var(--t-cold-2)' },
              { from: p.cheapBelow, to: p.expensiveAbove, color: 'var(--t-neutral)' },
              { from: p.expensiveAbove, to: 100, color: 'var(--t-hot-2)' },
            ]}
          />

          <div className="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--ink-2)]">
            <span>{valuationMode === 'neutral' ? '估值档固定为合理' : `≤${p.cheapBelow} 便宜 · ≥${p.expensiveAbove} 偏贵`}</span>
            <button type="button" className="btn btn-ghost" aria-expanded={erpOpen} aria-controls="overview-erp" onClick={() => setERPOpen(!erpOpen)}>
              股债性价比 {fmt(d.erp === null ? null : d.erp * 100, 2, '%')}{erpOpen ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
            </button>
          </div>
        </section>
      </div>

      {erpOpen && <ERPChart id="overview-erp" />}

      {/* 最近信号动态 */}
      <section className="panel grid grid-cols-1 gap-5 p-5 md:grid-cols-[230px_1fr]">
        <div className="flex flex-col justify-between gap-2 md:border-r md:border-[var(--line)] md:pr-5">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--ink-2)]">
            <Radio className="h-3.5 w-3.5 text-[var(--accent)]" />
            最近择时动态
          </div>
          <div className="flex items-center gap-2.5 py-1">
            <span className="relative flex h-2.5 w-2.5">
              <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-[var(--accent)] opacity-60" />
              <span className="relative inline-flex h-2.5 w-2.5 rounded-full bg-[var(--accent)]" />
            </span>
            <span className="text-lg font-semibold tracking-tight text-[var(--ink)]">
              {PHASE_TEXT[data.phase ?? 'IDLE'] ?? '平稳观望'}
            </span>
          </div>
          <a href="#/signals" className="inline-flex items-center gap-1 text-xs font-medium text-[var(--accent)] no-underline hover:underline">
            查看完整历史信号记录
            <ArrowRight className="h-3.5 w-3.5" />
          </a>
        </div>

        <div className="flex min-w-0 flex-col justify-center gap-2">
          {(data.recentEvents ?? []).length === 0 ? (
            <span className="text-xs text-[var(--ink-2)]">近期市场平稳，暂无信号变动。</span>
          ) : (
            (data.recentEvents ?? []).map((e, i) => (
              <div key={i} className="flex flex-wrap items-center gap-2.5 rounded-lg bg-[var(--bg-subtle)] px-3 py-2 text-xs">
                <span className="mono shrink-0 text-[var(--ink-2)]">{e.date}</span>
                <span className={`tag ${e.type === 'BUY_DIP' ? 'tag-cold' : e.type === 'SELL_PEAK' ? 'tag-hot' : 'tag-muted'}`}>
                  {EVENT_TEXT[e.type] ?? e.type}
                  {e.observe ? '（仅观察）' : ''}
                </span>
                <span className="min-w-0 flex-1 truncate text-[var(--ink-2)]">{humanizeReason(e.reason)}</span>
              </div>
            ))
          )}
        </div>
      </section>

      {/* 四维度直观进度条 */}
      <section className="panel overflow-hidden">
        <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-[var(--line)] px-5 py-3.5">
          <strong className="text-sm font-semibold">温度计四项细分体检指标</strong>
          <span className="text-xs text-[var(--ink-2)]">0° = 近三年最冷清，100° = 近三年最狂热</span>
        </div>
        <div className="divide-y divide-[var(--line)]">
          {dimList.map((x) => {
            const z = zoneOf(x.score)
            return (
              <div
                key={x.name}
                className={`grid grid-cols-1 items-center gap-3 px-5 py-3.5 md:grid-cols-[250px_1fr_56px_175px] ${
                  x.enabled ? '' : 'opacity-55'
                }`}
              >
                <div>
                  <div className="flex items-center gap-1.5 text-sm font-medium text-[var(--ink)]">{x.name}</div>
                  <div className="mt-0.5 text-[11.5px] text-[var(--ink-2)]">{x.hint}</div>
                </div>
                <div>
                  {x.enabled ? (
                    <div className="relative h-2 w-full overflow-hidden rounded-full bg-[var(--bg-subtle)]">
                      <div
                        className="h-full rounded-full transition-all duration-300"
                        style={{ width: `${x.score ?? 0}%`, background: z?.color ?? 'var(--line-strong)' }}
                      />
                    </div>
                  ) : (
                    <span className="tag tag-muted">未计入权重</span>
                  )}
                </div>
                <div className="text-right text-base font-semibold mono" style={{ color: x.enabled ? z?.color : 'var(--ink-3)' }}>
                  {x.enabled ? `${fmt(x.score, 0)}°` : '—'}
                </div>
                <div className="text-right text-xs text-[var(--ink-2)] mono">{x.raw}</div>
              </div>
            )
          })}
        </div>
      </section>

      {/* 近一年趋势图 */}
      {chartOption && (
        <section className="panel overflow-hidden">
          <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-[var(--line)] px-5 py-3.5">
            <strong className="text-sm font-semibold">近一年温度与沪深300对照走势</strong>
            <span className="text-xs text-[var(--ink-2)]">蓝色阴影为冰点机会区（≤20°），红色阴影为过热风险区（≥80°）</span>
          </div>
          <div className="p-3">
            <EChart option={chartOption} height={310} />
          </div>
        </section>
      )}

      <MarketBreadthPanel data={breadth} error={breadthError} />

      {/* 本地行业与主题 ETF 温度冷热榜 */}
      {sectors && sectors.items.length > 0 && (
        <section className="panel overflow-hidden">
          <div className="panel-head flex-wrap border-b border-[var(--line)]">
            <Flame className="h-4 w-4 shrink-0 text-[var(--accent)]" />
            <strong className="text-sm font-semibold">行业与主题 ETF 温度榜</strong>
            <span className="text-xs text-[var(--ink-2)]">
              按冷热从低到高排序（低温 = 近三年低位蓄势，高温 = 资金抱团活跃）· 点击直达 K 线
            </span>
            {sectors.asOf && <span className="ml-auto mono text-xs text-[var(--ink-3)]">截至 {sectors.asOf}</span>}
          </div>
          <div className="table-scroll">
            <table className="table">
              <thead>
                <tr>
                  <th>行业 / 主题 ETF</th>
                  <th>赛道分类</th>
                  <th className="num">最新价</th>
                  <th>板块温度（0°~100°）</th>
                  <th className="num">近5日</th>
                  <th className="num">近20日</th>
                  <th className="num">近60日</th>
                  <th className="num">相对年线(MA200)</th>
                </tr>
              </thead>
              <tbody>
                {sectors.items.map((etf) => {
                  const tColor =
                    etf.status === 'cold'
                      ? 'var(--t-cold-2)'
                      : etf.status === 'cool'
                        ? 'var(--t-cold-1)'
                        : etf.status === 'hot'
                          ? 'var(--t-hot-2)'
                          : 'var(--accent)'
                  const sLabel =
                    etf.status === 'cold' ? '冰点低迷' : etf.status === 'cool' ? '低温蓄势' : etf.status === 'hot' ? '短期过热' : '趋势活跃'
                  const rFmt = (v: Num) =>
                    v === null ? '—' : <span className={v > 0 ? 'up' : v < 0 ? 'down' : ''}>{`${v > 0 ? '+' : ''}${(v * 100).toFixed(1)}%`}</span>
                  return (
                    <tr
                      key={etf.code}
                      className="cursor-pointer"
                      onClick={() => {
                        location.hash = `#/quote/fund/${etf.code}`
                      }}
                    >
                      <td className="nowrap">
                        <span className="font-medium text-[var(--ink)]">{etf.name}</span>
                        <span className="ml-2 mono text-xs text-[var(--accent)]">{etf.code}</span>
                      </td>
                      <td className="nowrap">
                        <span className="tag tag-muted">{etf.category}</span>
                      </td>
                      <td className="num mono nowrap">{etf.close.toFixed(3)}</td>
                      <td className="nowrap">
                        <div className="flex items-center gap-2.5">
                          <div className="h-2 w-24 overflow-hidden rounded-full bg-[var(--bg-subtle)]">
                            <div className="h-full rounded-full" style={{ width: `${Math.min(100, Math.max(2, etf.temp))}%`, background: tColor }} />
                          </div>
                          <strong className="mono text-xs" style={{ color: tColor }}>
                            {etf.temp.toFixed(0)}°
                          </strong>
                          <span className="text-[11px]" style={{ color: tColor }}>
                            {sLabel}
                          </span>
                        </div>
                      </td>
                      <td className="num mono small nowrap">{rFmt(etf.ret5d)}</td>
                      <td className="num mono small nowrap">{rFmt(etf.ret20d)}</td>
                      <td className="num mono small nowrap">{rFmt(etf.ret60d)}</td>
                      <td className="num mono small nowrap">{rFmt(etf.distMa200)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* 多宽基估值雷达 */}
      <ResearchBrief />
      <section className="panel overflow-hidden">
        <div className="panel-head border-b border-[var(--line)]">
          <Compass className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <strong className="text-sm font-semibold">主流宽基指数估值比价表</strong>
          <span className="text-xs text-[var(--ink-2)]">看看大盘、中小盘、红利、科创谁更便宜</span>
          {radar?.stale && <span className="text-xs text-[var(--ink-2)]" role="status">部分数据来自历史缓存或备用行情</span>}
          <button className="btn btn-ghost ml-auto" disabled={radarBusy} onClick={() => loadRadar(true)}>
            <RefreshCw className={`h-3.5 w-3.5 ${radarBusy ? 'animate-spin' : ''}`} />
            刷新
          </button>
        </div>

        {radar ? (
          <>
            {radarOption && (
              <div className="border-b border-[var(--line)] bg-[var(--bg-subtle)]/40 px-4 pt-3 pb-2">
                <EChart option={radarOption} height={240} />
              </div>
            )}
            <div className="table-scroll">
              <table className="table static">
                <thead>
                  <tr>
                    <th>宽基指数</th>
                    <th>风格定位</th>
                    <th className="num">最新点位</th>
                    <th className="num">市盈率 PE</th>
                    <th className="num">10年估值分位</th>
                    <th className="num">近20日 / 60日 / 1年涨跌</th>
                    <th>估值评价</th>
                  </tr>
                </thead>
                <tbody>
                  {radar.items.map((x) => {
                    const pct10 = x.pePct10Y
                    const pctColor = (v: Num) =>
                      v === null ? 'var(--ink-2)' : v <= 30 ? 'var(--t-cold-2)' : v >= 70 ? 'var(--t-hot-2)' : 'var(--accent)'
                    const pFmt = (v: Num) => (v === null ? '—' : `${v >= 0 ? '+' : ''}${(v * 100).toFixed(1)}%`)
                    return (
                      <tr key={x.code}>
                        <td className="nowrap">
                          <div className="font-medium text-[var(--ink)]">{x.name}</div>
                          <div className="mono text-[11px] text-[var(--ink-3)]">{x.code}</div>
                        </td>
                        <td className="nowrap">
                          <span className={`tag ${x.isTR ? 'tag-ok' : 'tag-muted'}`}>{x.style}</span>
                        </td>
                        {x.error ? (
                          <td colSpan={5} className="muted small">暂不可用：{x.error}</td>
                        ) : (
                          <>
                            <td className="num mono nowrap">{x.close.toFixed(2)}</td>
                            <td className="num mono nowrap">
                              {x.pe !== null ? x.pe.toFixed(2) : '—'}
                              {x.peDate && x.peDate !== x.date && <div className="small muted">{x.peDate}</div>}
                            </td>
                            <td className="num mono nowrap">
                              <strong style={{ color: pctColor(pct10) }}>{pct10 !== null ? `${pct10.toFixed(0)}%` : '—'}</strong>
                            </td>
                            <td className="num mono small nowrap">
                              <span className={(x.ret20d ?? 0) >= 0 ? 'up' : 'down'}>{pFmt(x.ret20d)}</span>
                              {' / '}
                              <span className={(x.ret60d ?? 0) >= 0 ? 'up' : 'down'}>{pFmt(x.ret60d)}</span>
                              {' / '}
                              <span className={(x.ret250d ?? 0) >= 0 ? 'up' : 'down'}>{pFmt(x.ret250d)}</span>
                            </td>
                            <td className="nowrap">
                              {x.tier ? (
                                <span
                                  className="tag"
                                  style={{
                                    color: TIER_COLOR[x.tier] ?? 'var(--ink-2)',
                                    background: `color-mix(in srgb, ${TIER_COLOR[x.tier] ?? 'var(--ink-2)'} 14%, transparent)`,
                                  }}
                                >
                                  {TIER_SHORT[x.tier] ?? x.tier}
                                </span>
                              ) : (
                                '—'
                              )}
                            </td>
                          </>
                        )}
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          </>
        ) : (
          <div className="empty">{radarBusy ? '正在获取宽基指数估值…' : '点击右上角刷新加载宽基估值表。'}</div>
        )}
      </section>

      {/* 默认折叠的数学推导面板（供进阶专业用户按需展开） */}
      <section className="panel overflow-hidden">
        <button
          type="button"
          onClick={() => setProOpen((v) => !v)}
          className="flex w-full items-center justify-between px-5 py-3.5 text-left transition-colors hover:bg-[var(--bg-subtle)]"
        >
          <div className="flex flex-wrap items-center gap-2">
            {proOpen ? <ChevronDown className="h-4 w-4 text-[var(--accent)]" /> : <ChevronRight className="h-4 w-4 text-[var(--ink-3)]" />}
            <strong className="text-sm font-semibold text-[var(--ink)]">查看底层数学公式与参数推导明细（专业模式）</strong>
            <span className="tag tag-muted">{data.paramsName || '默认校准方案'}</span>
          </div>
          <span className="text-xs text-[var(--accent)]">{proOpen ? '收起明细' : '点击展开'}</span>
        </button>

        {proOpen && (
          <div className="grid grid-cols-1 gap-3 border-t border-[var(--line)] p-5 lg:grid-cols-3">
            <div className="rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4 text-xs text-[var(--ink-2)]">
              <div className="font-semibold text-[var(--ink)]">宏观参考指标 · 股债性价比</div>
              <div className="mt-2 rounded-lg border border-[var(--line)] bg-[var(--panel)] px-3 py-2 mono">
                <div>ERP = 1/PE(T-1) − Y10(T-1)</div>
                {data.raw?.pe != null && data.raw?.bondY10 != null && (
                  <div className="mt-1 text-[var(--ink)]">
                    = 1/{data.raw.pe.toFixed(2)} − {data.raw.bondY10.toFixed(2)}% ={' '}
                    <strong className="text-[var(--accent)]">{fmt(d.erp === null ? null : d.erp * 100, 2, '%')}</strong>
                  </div>
                )}
              </div>
              <div className="mt-2">
                估值参考锚为 {VALUATION_ANCHORS[valuationMode]}{valuationMode !== 'neutral' && `（近 ${String(p.valuationWindow ?? 2520)} 个有效样本）`}，<strong className="mono">V = {fmt(d.v)}</strong>
              </div>
            </div>

            <div className="rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4 text-xs text-[var(--ink-2)]">
              <div className="font-semibold text-[var(--ink)]">② 择时温度合成</div>
              <div className="mt-2 space-y-1 mono">
                <div>加权均分 T_base = <strong className="text-[var(--ink)]">{fmt(d.tBase)}</strong></div>
                <div>
                  平滑方式：{p.skipTPct ? `直通 EMA(${String(p.emaSpan ?? 3)})` : `二次分位 ${fmt(d.tPct)} → EMA(${String(p.emaSpan ?? 3)})`}
                </div>
                <div>最终温度 T_s = <strong className="text-[var(--accent)]">{fmt(d.tS)}°</strong></div>
              </div>
            </div>

            <div className="rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4 text-xs text-[var(--ink-2)]">
              <div className="font-semibold text-[var(--ink)]">③ 分层仓位规则</div>
              <div className="mt-2 leading-relaxed">
                底仓：便宜 {Math.round(((p.position as Record<string, number> | undefined)?.baseCheap ?? 0.8) * 100)}% / 合理{' '}
                {Math.round(((p.position as Record<string, number> | undefined)?.baseFair ?? 0.5) * 100)}% / 昂贵{' '}
                {Math.round(((p.position as Record<string, number> | undefined)?.baseExpensive ?? 0.2) * 100)}%，信号调节步长 ±
                {Math.round(((p.position as Record<string, number> | undefined)?.step ?? 0.2) * 100)}%
              </div>
              <div className="mt-2 mono text-[11px] text-[var(--ink-3)]">参数指纹：{data.paramsVersion}</div>
            </div>
          </div>
        )}
      </section>

      <p className="disclaimer">
        指标仅客观反映当前市场在历史中的冷热与估值位置，不构成具体买卖建议。
      </p>
    </div>
  )
}
