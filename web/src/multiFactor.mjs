// 多因子截面回测前端纯函数（node --test 见 c4Batch.test.mjs）。

export const MF_FACTORS = [
  ['value', '估值（PE+PB）'], ['pb', '低市净率'], ['quality', '质量（ROE / 低负债）'], ['dividend', '股息率'],
  ['growth', '盈利增长'], ['lowVol', '低波动'], ['momentum', '动量（20/60 日）'],
]

function yearsAgo(n, now = new Date()) {
  const d = new Date(now)
  d.setFullYear(d.getFullYear() - n)
  return d.toISOString().slice(0, 10)
}

export function defaultMultiFactorSpec(now = new Date()) {
  return {
    from: yearsAgo(3, now), to: '',
    weights: { value: 30, quality: 30, momentum: 20, lowVol: 20 },
    rebalance: 'monthly', topN: 10, weighting: 'equal',
    excludeST: true, minAvgAmount: 3000, maxPerIndustry: 3, costBps: 10, stampDutyBps: 5,
  }
}

// 只保留支持的因子与 0–100 的有限权重。
export function cleanWeights(weights) {
  const out = {}
  for (const [key] of MF_FACTORS) {
    const v = Number(weights?.[key])
    if (Number.isFinite(v) && v > 0) out[key] = Math.min(100, v)
  }
  return out
}

// 选股器综合打分权重 → 多因子方案（键名一致）；无权重时用默认值。附带选股器的成交额下限（万元）。
export function prefillFromScreener(factorWeights, amtMin) {
  const spec = {}
  const w = cleanWeights(factorWeights ?? {})
  if (Object.keys(w).length) spec.weights = w
  const amt = Number(amtMin)
  if (Number.isFinite(amt) && amt > 0) spec.minAvgAmount = amt
  return spec
}

export function multiFactorHref(prefill) {
  const q = new URLSearchParams({ workbench: 'multifactor' })
  if (prefill && Object.keys(prefill).length) q.set('mf', JSON.stringify(prefill))
  return `#/backtest?${q.toString()}`
}

// 解析 URL 中的预填参数：只接受已知字段与合法取值，其余丢弃。
export function parsePrefill(raw) {
  if (!raw) return undefined
  let obj
  try { obj = JSON.parse(raw) } catch { return undefined }
  if (!obj || typeof obj !== 'object') return undefined
  const out = {}
  if (obj.weights) {
    const w = cleanWeights(obj.weights)
    if (Object.keys(w).length) out.weights = w
  }
  const num = (k, lo, hi) => { const v = Number(obj[k]); if (Number.isFinite(v) && v >= lo && v <= hi) out[k] = v }
  num('minAvgAmount', 0, 1e7)
  num('topN', 3, 50)
  num('maxPerIndustry', 0, 50)
  return Object.keys(out).length ? out : undefined
}

export function totalWeight(weights) {
  return Object.values(weights ?? {}).reduce((s, v) => s + (Number(v) || 0), 0)
}

// 结果摘要卡片（百分比字段为小数）。
export function summaryTiles(s) {
  if (!s) return []
  const pct = (x) => (x == null || !Number.isFinite(x) ? '—' : `${(x * 100).toFixed(2)}%`)
  const num = (x) => (x == null || !Number.isFinite(x) ? '—' : x.toFixed(2))
  return [
    ['年化收益', pct(s.cagr)], ['沪深300 年化', pct(s.benchCAGR)], ['年化超额', pct(s.excessCAGR)],
    ['年化波动', pct(s.vol)], ['最大回撤', pct(s.maxDD)], ['夏普', num(s.sharpe)], ['信息比率', num(s.infoRatio)],
    ['年化单边换手', `${num(s.annualTurnover)} 倍`], ['累计交易成本', pct(s.totalCost)],
  ]
}
