import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { CandlestickChart, Layers, Play, Plus, Save, Search, ShieldCheck, Sparkles, Trash2, TrendingDown, TrendingUp, X } from 'lucide-react'
import {
  api,
  type CustomBacktestResult,
  type CustomMetrics,
  type CustomRule,
  type CustomRuleOp,
  type CustomRuleType,
  type CustomSpec,
  type CustomStrategyItem,
  type CustomStrategyTemplate,
  type SecurityHit,
  type StrategyIndex,
} from './api'
import EChart, { cssVar, type EChartsOption } from './EChart'
import BacktestVisuals from './BacktestVisuals'
import { pct } from './temperature'
import { useTheme } from './theme'
import { useConfirm, useToast } from './ui/Feedback'
import StrategyWatch, { strategySignalLabel } from './StrategyWatch'
import StrategyRebalance from './StrategyRebalance'
import StrategyDiagnostics, { StrategyYearly } from './StrategyDiagnostics'
import StrategyDraft from './StrategyDraft'

type RuleDef = {
  label: string
  group: '趋势均线' | '动量震荡' | '量价波动' | '大盘与估值'
  ops: { id: CustomRuleOp; label: string }[]
  p1Label?: string
  p2Label?: string
  valLabel?: string
  valStep?: number
  defaultRule: (side: 'buy' | 'sell') => CustomRule
}

const fundamentalRule = (type: CustomRuleType, label: string, value: number, lower = false): RuleDef => ({
  group: '大盘与估值', label, valLabel: '阈值 (%)', valStep: 1,
  ops: [{ id: 'gte', label: '≥' }, { id: 'lte', label: '≤' }],
  defaultRule: (side) => ({ type, value, op: (side === 'buy') !== lower ? 'gte' : 'lte' }),
})

const RULE_DEFS: Record<CustomRuleType, RuleDef> = {
  roe: fundamentalRule('roe', '净资产收益率 ROE', 10),
  div_yield: fundamentalRule('div_yield', '滚动股息率', 3),
  profit_yoy: fundamentalRule('profit_yoy', '净利润同比', 10),
  debt_ratio: fundamentalRule('debt_ratio', '资产负债率', 60, true),
  ma_cross: {
    group: '趋势均线',
    label: '双均线交叉 (MA)',
    ops: [
      { id: 'cross_up', label: '金叉上穿' },
      { id: 'cross_down', label: '死叉下穿' },
      { id: 'gt', label: '快线 > 慢线' },
      { id: 'lt', label: '快线 < 慢线' },
    ],
    p1Label: '快线',
    p2Label: '慢线',
    defaultRule: (side) => ({ type: 'ma_cross', op: side === 'buy' ? 'cross_up' : 'cross_down', param1: 20, param2: 60 }),
  },
  price_ma: {
    group: '趋势均线',
    label: '收盘价与均线',
    ops: [
      { id: 'cross_up', label: '上穿均线' },
      { id: 'cross_down', label: '跌破均线' },
      { id: 'gt', label: '站上均线' },
      { id: 'lt', label: '低于均线' },
    ],
    p1Label: '周期',
    defaultRule: (side) => ({ type: 'price_ma', op: side === 'buy' ? 'gt' : 'lt', param1: 60 }),
  },
  breakout: {
    group: '趋势均线',
    label: '海龟通道突破',
    ops: [
      { id: 'gt', label: '突破 N 日新高' },
      { id: 'lt', label: '跌破 N 日新低' },
    ],
    p1Label: '天数',
    defaultRule: (side) => ({ type: 'breakout', op: side === 'buy' ? 'gt' : 'lt', param1: side === 'buy' ? 20 : 10 }),
  },
  macd: {
    group: '趋势均线',
    label: 'MACD (12,26,9)',
    ops: [
      { id: 'cross_up', label: '金叉' },
      { id: 'cross_down', label: '死叉' },
      { id: 'gt', label: '多头 (DIF>DEA)' },
      { id: 'lt', label: '空头 (DIF<DEA)' },
    ],
    defaultRule: (side) => ({ type: 'macd', op: side === 'buy' ? 'cross_up' : 'cross_down' }),
  },
  rsi: {
    group: '动量震荡',
    label: 'RSI 强弱指标',
    ops: [
      { id: 'lt', label: '<' },
      { id: 'lte', label: '≤' },
      { id: 'gt', label: '>' },
      { id: 'gte', label: '≥' },
      { id: 'cross_up', label: '上穿' },
      { id: 'cross_down', label: '下穿' },
    ],
    p1Label: '周期',
    valLabel: '阈值',
    valStep: 5,
    defaultRule: (side) => ({ type: 'rsi', op: side === 'buy' ? 'lt' : 'gt', param1: 14, value: side === 'buy' ? 30 : 70 }),
  },
  kdj: {
    group: '动量震荡',
    label: 'KDJ 随机指标',
    ops: [
      { id: 'cross_up', label: 'K 上穿 D 金叉' },
      { id: 'cross_down', label: 'K 下穿 D 死叉' },
      { id: 'lt', label: 'J 值 < 阈值' },
      { id: 'gt', label: 'J 值 > 阈值' },
    ],
    p1Label: '周期',
    valLabel: 'J阈值',
    valStep: 5,
    defaultRule: (side) => ({ type: 'kdj', op: side === 'buy' ? 'cross_up' : 'cross_down', param1: 9, value: side === 'buy' ? 15 : 85 }),
  },
  bias: {
    group: '动量震荡',
    label: '乖离率 BIAS %',
    ops: [
      { id: 'lte', label: '≤ (超跌)' },
      { id: 'gte', label: '≥ (超涨)' },
    ],
    p1Label: '均线',
    valLabel: '偏离%',
    valStep: 1,
    defaultRule: (side) => ({ type: 'bias', op: side === 'buy' ? 'lte' : 'gte', param1: 20, value: side === 'buy' ? -8 : 10 }),
  },
  roc: {
    group: '动量震荡',
    label: 'N 日涨跌幅 %',
    ops: [
      { id: 'lt', label: '<' },
      { id: 'gt', label: '>' },
    ],
    p1Label: '天数',
    valLabel: '涨幅%',
    valStep: 1,
    defaultRule: (side) => ({ type: 'roc', op: side === 'buy' ? 'lt' : 'gt', param1: 20, value: side === 'buy' ? -8 : 15 }),
  },
  drawdown: {
    group: '量价波动',
    label: '距高点回撤 %',
    ops: [
      { id: 'lte', label: '回撤 ≥' },
      { id: 'gte', label: '回撤 ≤' },
    ],
    p1Label: '回看日',
    valLabel: '跌幅%',
    valStep: 2,
    defaultRule: (side) => ({ type: 'drawdown', op: side === 'buy' ? 'lte' : 'gte', param1: 60, value: side === 'buy' ? 12 : 3 }),
  },
  boll: {
    group: '量价波动',
    label: '布林带 (2σ)',
    ops: [
      { id: 'lt', label: '跌破下轨' },
      { id: 'gt', label: '突破上轨' },
      { id: 'cross_up', label: '上穿中轨' },
      { id: 'cross_down', label: '跌破中轨' },
    ],
    p1Label: '周期',
    defaultRule: (side) => ({ type: 'boll', op: side === 'buy' ? 'lt' : 'gt', param1: 20 }),
  },
  vol_ratio: {
    group: '量价波动',
    label: '量比 (成交量/均量)',
    ops: [
      { id: 'gt', label: '> (放量)' },
      { id: 'lt', label: '< (缩量)' },
    ],
    p1Label: '均量日',
    valLabel: '倍数',
    valStep: 0.2,
    defaultRule: (side) => ({ type: 'vol_ratio', op: side === 'buy' ? 'gt' : 'lt', param1: 20, value: side === 'buy' ? 1.5 : 0.7 }),
  },
  atr_pct: {
    group: '量价波动',
    label: '波动率 ATR %',
    ops: [
      { id: 'lt', label: '< (低波)' },
      { id: 'gt', label: '> (高波)' },
    ],
    p1Label: '周期',
    valLabel: '波幅%',
    valStep: 0.5,
    defaultRule: (side) => ({ type: 'atr_pct', op: side === 'buy' ? 'lt' : 'gt', param1: 14, value: side === 'buy' ? 2.5 : 4.5 }),
  },
  thermo: {
    group: '大盘与估值',
    label: '大盘温度计 (T_s)',
    ops: [
      { id: 'lte', label: '≤ (冷/冰点)' },
      { id: 'gte', label: '≥ (热/过热)' },
    ],
    valLabel: '温度°',
    valStep: 5,
    defaultRule: (side) => ({ type: 'thermo', op: side === 'buy' ? 'lte' : 'gte', value: side === 'buy' ? 25 : 75 }),
  },
  valuation: {
    group: '大盘与估值',
    label: '大盘估值分位 (V)',
    ops: [
      { id: 'lte', label: '≤ (低估)' },
      { id: 'gte', label: '≥ (偏贵)' },
    ],
    valLabel: '分位°',
    valStep: 5,
    defaultRule: (side) => ({ type: 'valuation', op: side === 'buy' ? 'lte' : 'gte', value: side === 'buy' ? 30 : 75 }),
  },
  pe: {
    group: '大盘与估值',
    label: '标的 PE(TTM)',
    ops: [
      { id: 'lte', label: '≤' },
      { id: 'gte', label: '≥' },
    ],
    valLabel: 'PE',
    valStep: 1,
    defaultRule: (side) => ({ type: 'pe', op: side === 'buy' ? 'lte' : 'gte', value: side === 'buy' ? 15 : 30 }),
  },
  pb: {
    group: '大盘与估值',
    label: '标的 PB',
    ops: [
      { id: 'lte', label: '≤' },
      { id: 'gte', label: '≥' },
    ],
    valLabel: 'PB',
    valStep: 0.2,
    defaultRule: (side) => ({ type: 'pb', op: side === 'buy' ? 'lte' : 'gte', value: side === 'buy' ? 1.5 : 4 }),
  },
}

