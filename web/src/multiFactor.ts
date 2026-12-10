// 多因子截面回测前端纯函数（node --test 见 c4Batch.test.mjs）。
import type { MultiFactorSpec, MultiFactorSummary } from './api'

export const MF_FACTORS: [string, string][] = [
  ['value', '估值（PE+PB）'], ['pb', '低市净率'], ['quality', '质量（ROE / 低负债）'], ['dividend', '股息率'],
  ['growth', '盈利增长'], ['lowVol', '低波动'], ['momentum', '动量（20/60 日）'],
]

function yearsAgo(n: number, now = new Date()) {
  const d = new Date(now)
  d.setFullYear(d.getFullYear() - n)
  return d.toISOString().slice(0, 10)
}

export function defaultMultiFactorSpec(now = new Date()): MultiFactorSpec {
  return {
    from: yearsAgo(3, now), to: '',
    weights: { value: 30, quality: 30, momentum: 20, lowVol: 20 },
    rebalance: 'monthly', topN: 10, weighting: 'equal',
    excludeST: true, minAvgAmount: 3000, maxPerIndustry: 3, costBps: 10, stampDutyBps: 5,
  }
}

// 只保留支持的因子与 0–100 的有限权重。
export function cleanWeights(weights: Record<string, number> | undefined): Record<string, number> {
  const out: Record<string, number> = {}
  for (const [key] of MF_FACTORS) {
    const v = Number(weights?.[key])
    if (Number.isFinite(v) && v > 0) out[key] = Math.min(100, v)
  }
  return out
}

// 选股器 → 多因子方案（WP-8 U12）：综合打分权重（键名一致，无权重时用默认值）、成交额下限（万元）与 TopN（夹到 3–50）。
export function prefillFromScreener(
  filter: { factorWeights?: Record<string, number>; amtMin?: string | number } | undefined,
  topN?: number,
): Partial<MultiFactorSpec> {
  const spec: Partial<MultiFactorSpec> = {}
  const w = cleanWeights(filter?.factorWeights ?? {})
  if (Object.keys(w).length) spec.weights = w
  const amt = Number(filter?.amtMin)
  if (Number.isFinite(amt) && amt > 0) spec.minAvgAmount = amt
  const n = Math.trunc(Number(topN))
  if (Number.isFinite(n) && n > 0) spec.topN = Math.min(50, Math.max(3, n))
  return spec
}

/** 预填里实际带入了哪些参数（回测页据此说明，不夸大）。 */
export function carriedFromScreener(prefill: Partial<MultiFactorSpec> | undefined): string[] {
  if (!prefill) return []
  return [
    prefill.weights ? '综合打分权重' : '',
    prefill.minAvgAmount != null ? '成交额下限' : '',
    prefill.topN != null ? `持股数量 ${prefill.topN}` : '',
  ].filter(Boolean)
}

const MAX_SCREEN_NOTES = 24
const MAX_SCREEN_NOTE_LENGTH = 80

// screen 是选股页带过来、但多因子引擎无法应用的条件说明（纯文本，回测页只按文本展示）。
export function multiFactorHref(prefill?: Partial<MultiFactorSpec>, screen?: string[]): string {
  const q = new URLSearchParams({ workbench: 'multifactor' })
  if (prefill && Object.keys(prefill).length) q.set('mf', JSON.stringify(prefill))
  const notes = parseScreenNotes(screen?.length ? JSON.stringify(screen) : null)
  if (notes) q.set('screen', JSON.stringify(notes))
  return `#/backtest?${q.toString()}`
}

export function parseScreenNotes(raw: string | null | undefined): string[] | undefined {
  if (!raw) return undefined
  let arr: unknown
  try { arr = JSON.parse(raw) } catch { return undefined }
  if (!Array.isArray(arr)) return undefined
  const out = arr.filter((x): x is string => typeof x === 'string').map((x) => x.trim().slice(0, MAX_SCREEN_NOTE_LENGTH)).filter(Boolean).slice(0, MAX_SCREEN_NOTES)
  return out.length ? out : undefined
}

// 解析 URL 中的预填参数：只接受已知字段与合法取值，其余丢弃。
export function parsePrefill(raw: string | null | undefined): Partial<MultiFactorSpec> | undefined {
  if (!raw) return undefined
  let obj: Record<string, unknown> | null
  try { obj = JSON.parse(raw) } catch { return undefined }
  if (!obj || typeof obj !== 'object') return undefined
  const out: Record<string, unknown> = {}
  if (obj.weights) {
    const w = cleanWeights(obj.weights as Record<string, number>)
    if (Object.keys(w).length) out.weights = w
  }
  const num = (k: string, lo: number, hi: number) => { const v = Number(obj[k]); if (Number.isFinite(v) && v >= lo && v <= hi) out[k] = v }
  num('minAvgAmount', 0, 1e7)
  num('topN', 3, 50)
  num('maxPerIndustry', 0, 50)
  return Object.keys(out).length ? out as Partial<MultiFactorSpec> : undefined
}

export function totalWeight(weights: Record<string, number> | undefined): number {
  return Object.values(weights ?? {}).reduce((s, v) => s + (Number(v) || 0), 0)
}

// 结果摘要卡片（百分比字段为小数）。
export function summaryTiles(s: MultiFactorSummary | undefined): [string, string][] {
  if (!s) return []
  const pct = (x: number | null | undefined) => (x == null || !Number.isFinite(x) ? '—' : `${(x * 100).toFixed(2)}%`)
  const num = (x: number | null | undefined) => (x == null || !Number.isFinite(x) ? '—' : x.toFixed(2))
  return [
    ['年化收益', pct(s.cagr)], ['沪深300 年化', pct(s.benchCAGR)], ['年化超额', pct(s.excessCAGR)],
    ['年化波动', pct(s.vol)], ['最大回撤', pct(s.maxDD)], ['夏普', num(s.sharpe)], ['信息比率', num(s.infoRatio)],
    ['年化单边换手', `${num(s.annualTurnover)} 倍`], ['累计交易成本', pct(s.totalCost)],
  ]
}
