// 复合告警条件元数据（纯函数，node --test 见 compositeConditions.test.mjs）。
// 与后端 store.CompositeAlert.Validate 保持一致：标的类别、比较符、阈值选项与评估方式。
import type { CompositeCondition, CompositeMetric } from './api'

export type MetricMeta = { label: string; kinds: CompositeCondition['kind'][]; ops: CompositeCondition['op'][]; mode: 'realtime' | 'close' | 'perp'; thresholds?: [number, string][]; window?: boolean; venue?: boolean; note?: string }

const ALL_KINDS: CompositeCondition['kind'][] = ['stock', 'fund', 'crypto', 'index']
const ALL_OPS: CompositeCondition['op'][] = ['gte', 'lte', 'gt', 'lt', 'cross_up', 'cross_down']
const LEVEL_OPS: CompositeCondition['op'][] = ['gte', 'lte', 'gt', 'lt']

export const OP_LABELS: Record<CompositeCondition['op'], string> = { gte: '≥', lte: '≤', gt: '>', lt: '<', cross_up: '上穿', cross_down: '下穿' }

// mode：realtime 盘中实时；close 交易日收盘后评估。
export const COMPOSITE_METRICS: Record<CompositeMetric, MetricMeta> = {
  price: { label: '价格', kinds: ALL_KINDS, ops: LEVEL_OPS, mode: 'realtime' },
  change_pct: { label: '涨跌幅 (%)', kinds: ALL_KINDS, ops: LEVEL_OPS, mode: 'realtime' },
  ma20: { label: 'MA20', kinds: ['stock', 'fund'], ops: ALL_OPS, mode: 'close' },
  rsi14: { label: 'RSI(14)', kinds: ['stock', 'fund'], ops: ALL_OPS, mode: 'close' },
  valuation_pct: { label: '估值分位 (%)', kinds: ['stock', 'fund'], ops: ALL_OPS, mode: 'close' },
  factor_rank: { label: '综合因子排名 (%)', kinds: ['stock'], ops: ALL_OPS, mode: 'close' },
  thermo_tier: { label: '温度计档位（1便宜 / 2合理 / 3昂贵）', kinds: ['stock', 'fund', 'index'], ops: ALL_OPS, mode: 'close' },
  funding_annual: { label: '永续资金费率年化 (%)', kinds: ['crypto'], ops: LEVEL_OPS, mode: 'perp', venue: true },
  oi_growth_24h: { label: '永续持仓量 24h 增幅 (%)', kinds: ['crypto'], ops: LEVEL_OPS, mode: 'perp', venue: true },
  basis_pct: { label: '永续期现基差 (%)', kinds: ['crypto'], ops: LEVEL_OPS, mode: 'perp', venue: true },
  perp_signal: { label: '杠杆共振信号', kinds: ['crypto'], ops: ['gte', 'lte'], mode: 'perp', venue: true, thresholds: [[1, '过热'], [-1, '冰点']] },
  news_important: { label: '关联新闻/公告最高重要度', kinds: ['stock', 'fund'], ops: ['gte'], mode: 'close', thresholds: [[1, '一般及以上'], [2, '重要及以上'], [3, '突发']], window: true },
}

export const DEFAULT_NEWS_WINDOW_HOURS: number = 24

export function metricMeta(metric: string): MetricMeta {
  return COMPOSITE_METRICS[metric as CompositeMetric] ?? { label: metric, kinds: ALL_KINDS, ops: ALL_OPS, mode: 'close' }
}

// 可选指标：适用于该标的类别的指标；当前已选但不适用的指标仍保留并标注，避免编辑旧规则时被静默改写。
export function metricOptions(condition: CompositeCondition): [CompositeMetric, string][] {
  return (Object.entries(COMPOSITE_METRICS) as [CompositeMetric, MetricMeta][])
    .filter(([value, meta]) => meta.kinds.includes(condition.kind) || value === condition.metric)
    .map(([value, meta]): [CompositeMetric, string] => [value, meta.kinds.includes(condition.kind) ? meta.label : `${meta.label}（不适用于此标的）`])
}

export function opsFor(metric: string): CompositeCondition['op'][] {
  return metricMeta(metric).ops
}

// 切换类别 / 指标后把比较符、阈值与窗口规整到合法取值。
export function normalizeCondition(condition: CompositeCondition): CompositeCondition {
  let next = { ...condition }
  if (!metricMeta(next.metric).kinds.includes(next.kind)) {
    const first = Object.entries(COMPOSITE_METRICS).find(([, meta]) => meta.kinds.includes(next.kind))
    next.metric = first ? first[0] as CompositeMetric : 'price'
  }
  const meta = metricMeta(next.metric)
  if (!meta.ops.includes(next.op)) next.op = meta.ops[0]
  if (meta.thresholds && !meta.thresholds.some(([v]) => v === next.threshold)) next.threshold = meta.thresholds[0][0]
  if (next.metric === 'perp_signal') next.op = next.threshold < 0 ? 'lte' : 'gte'
  if (!meta.venue) delete next.venue
  if (meta.window) next.windowHours = next.windowHours || DEFAULT_NEWS_WINDOW_HOURS
  else delete next.windowHours
  return next
}

export function isCloseMetric(metric: string): boolean {
  return metricMeta(metric).mode === 'close'
}

export function isPerpMetric(metric: string): boolean {
  return metricMeta(metric).mode === 'perp'
}

export const PERP_NOTE: string = '永续指标每 5 分钟用本地永续数据评估，只能与其他永续指标组合；永续未启用或数据过期时不触发'

// 永续面板「设为告警」的预填规则：杠杆过热 = 共振信号过热 + 资金费率年化 ≥ 30%；冰点 = 共振冰点 + 年化 ≤ -30%。
export function perpAlertPreset(symbol: string, venue: string, kind: 'overheat' | 'freeze' = 'overheat'): { name: string; conditions: CompositeCondition[] } {
  const base = { kind: 'crypto' as const, code: symbol, venue }
  if (kind === 'freeze') {
    return { name: `${symbol} 杠杆冰点`, conditions: [{ ...base, metric: 'perp_signal', op: 'lte', threshold: -1 }, { ...base, metric: 'funding_annual', op: 'lte', threshold: -30 }] }
  }
  return { name: `${symbol} 杠杆过热`, conditions: [{ ...base, metric: 'perp_signal', op: 'gte', threshold: 1 }, { ...base, metric: 'funding_annual', op: 'gte', threshold: 30 }] }
}

// 条件的中文描述，用于规则列表。
export function describeCondition(condition: CompositeCondition): string {
  const meta = metricMeta(condition.metric)
  const threshold = meta.thresholds?.find(([v]) => v === condition.threshold)?.[1] ?? condition.threshold
  const window = meta.window ? `近 ${condition.windowHours || DEFAULT_NEWS_WINDOW_HOURS} 小时` : ''
  const venue = meta.venue && condition.venue ? `${condition.venue === 'okx' ? 'OKX' : '币安'} ` : ''
  return `${condition.code} ${venue}${window}${meta.label} ${OP_LABELS[condition.op] ?? condition.op} ${threshold}`
}