const RULE_GROUPS: RuleDef['group'][] = ['趋势均线', '动量震荡', '量价波动', '大盘与估值']

const DEFAULT_SPEC: CustomSpec = {
  target: { kind: 'index', code: '000300', name: '沪深300' },
  buyLogic: 'or',
  buyRules: [
    { type: 'thermo', op: 'lte', value: 30 },
    { type: 'drawdown', op: 'lte', param1: 60, value: 12 },
  ],
  sellLogic: 'or',
  sellRules: [
    { type: 'thermo', op: 'gte', value: 75 },
    { type: 'bias', op: 'gte', param1: 20, value: 10 },
  ],
  positionPct: 1.0,
  buyStepPct: 0.3,
  sellStepPct: 0.5,
  cooldownDays: 5,
  addDropPct: 4,
  stopLossPct: 0,
  takeProfitPct: 0,
  trailingPct: 12,
  from: '2014-01-01',
  split: '2021-01-01',
  costBps: 5,
}

function RuleRow({
  rule,
  side,
  onChange,
  onRemove,
}: {
  rule: CustomRule
  side: 'buy' | 'sell'
  onChange: (next: CustomRule) => void
  onRemove: () => void
}) {
  const def = RULE_DEFS[rule.type] ?? RULE_DEFS.ma_cross
  const showVal = def.valLabel && !(rule.type === 'kdj' && (rule.op === 'cross_up' || rule.op === 'cross_down'))
  return (
    <div className="flex flex-wrap items-center gap-1.5 rounded-lg border border-[var(--line)] bg-[var(--bg-subtle)] p-2 text-xs">
      <select
        className="h-7 rounded border border-[var(--line-strong)] bg-[var(--panel)] px-1.5 text-xs font-medium text-[var(--ink)]"
        value={rule.type}
        onChange={(e) => {
          const nextType = e.target.value as CustomRuleType
          onChange(RULE_DEFS[nextType].defaultRule(side))
        }}
      >
        {RULE_GROUPS.map((grp) => (
          <optgroup key={grp} label={grp}>
            {(Object.keys(RULE_DEFS) as CustomRuleType[])
              .filter((k) => RULE_DEFS[k].group === grp)
              .map((k) => (
                <option key={k} value={k}>
                  {RULE_DEFS[k].label}
                </option>
              ))}
          </optgroup>
        ))}
      </select>

      {def.p1Label && (
        <label className="inline-flex items-center gap-1 text-[11px] text-[var(--ink-2)]">
          <span>{def.p1Label}</span>
          <input
            type="number"
            min={2}
            max={500}
            className="h-7 w-13 rounded border border-[var(--line-strong)] bg-[var(--panel)] px-1.5 text-xs mono text-[var(--ink)]"
            value={rule.param1 ?? 20}
            onChange={(e) => onChange({ ...rule, param1: Math.max(1, e.target.valueAsNumber || 1) })}
          />
        </label>
      )}

      <select
        className="h-7 rounded border border-[var(--line-strong)] bg-[var(--panel)] px-1.5 text-xs text-[var(--ink)]"
        value={rule.op}
        onChange={(e) => onChange({ ...rule, op: e.target.value as CustomRuleOp })}
      >
        {def.ops.map((o) => (
          <option key={o.id} value={o.id}>
            {o.label}
          </option>
        ))}
      </select>

      {def.p2Label && (
        <label className="inline-flex items-center gap-1 text-[11px] text-[var(--ink-2)]">
          <span>{def.p2Label}</span>
          <input
            type="number"
            min={2}
            max={500}
            className="h-7 w-13 rounded border border-[var(--line-strong)] bg-[var(--panel)] px-1.5 text-xs mono text-[var(--ink)]"
            value={rule.param2 ?? 60}
            onChange={(e) => onChange({ ...rule, param2: Math.max(1, e.target.valueAsNumber || 1) })}
          />
        </label>
      )}

      {showVal && (
        <label className="inline-flex items-center gap-1 text-[11px] text-[var(--ink-2)]">
          <span>{def.valLabel}</span>
          <input
            type="number"
            step={def.valStep ?? 1}
            className="h-7 w-15 rounded border border-[var(--line-strong)] bg-[var(--panel)] px-1.5 text-xs mono text-[var(--ink)]"
            value={rule.value ?? 0}
            onChange={(e) => {
              const v = e.target.valueAsNumber
              if (!Number.isNaN(v)) onChange({ ...rule, value: v })
            }}
          />
        </label>
      )}

      <button
        type="button"
        onClick={onRemove}
        title="删除此条件"
        className="ml-auto rounded p-1 text-[var(--ink-3)] hover:bg-[var(--panel-2)] hover:text-[var(--bad)]"
      >
        <X className="h-3.5 w-3.5" />
      </button>
    </div>
  )
}

function IndexOptions({ indices }: { indices: StrategyIndex[] }) {
  return <>
    {['境内宽基', '海外与宏观'].map((group, i) => <optgroup key={group} label={group}>
      {indices.filter(({ code }) => code.startsWith('global:') === (i === 1)).map(({ code, name }) => <option key={code} value={code}>{name}</option>)}
    </optgroup>)}
  </>
}

export default function CustomStrategy() {
  const [spec, setSpec] = useState<CustomSpec>(DEFAULT_SPEC)
  const [editingId, setEditingId] = useState<number | undefined>(undefined)
  const [stratName, setStratName] = useState('越跌越买 · 分批建仓')
  const [stratDesc, setStratDesc] = useState('')
  const [saved, setSaved] = useState<CustomStrategyItem[]>([])
  const [templates, setTemplates] = useState<CustomStrategyTemplate[]>([])
  const [plugins, setPlugins] = useState<{name: string; label: string}[]>([])
  const [indices, setIndices] = useState<StrategyIndex[]>([{ code: '000300', name: '沪深300' }])
  const [result, setResult] = useState<CustomBacktestResult | null>(null)
  const [resultTab, setResultTab] = useState<'summary' | 'visuals'>('summary')
  const [elapsedMs, setElapsedMs] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [saveOpen, setSaveOpen] = useState(false)

  // 标的搜索框（股票 / 场内 ETF）
  const [secQ, setSecQ] = useState('')
  const [secHits, setSecHits] = useState<SecurityHit[]>([])
  const [openSec, setOpenSec] = useState(false)
  const secBoxRef = useRef<HTMLDivElement>(null)
  const { theme } = useTheme()
  const toast = useToast()
  const confirm = useConfirm()

  const loadLibrary = useCallback(() => {
    api.customStrategies().then(
      (r) => {
        setSaved((r.items ?? []).filter((item) => !item.spec.rotation))
        setTemplates(r.templates ?? [])
        setPlugins(r.plugins ?? [])
        if (r.indices?.length) setIndices(r.indices)
      },
      () => {},
    )
  }, [])

  const run = useCallback(async (s: CustomSpec) => {
    setBusy(true)
    setError('')
    try {
      const r = await api.runCustomBacktest(s)
      if (!r.result.dates?.length) {
        setResult(null)
        setError('选定区间内没有可用日线，请调整日期或先同步行情。')
        return
      }
      setResult(r.result)
      setElapsedMs(r.elapsedMs)
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }, [])

  useEffect(() => {
    loadLibrary()
    run(DEFAULT_SPEC)
  }, [loadLibrary, run])

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (secBoxRef.current && !secBoxRef.current.contains(e.target as Node)) setOpenSec(false)
    }
    document.addEventListener('mousedown', onClick)
    return () => document.removeEventListener('mousedown', onClick)
  }, [])

  useEffect(() => {
    if (!secQ.trim()) {
      setSecHits([])
      setOpenSec(false)
      return
    }
    const t = setTimeout(() => {
      api.searchSecurities(secQ).then(
        (r) => {
          setSecHits(r.items.filter((x) => x.kind === 'stock' || x.kind === 'fund'))
          setOpenSec(true)
        },
        () => {},
      )
    }, 200)
    return () => clearTimeout(t)
  }, [secQ])

  const isPhased = (spec.buyStepPct ?? 0) > 0 && (spec.buyStepPct ?? 0) < spec.positionPct

  const saveCurrent = async (asNew: boolean) => {
    const name = stratName.trim()
    if (!name) {
      toast.error('请先输入策略名称')
      return
    }
    try {
      const r = await api.saveCustomStrategy({
        id: asNew ? undefined : editingId,
        name,
        description: stratDesc.trim(),
        spec,
      })
      setEditingId(r.id)
      setSaveOpen(false)
      loadLibrary()
      toast.success(asNew || !editingId ? `已保存策略「${name}」` : `已更新策略「${name}」`)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e))
    }
  }

  const benchmarkName = result?.spec.benchmark ? indices.find(({ code }) => code === result.spec.benchmark)?.name ?? result.spec.benchmark : ''

  const equityOption = useMemo<EChartsOption | null>(() => {
    if (!result || result.dates.length === 0) return null
    const ink = cssVar('--ink-2'), inkMain = cssVar('--ink'), line = cssVar('--chart-grid') || cssVar('--line')
    const accent = cssVar('--accent'), cold = cssVar('--t-cold-2')
    const ddOf = (xs: number[]) => {
      let peak = 0
      return xs.map((v) => {
        if (v > peak) peak = v
        return peak > 0 ? +((v / peak - 1) * 100).toFixed(2) : 0
      })
    }
    const splitDate = spec.split ? result.dates.find((d) => d >= spec.split) : undefined
    return {
      animation: false,
      axisPointer: { link: [{ xAxisIndex: 'all' }] },
      tooltip: {
        trigger: 'axis',
        backgroundColor: cssVar('--tooltip-bg') || cssVar('--panel'),
        borderColor: cssVar('--tooltip-border') || cssVar('--line-strong'),
        borderWidth: 1,
        textStyle: { color: inkMain, fontSize: 12 },
      },
      legend: { type: 'scroll', top: 2, left: 8, right: 12, textStyle: { color: ink, fontSize: 12, width: 150, overflow: 'truncate' } },
      grid: [
        { left: 54, right: 24, top: 48, bottom: '40%' },
        { left: 54, right: 24, top: '69%', bottom: 48 },
      ],
      xAxis: [
        { type: 'category', data: result.dates, boundaryGap: false, axisLine: { lineStyle: { color: line } }, axisLabel: { show: false }, axisTick: { show: false } },
        { type: 'category', gridIndex: 1, data: result.dates, boundaryGap: false, axisLine: { lineStyle: { color: line } }, axisLabel: { color: ink, fontSize: 11 } },
      ],
      yAxis: [
        { type: 'value', scale: true, name: '净值', nameGap: 10, nameTextStyle: { color: ink, fontSize: 11 }, splitLine: { lineStyle: { color: line, type: 'dashed' } }, axisLabel: { color: ink, fontSize: 11 } },
        { type: 'value', gridIndex: 1, max: 0, name: '回撤%', nameGap: 10, nameTextStyle: { color: ink, fontSize: 11 }, splitLine: { lineStyle: { color: line, type: 'dashed' } }, axisLabel: { color: ink, fontSize: 11, formatter: (v: number) => `${v}%` } },
      ],
      dataZoom: [
        { type: 'inside', xAxisIndex: [0, 1] },
        { type: 'slider', xAxisIndex: [0, 1], height: 18, bottom: 8, borderColor: cssVar('--line'), textStyle: { color: ink } },
      ],
      series: [
        {
          name: stratName.trim() || '自定义策略',
          type: 'line',
          data: result.equity,
          showSymbol: false,
          lineStyle: { width: 2.2, color: accent },
          itemStyle: { color: accent },
          markLine: splitDate
            ? {
                symbol: 'none',
                silent: true,
                lineStyle: { color: cssVar('--warn'), type: 'dashed', width: 1.2 },
                label: { formatter: '样本外 →', color: cssVar('--warn'), fontSize: 11, position: 'insideEndTop' },
                data: [{ xAxis: splitDate }],
              }
            : undefined,
        },
        {
          name: benchmarkName ? `基准 · ${benchmarkName}` : `买入持有 (${result.spec.target.name || result.spec.target.code})`,
          type: 'line',
          data: result.benchEquity,
          showSymbol: false,
          lineStyle: { width: 1.5, color: ink, type: 'dashed' },
          itemStyle: { color: ink },
        },
        {
          name: '策略回撤',
          type: 'line',
          xAxisIndex: 1,
          yAxisIndex: 1,
          data: ddOf(result.equity),
          showSymbol: false,
          lineStyle: { width: 1.4, color: cold },
          areaStyle: { color: cold, opacity: 0.14 },
          itemStyle: { color: cold },
        },
        {
          name: '基准回撤',
          type: 'line',
          xAxisIndex: 1,
          yAxisIndex: 1,
          data: ddOf(result.benchEquity),
          showSymbol: false,
          lineStyle: { width: 1, color: ink, type: 'dashed', opacity: 0.65 },
          itemStyle: { color: ink },
        },
      ],
    }
  }, [result, spec.split, stratName, theme, benchmarkName])

  const signalOption = useMemo<EChartsOption | null>(() => {
    if (!result || result.dates.length === 0) return null
    const ink = cssVar('--ink-2'), inkMain = cssVar('--ink'), line = cssVar('--chart-grid') || cssVar('--line')
    const buyColor = cssVar('--cn-up'), sellColor = cssVar('--cn-down'), accent = cssVar('--accent')
    const marks = (result.marks ?? []).map((m) => ({
      coord: [m.date, m.price],
      symbol: m.side === 'buy' ? 'triangle' : 'path://M0,0 L10,0 L5,10 Z',
      symbolSize: 10,
      symbolOffset: [0, m.side === 'buy' ? 11 : -11],
      itemStyle: { color: m.side === 'buy' ? buyColor : sellColor },
      name: `${m.date} ${m.side === 'buy' ? '买' : '卖'} · ${m.reason}`,
    }))
    return {
      animation: false,
      axisPointer: { link: [{ xAxisIndex: 'all' }] },
      tooltip: {
        trigger: 'axis',
        backgroundColor: cssVar('--tooltip-bg') || cssVar('--panel'),
        borderColor: cssVar('--tooltip-border') || cssVar('--line-strong'),
        borderWidth: 1,
        textStyle: { color: inkMain, fontSize: 12 },
      },
      grid: [
        { left: 56, right: 24, top: 24, height: '56%' },
        { left: 56, right: 24, top: '70%', bottom: 48 },
      ],
      xAxis: [
        { type: 'category', data: result.dates, boundaryGap: false, axisLine: { lineStyle: { color: line } }, axisLabel: { show: false }, axisTick: { show: false } },
        { type: 'category', gridIndex: 1, data: result.dates, boundaryGap: false, axisLine: { lineStyle: { color: line } }, axisLabel: { color: ink, fontSize: 11 } },
      ],
      yAxis: [
        { type: 'value', scale: true, name: result.spec.target.name || result.spec.target.code, nameTextStyle: { color: ink, fontSize: 11 }, splitLine: { lineStyle: { color: line, type: 'dashed' } }, axisLabel: { color: ink, fontSize: 11 } },
        { type: 'value', gridIndex: 1, min: 0, max: 100, interval: 50, name: '仓位%', nameTextStyle: { color: ink, fontSize: 11 }, splitLine: { lineStyle: { color: line, type: 'dashed' } }, axisLabel: { color: ink, fontSize: 11, formatter: (v: number) => `${v}%` } },
      ],
      dataZoom: [
        { type: 'inside', xAxisIndex: [0, 1] },
        { type: 'slider', xAxisIndex: [0, 1], height: 18, bottom: 8, borderColor: cssVar('--line'), textStyle: { color: ink } },
      ],
      series: [
        {
          name: '标的复权走势',
          type: 'line',
          data: result.close,
          showSymbol: false,
          lineStyle: { width: 1.5, color: inkMain, opacity: 0.85 },
          markPoint: marks.length ? { data: marks, tooltip: { formatter: (p: { name: string }) => p.name } } : undefined,
        },
        {
          name: '分批持仓仓位%',
          type: 'line',
          step: 'end',
          xAxisIndex: 1,
          yAxisIndex: 1,
          showSymbol: false,
          data: result.position.map((x) => +(x * 100).toFixed(1)),
          lineStyle: { width: 1.8, color: accent },
          areaStyle: { color: accent, opacity: 0.16 },
        },
      ],
    }
  }, [result, theme])

  const periodRows = useMemo<{ label: string; m: CustomMetrics }[]>(() => {
    if (!result) return []
    const rows: { label: string; m: CustomMetrics }[] = [{ label: '全区间', m: result.summary }]
    if (result.inSample) rows.push({ label: '样本内（调参区间）', m: result.inSample })
    if (result.outSample) rows.push({ label: '样本外（盲考验证）', m: result.outSample })
    return rows
  }, [result])

  const trades = result?.trades ?? []

  return (
    <div className="space-y-4">
      {/* 第 1 层：清爽顶部策略库 + 标的 + 回测参数栏 */}
      <section className="panel space-y-3 p-4">
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="inline-flex items-center gap-1 text-xs font-semibold text-[var(--ink-2)]">
              <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" />
              快捷模板：
            </span>
            {templates.map((tpl) => (
              <button
                key={tpl.id}
                type="button"
                title={tpl.description}
                onClick={() => {
                  const next = structuredClone(tpl.spec)
                  setSpec(next)
                  setEditingId(undefined)
                  setStratName(tpl.name)
                  setStratDesc(tpl.description)
                  run(next)
                }}
                className="rounded-full border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2.5 py-1 text-xs font-medium text-[var(--ink-2)] transition-colors hover:border-[var(--accent)] hover:text-[var(--ink)]"
              >
                {tpl.name}
              </button>
            ))}
            {saved.map((it) => (
              <span
                key={it.id}
                className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-xs font-medium transition-colors ${
                  editingId === it.id
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--line-strong)] bg-[var(--panel)] text-[var(--ink)] hover:border-[var(--accent)]'
                }`}
              >
                <button
                  type="button"
                  onClick={() => {
                    const next = structuredClone(it.spec)
                    setSpec(next)
                    setEditingId(it.id)
                    setStratName(it.name)
                    setStratDesc(it.description)
                    run(next)
                  }}
                >
                  {it.name}
                </button>
                {strategySignalLabel(it) && <span title={it.lastSignalSummary} className="tag tag-muted">{strategySignalLabel(it)}</span>}
                <button
                  type="button"
                  title="删除该策略"
                  className="text-[var(--ink-3)] hover:text-[var(--bad)]"
                  onClick={async () => {
                    const ok = await confirm({
                      title: `删除策略「${it.name}」`,
                      message: '删除后不可恢复，确认删除？',
                      confirmText: '确认删除',
                      danger: true,
                    })
                    if (!ok) return
                    await api.deleteCustomStrategy(it.id)
                    if (editingId === it.id) setEditingId(undefined)
                    loadLibrary()
                    toast.success('已删除策略')
                  }}
                >
                  <Trash2 className="h-3 w-3" />
                </button>
              </span>
            ))}
          </div>

          <div className="flex items-center gap-2">
            <button type="button" className="btn h-8 px-3 text-xs" onClick={() => setSaveOpen((v) => !v)}>
              <Save className="h-3.5 w-3.5" />
              保存策略
            </button>
            <button type="button" className="btn btn-primary h-8 px-3.5 text-xs" disabled={busy} onClick={() => run(spec)}>
              <Play className="h-3.5 w-3.5" />
              {busy ? '回测中…' : '运行回测'}
            </button>
          </div>
        </div>

        {saved.filter((item) => item.id === editingId).map((item) => <StrategyWatch key={item.id} item={item} onChanged={loadLibrary} />)}

        {saveOpen && (
          <div className="flex flex-wrap items-center gap-2 rounded-lg border border-[var(--accent)]/40 bg-[var(--bg-subtle)] p-2.5">
            <input
              value={stratName}
              onChange={(e) => setStratName(e.target.value)}
              maxLength={40}
              placeholder="输入自定义策略名称…"
              className="h-8 min-w-[200px] flex-1 rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] px-2.5 text-xs text-[var(--ink)] focus:border-[var(--accent)] focus:outline-none"
            />
            {editingId ? (
              <>
                <button type="button" className="btn btn-primary h-8 px-3 text-xs" onClick={() => saveCurrent(false)}>
                  覆盖更新
                </button>
                <button type="button" className="btn h-8 px-3 text-xs" onClick={() => saveCurrent(true)}>
                  另存为新策略
                </button>
              </>
            ) : (
              <button type="button" className="btn btn-primary h-8 px-3 text-xs" onClick={() => saveCurrent(true)}>
                确认保存
              </button>
            )}
          </div>
        )}

        {/* 标的 + 区间一行整齐排布 */}
        <div className="flex flex-wrap items-center gap-3 border-t border-[var(--line)] pt-3 text-xs">
          <div className="flex items-center gap-2">
            <span className="font-semibold text-[var(--ink-2)]">回测标的：</span>
            <select aria-label="指数标的" value={spec.target.kind === 'index' ? spec.target.code : ''} onChange={(e) => {
              const index = indices.find(({ code }) => code === e.target.value)
              if (index) setSpec((s) => ({ ...s, target: { kind: 'index', ...index } }))
            }}>
              <option value="" disabled>选择指数</option>
              <IndexOptions indices={indices} />
            </select>
            <div ref={secBoxRef} className="relative w-48">
              <Search className="pointer-events-none absolute top-1/2 left-2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--ink-3)]" />
              <input
                value={secQ}
                onFocus={() => secHits.length > 0 && setOpenSec(true)}
                onChange={(e) => setSecQ(e.target.value)}
                placeholder="搜股票/ETF 如 513180…"
                className="h-7 w-full rounded-lg border border-[var(--line-strong)] bg-[var(--bg-subtle)] pr-2 pl-7 text-xs text-[var(--ink)] placeholder:text-[var(--ink-3)] focus:border-[var(--accent)] focus:outline-none"
              />
              {openSec && secHits.length > 0 && (
                <ul className="absolute top-full right-0 left-0 z-30 mt-1 max-h-56 list-none overflow-y-auto rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] p-1 shadow-lg">
                  {secHits.map((h) => (
                    <li key={h.kind + h.code}>
                      <button
                        type="button"
                        onClick={() => {
                          setSpec((s) => ({ ...s, target: { kind: h.kind as 'stock' | 'fund', code: h.code, name: h.name || h.code } }))
                          setSecQ('')
                          setOpenSec(false)
                        }}
                        className="flex w-full items-center justify-between rounded px-2 py-1.5 text-left text-xs hover:bg-[var(--panel-2)]"
                      >
                        <span className="truncate font-medium text-[var(--ink)]">
                          <span className="mono mr-1.5 text-[var(--accent)]">{h.code}</span>
                          {h.name}
                        </span>
                        <span className="text-[10px] text-[var(--ink-3)]">{h.kind === 'fund' ? 'ETF' : '股票'}</span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
            <span className="tag tag-cold mono">
              当前：{spec.target.name || spec.target.code} ({spec.target.code})
            </span>
          </div>

          <div className="ml-auto flex flex-wrap items-center gap-3">
            <label className="inline-flex items-center gap-1.5 text-[var(--ink-2)]">
              <span>基准</span>
              <select value={spec.benchmark ?? ''} onChange={(e) => setSpec((s) => ({ ...s, benchmark: e.target.value || undefined }))}>
                <option value="">标的买入持有</option>
                <IndexOptions indices={indices} />
              </select>
            </label>
            <label className="inline-flex items-center gap-1.5 text-[var(--ink-2)]">
              <span>起点</span>
              <input
                type="date"
                value={spec.from}
                onChange={(e) => setSpec((s) => ({ ...s, from: e.target.value }))}
                className="h-7 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 text-xs mono text-[var(--ink)]"
              />
            </label>
            <label className="inline-flex items-center gap-1.5 text-[var(--ink-2)]" title="之前为样本内，之后为样本外盲考区间">
              <span>样本外分界</span>
              <input
                type="date"
                value={spec.split}
                onChange={(e) => setSpec((s) => ({ ...s, split: e.target.value }))}
                className="h-7 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 text-xs mono text-[var(--ink)]"
              />
            </label>
            <label className="inline-flex items-center gap-1.5 text-[var(--ink-2)]" title="单边交易费率（基点，5 bps = 万 5）">
              <span>费率(bps)</span>
              <input
                type="number"
                min={0}
                max={200}
                step={5}
                value={spec.costBps}
                onChange={(e) => setSpec((s) => ({ ...s, costBps: Math.max(0, e.target.valueAsNumber || 0) }))}
                className="h-7 w-14 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 text-xs mono text-[var(--ink)]"
              />
            </label>
          </div>
        </div>
      </section>

      {/* 第 2 层：宽敞清晰的三列策略构建卡片（买入 | 卖出 | 分批建仓与风控） */}
      <section className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        {(plugins.length > 0 || spec.plugin) && <section className="panel p-4 lg:col-span-3">
          <label className="grid gap-1.5 text-xs">策略执行方式
            <select value={spec.plugin ?? ''} onChange={(e) => setSpec((current) => ({ ...current, plugin: e.target.value || undefined }))}>
              <option value="">可视化规则</option>
              {spec.plugin && !plugins.some((item) => item.name === spec.plugin) && <option value={spec.plugin}>{spec.plugin}（未启用）</option>}
              {plugins.map((item) => <option key={item.name} value={item.name}>{item.label}</option>)}
            </select>
          </label>
          {spec.plugin && <p className="muted text-xs">回测使用此插件返回的每日仓位和理由。</p>}
        </section>}
        {!spec.plugin && <>
        {/* 卡片 1：买入条件 */}
        <div className="panel flex flex-col border-t-2 border-t-[var(--cn-up)] p-4">
          <div className="mb-3 flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--ink)]">
              <TrendingUp className="h-4 w-4 text-[var(--cn-up)]" />
              买入 / 加仓条件
            </span>
            <div className="seg">
              <button className={spec.buyLogic === 'and' ? 'on' : ''} onClick={() => setSpec((s) => ({ ...s, buyLogic: 'and' }))}>
                全部满足
              </button>
              <button className={spec.buyLogic === 'or' ? 'on' : ''} onClick={() => setSpec((s) => ({ ...s, buyLogic: 'or' }))}>
                任一满足
              </button>
            </div>
          </div>
          <div className="flex-1 space-y-2">
            {spec.buyRules.map((r, idx) => (
              <RuleRow
                key={idx}
                rule={r}
                side="buy"
                onChange={(next) => setSpec((s) => ({ ...s, buyRules: s.buyRules.map((x, i) => (i === idx ? next : x)) }))}
                onRemove={() => setSpec((s) => ({ ...s, buyRules: s.buyRules.filter((_, i) => i !== idx) }))}
              />
            ))}
          </div>
          <button
            type="button"
            className="btn btn-ghost mt-3 h-8 w-full justify-center border border-dashed border-[var(--line-strong)] text-xs"
            onClick={() => setSpec((s) => ({ ...s, buyRules: [...s.buyRules, RULE_DEFS.bias.defaultRule('buy')] }))}
          >
            <Plus className="h-3.5 w-3.5" />
            添加买入因子（支持 16 种指标）
          </button>
        </div>

        {/* 卡片 2：卖出条件 */}
        <div className="panel flex flex-col border-t-2 border-t-[var(--cn-down)] p-4">
          <div className="mb-3 flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--ink)]">
              <TrendingDown className="h-4 w-4 text-[var(--cn-down)]" />
              卖出 / 减仓条件
            </span>
            <div className="seg">
              <button className={spec.sellLogic === 'or' ? 'on' : ''} onClick={() => setSpec((s) => ({ ...s, sellLogic: 'or' }))}>
                任一满足
              </button>
              <button className={spec.sellLogic === 'and' ? 'on' : ''} onClick={() => setSpec((s) => ({ ...s, sellLogic: 'and' }))}>
                全部满足
              </button>
            </div>
          </div>
          <div className="flex-1 space-y-2">
            {spec.sellRules.map((r, idx) => (
              <RuleRow
                key={idx}
                rule={r}
                side="sell"
                onChange={(next) => setSpec((s) => ({ ...s, sellRules: s.sellRules.map((x, i) => (i === idx ? next : x)) }))}
                onRemove={() => setSpec((s) => ({ ...s, sellRules: s.sellRules.filter((_, i) => i !== idx) }))}
              />
            ))}
            {spec.sellRules.length === 0 && (
              <div className="rounded-lg border border-dashed border-[var(--line)] p-3 text-center text-xs text-[var(--ink-3)]">
                未设指标卖出条件时，将仅靠右侧止盈/止损规则离场
              </div>
            )}
          </div>
          <button
            type="button"
            className="btn btn-ghost mt-3 h-8 w-full justify-center border border-dashed border-[var(--line-strong)] text-xs"
            onClick={() => setSpec((s) => ({ ...s, sellRules: [...s.sellRules, RULE_DEFS.rsi.defaultRule('sell')] }))}
          >
            <Plus className="h-3.5 w-3.5" />
            添加卖出因子
          </button>
        </div>

        {/* 卡片 3：分批建仓与止盈止损风控 */}
        <div className="panel flex flex-col border-t-2 border-t-[var(--accent)] p-4">
          <div className="mb-3 flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--ink)]">
              <Layers className="h-4 w-4 text-[var(--accent)]" />
              分批仓位与风控
            </span>
            <div className="seg">
              <button
                className={isPhased ? 'on' : ''}
                onClick={() =>
                  setSpec((s) => ({
                    ...s,
                    buyStepPct: s.buyStepPct && s.buyStepPct < s.positionPct ? s.buyStepPct : 0.3,
                    cooldownDays: s.cooldownDays || 5,
                  }))
                }
              >
                分批建仓
              </button>
              <button
                className={!isPhased ? 'on' : ''}
                onClick={() => setSpec((s) => ({ ...s, buyStepPct: 0, sellStepPct: 0, cooldownDays: 0, addDropPct: 0 }))}
              >
                一次性满仓
              </button>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-x-3 gap-y-2 text-xs">
            <label className="flex flex-col gap-1">
              <span className="text-[11px] text-[var(--ink-2)]">仓位上限 (%)</span>
              <input
                type="number"
                min={10}
                max={100}
                step={10}
                value={Math.round(spec.positionPct * 100)}
                onChange={(e) => setSpec((s) => ({ ...s, positionPct: Math.min(1, Math.max(0.1, (e.target.valueAsNumber || 100) / 100)) }))}
                className="h-7 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 mono text-[var(--ink)]"
              />
            </label>
            <label className="flex flex-col gap-1" title="0 表示一次性买满；例如 30 表示每次买入信号加仓 30%">
              <span className="text-[11px] text-[var(--ink-2)]">单次买入 (%)</span>
              <input
                type="number"
                min={0}
                max={100}
                step={10}
                value={Math.round((spec.buyStepPct ?? 0) * 100)}
                onChange={(e) => setSpec((s) => ({ ...s, buyStepPct: Math.min(s.positionPct, Math.max(0, (e.target.valueAsNumber || 0) / 100)) }))}
                className="h-7 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 mono text-[var(--ink)]"
              />
            </label>
            <label className="flex flex-col gap-1" title="0 表示一次性清仓；例如 50 表示每次卖出信号减半仓">
              <span className="text-[11px] text-[var(--ink-2)]">单次卖出 (%)</span>
              <input
                type="number"
                min={0}
                max={100}
                step={10}
                value={Math.round((spec.sellStepPct ?? 0) * 100)}
                onChange={(e) => setSpec((s) => ({ ...s, sellStepPct: Math.min(1, Math.max(0, (e.target.valueAsNumber || 0) / 100)) }))}
                className="h-7 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 mono text-[var(--ink)]"
              />
            </label>
            <label className="flex flex-col gap-1" title="连续两次加仓/减仓至少间隔的交易日数，防止连续几天一口气买满">
              <span className="text-[11px] text-[var(--ink-2)]">加减仓冷却 (日)</span>
              <input
                type="number"
                min={0}
                max={60}
                step={1}
                value={spec.cooldownDays ?? 0}
                onChange={(e) => setSpec((s) => ({ ...s, cooldownDays: Math.max(0, e.target.valueAsNumber || 0) }))}
                className="h-7 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 mono text-[var(--ink)]"
              />
            </label>
            <label className="flex flex-col gap-1" title="已有底仓时，需较上次买入价再下跌该幅度才加下一批（越跌越买）">
              <span className="text-[11px] text-[var(--ink-2)]">逢跌补仓间隔 (%)</span>
              <input
                type="number"
                min={0}
                max={30}
                step={1}
                value={spec.addDropPct ?? 0}
                onChange={(e) => setSpec((s) => ({ ...s, addDropPct: Math.max(0, e.target.valueAsNumber || 0) }))}
                className="h-7 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 mono text-[var(--ink)]"
              />
            </label>
            <label className="flex flex-col gap-1" title="自持仓最高点回落达到该比例时全部止盈离场（0 关闭）">
              <span className="text-[11px] text-[var(--ink-2)]">移动回撤止盈 (%)</span>
              <input
                type="number"
                min={0}
                max={50}
                step={1}
                value={spec.trailingPct}
                onChange={(e) => setSpec((s) => ({ ...s, trailingPct: Math.max(0, e.target.valueAsNumber || 0) }))}
                className="h-7 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 mono text-[var(--ink)]"
              />
            </label>
            <label className="flex flex-col gap-1" title="跌破持仓均价该比例时全部止损清仓（0 关闭）">
              <span className="text-[11px] text-[var(--ink-2)]">固定止损 (%)</span>
              <input
                type="number"
                min={0}
                max={50}
                step={1}
                value={spec.stopLossPct}
                onChange={(e) => setSpec((s) => ({ ...s, stopLossPct: Math.max(0, e.target.valueAsNumber || 0) }))}
                className="h-7 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 mono text-[var(--ink)]"
              />
            </label>
            <label className="flex flex-col gap-1" title="盈利达到持仓均价该比例时止盈清仓（0 关闭）">
              <span className="text-[11px] text-[var(--ink-2)]">固定止盈 (%)</span>
              <input
                type="number"
                min={0}
                max={300}
                step={5}
                value={spec.takeProfitPct}
                onChange={(e) => setSpec((s) => ({ ...s, takeProfitPct: Math.max(0, e.target.valueAsNumber || 0) }))}
                className="h-7 rounded border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 mono text-[var(--ink)]"
              />
            </label>
          </div>
          <div className="mt-2.5 flex items-center gap-1.5 text-[11px] text-[var(--ink-3)]">
            <ShieldCheck className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />
            <span>
              {isPhased
                ? `当前：每次买 ${Math.round((spec.buyStepPct ?? 0) * 100)}%（上限 ${Math.round(spec.positionPct * 100)}%），冷却 ${spec.cooldownDays ?? 0} 日${(spec.addDropPct ?? 0) > 0 ? `，再跌 ${spec.addDropPct}% 补仓` : ''}`
                : `当前：触发信号一次性建仓 ${Math.round(spec.positionPct * 100)}%`}
            </span>
          </div>
        </div>
        </>}
      </section>

      {error && (
        <div className="error" role="alert">
          {error}
        </div>
      )}

      <StrategyDraft onApply={(draft) => {
        setSpec((current) => ({ ...current, ...draft, plugin: undefined, pluginSettings: undefined }))
        setResult(null)
        setEditingId(undefined)
      }} />
      {!spec.plugin && <StrategyDiagnostics spec={spec} saved={saved} />}

      {/* 第 3 层：全宽回测报告 */}
      {result && (
        <div className="space-y-4">
          <StrategyRebalance key={JSON.stringify(result.spec)} input={{ spec: result.spec }} />
          <StrategyYearly years={result.yearly ?? []} />
          <section className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
            {[
              { label: '累计收益', val: pct(result.summary.totalRet, 1), sub: `基准 ${pct(result.summary.benchRet, 1)}`, cls: result.summary.totalRet >= 0 ? 'up' : 'down' },
              { label: '年化收益', val: pct(result.summary.cagr, 1), sub: `基准 ${pct(result.summary.benchCAGR, 1)}`, cls: result.summary.cagr >= 0 ? 'up' : 'down' },
              { label: '最大回撤', val: pct(result.summary.maxDD, 1), sub: `基准 ${pct(result.summary.benchMaxDD, 1)}`, cls: 'down' },
              { label: '夏普比率', val: result.summary.sharpe.toFixed(2), sub: `耗时 ${elapsedMs}ms`, cls: '' },
              { label: '交易胜率', val: pct(result.summary.winRate, 0), sub: `盈亏比 ${result.summary.profitFactor.toFixed(2)}`, cls: '' },
              { label: '轮次 / 仓位', val: `${result.summary.trades} 轮`, sub: `平均仓位 ${pct(result.summary.exposure, 0)}`, cls: '' },
            ].map((k) => (
              <div key={k.label} className="panel p-3.5">
                <div className="text-[11px] text-[var(--ink-3)]">{k.label}</div>
                <div className={`mt-1 text-lg font-bold mono ${k.cls || 'text-[var(--ink)]'}`}>{k.val}</div>
                <div className="mt-0.5 text-[11px] mono text-[var(--ink-3)]">{k.sub}</div>
              </div>
            ))}
          </section>

          <div className="tabs-bar" role="tablist" aria-label="单标的回测结果">
            <button type="button" role="tab" aria-selected={resultTab === 'summary'} className={`tab-btn ${resultTab === 'summary' ? 'on' : ''}`} onClick={() => setResultTab('summary')}>回测明细</button>
            <button type="button" role="tab" aria-selected={resultTab === 'visuals'} className={`tab-btn ${resultTab === 'visuals' ? 'on' : ''}`} onClick={() => setResultTab('visuals')}>专业图表</button>
          </div>
          {resultTab === 'visuals' ? <BacktestVisuals dates={result.dates} equity={result.equity} benchEquity={result.benchEquity}
            position={result.position} trades={trades} label={stratName.trim() || '自定义策略'} /> : <>
          {equityOption && (
            <section className="panel overflow-hidden">
              <div className="panel-head border-b border-[var(--line)]">
                <strong>策略净值与回撤对比</strong>
                <span className="muted text-xs mono">
                  {result.spec.target.name || result.spec.target.code} · {result.from} ~ {result.to}（{result.days} 个交易日）
                </span>
              </div>
              <div className="p-3">
                <EChart option={equityOption} height={380} />
              </div>
            </section>
          )}

          {periodRows.length > 0 && (
            <section className="panel overflow-hidden">
              <div className="panel-head border-b border-[var(--line)]">
                <strong>全区间 / 样本内 / 样本外分段检验</strong>
                <span className="muted text-xs">样本外表现同样跑赢基准，说明策略未过拟合</span>
              </div>
              <div className="table-scroll">
                <table className="table static">
                  <thead>
                    <tr>
                      <th>区间</th>
                      <th>起止日期</th>
                      <th className="num">策略总收益</th>
                      <th className="num">基准总收益</th>
                      <th className="num">策略年化</th>
                      <th className="num">最大回撤</th>
                      <th className="num">夏普</th>
                      <th className="num">胜率</th>
                      <th className="num">交易轮次</th>
                    </tr>
                  </thead>
                  <tbody>
                    {periodRows.map(({ label, m }) => (
                      <tr key={label}>
                        <td className="font-medium">{label}</td>
                        <td className="mono small text-[var(--ink-2)]">
                          {m.from} ~ {m.to}
                        </td>
                        <td className={`num mono font-semibold ${m.totalRet >= 0 ? 'up' : 'down'}`}>{pct(m.totalRet, 1)}</td>
                        <td className="num mono text-[var(--ink-2)]">{pct(m.benchRet, 1)}</td>
                        <td className={`num mono ${m.cagr >= 0 ? 'up' : 'down'}`}>{pct(m.cagr, 1)}</td>
                        <td className="num mono down">{pct(m.maxDD, 1)}</td>
                        <td className="num mono">{m.sharpe.toFixed(2)}</td>
                        <td className="num mono">{pct(m.winRate, 0)}</td>
                        <td className="num mono">{m.trades}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          )}

          {signalOption && (
            <section className="panel overflow-hidden">
              <div className="panel-head border-b border-[var(--line)]">
                <strong>标的买卖点与分批仓位阶梯图</strong>
                <span className="muted text-xs">红三角 ▲ 建仓/加仓 · 绿倒三角 ▼ 减仓/清仓（悬停查看具体仓位与触发因子）</span>
              </div>
              <div className="p-3">
                <EChart option={signalOption} height={360} />
              </div>
            </section>
          )}

          <section className="panel overflow-hidden">
            <div className="panel-head border-b border-[var(--line)]">
              <strong>逐轮交易明细（{trades.length} 轮）</strong>
            </div>
            {trades.length === 0 ? (
              <div className="empty">当前规则组合在选定区间内未触发任何交易，请放宽买入条件或调整区间。</div>
            ) : (
              <div className="table-scroll max-h-96 overflow-y-auto">
                <table className="table static">
                  <thead>
                    <tr>
                      <th>首次买入</th>
                      <th className="num">建仓均价</th>
                      <th className="num">分批</th>
                      <th>买入触发因子</th>
                      <th>清仓日期</th>
                      <th className="num">清仓价</th>
                      <th>离场触发原因</th>
                      <th className="num">持有</th>
                      <th className="num">本轮收益</th>
                      <th>看盘</th>
                    </tr>
                  </thead>
                  <tbody>
                    {trades
                      .slice()
                      .reverse()
                      .map((tr, idx) => (
                        <tr key={idx}>
                          <td className="mono small nowrap">{tr.buyDate}</td>
                          <td className="num mono small">{tr.buyPrice.toFixed(2)}</td>
                          <td className="num mono small">{tr.tranches && tr.tranches > 1 ? `${tr.tranches}批` : '1批'}</td>
                          <td className="small text-[var(--ink-2)]">{tr.buyWhy}</td>
                          <td className="mono small nowrap">
                            {tr.sellDate}
                            {tr.open && <span className="tag tag-cold ml-1 text-[10px]">持仓中</span>}
                          </td>
                          <td className="num mono small">{tr.sellPrice.toFixed(2)}</td>
                          <td className="small text-[var(--ink-2)]">{tr.sellWhy}</td>
                          <td className="num mono small">{tr.holdDays}天</td>
                          <td className={`num mono small font-semibold ${tr.ret >= 0 ? 'up' : 'down'}`}>{pct(tr.ret, 2)}</td>
                          <td className="nowrap"><a className="btn btn-ghost" href={`#/quote?${new URLSearchParams({
                            kind: result.spec.target.kind, code: result.spec.target.code, date: tr.buyDate, end: tr.sellDate, ...(tr.open ? { open: '1' } : {}),
                          })}`}><CandlestickChart className="h-3.5 w-3.5" aria-hidden />定位 K 线</a></td>
                        </tr>
                      ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
          </>}
        </div>
      )}
    </div>
  )
}
