// X4：合约指标面板纯逻辑——面板交易所默认、信号 status 过滤、强平行文案/5 分钟合计/汇总文案、
// 基差数据不足判断与数值格式化。UI 组件只消费这些结果。

// panelVenue：面板默认交易所（跟随页面选择）。页面 venue 为 okx/binance 且在 perp.venues 里时用之；
// 否则（自动或不在列表）用 perp.venues[0]。perp.venues 为空返回 ''。
export function panelVenue(pageVenue, perpVenues) {
  const list = Array.isArray(perpVenues) ? perpVenues.filter(v => v === 'okx' || v === 'binance') : []
  if (list.length === 0) return ''
  if ((pageVenue === 'okx' || pageVenue === 'binance') && list.includes(pageVenue)) return pageVenue
  return list[0]
}

// 只把 status==='triggered' 当信号（RQ4）；insufficient 仅用于「数据不足」说明，不做徽标。
export function triggeredSignals(signals) {
  return (Array.isArray(signals) ? signals : []).filter(s => s && s.status === 'triggered')
}
export function insufficientSignals(signals) {
  return (Array.isArray(signals) ? signals : []).filter(s => s && s.status === 'insufficient')
}
export function signalBadgeLabel(kind) {
  return kind === 'overheat' ? '杠杆过热' : kind === 'freeze' ? '冰点' : ''
}

// liqSideLabel：强平行方向文案（side 统一 long=多头被强平 / short=空头被强平）。
export function liqSideLabel(side) {
  return side === 'long' ? '多头爆仓' : side === 'short' ? '空头爆仓' : '—'
}

// 数值格式化：费率 4 位小数百分比、年化 1 位百分比、金额按万/亿缩写、价格按加密精度。
export function fmtRatePct(rate) {
  return rate == null || !Number.isFinite(rate) ? '—' : `${(rate * 100).toFixed(4)}%`
}
export function fmtAnnualPct(annual) {
  return annual == null || !Number.isFinite(annual) ? '—' : `${(annual * 100).toFixed(1)}%`
}
export function fmtUsdAbbr(value) {
  if (value == null || !Number.isFinite(value)) return '—'
  const abs = Math.abs(value)
  if (abs >= 1e8) return `${(value / 1e8).toFixed(1)} 亿`
  if (abs >= 1e4) return `${(value / 1e4).toFixed(1)} 万`
  return value.toLocaleString('en-US', { maximumFractionDigits: 2 })
}
export function cryptoPriceDigits(p) {
  return p >= 100 ? 2 : p >= 1 ? 4 : 6
}
export function fmtLiqPrice(price) {
  return price == null || !Number.isFinite(price) ? '—' : price.toFixed(cryptoPriceDigits(price))
}
export function fmtLiqQty(qty) {
  if (qty == null || !Number.isFinite(qty)) return '—'
  return qty.toFixed(6).replace(/0+$/, '').replace(/\.$/, '')
}

// liqTotals：最近 5 分钟多头/空头爆仓金额合计（只累加非空金额；汇总行无方向不计入）。
export const LIQ_WINDOW_MS = 5 * 60 * 1000
export function liqTotals(rows, nowMs) {
  const cutoff = nowMs - LIQ_WINDOW_MS
  let long = 0
  let short = 0
  for (const r of Array.isArray(rows) ? rows : []) {
    if (!r || r.kind !== 'liq' || r.time < cutoff) continue
    if (r.qtyUsd == null || !Number.isFinite(r.qtyUsd)) continue
    if (r.side === 'long') long += r.qtyUsd
    else if (r.side === 'short') short += r.qtyUsd
  }
  return { long, short }
}

// liqSummaryText：限流汇总行文案（含 qtyUsdMissing）。例「1 秒内 35 笔，合计 $1.2 万，其中 2 笔金额未知」。
export function liqSummaryText(s) {
  if (!s) return ''
  const secs = Math.max(1, Math.round((s.to - s.from) / 1000))
  let text = `${secs} 秒内 ${s.count} 笔`
  if (s.qtyUsd > 0) text += `，合计 $${fmtUsdAbbr(s.qtyUsd)}`
  if (s.qtyUsdMissing > 0) text += `，其中 ${s.qtyUsdMissing} 笔金额未知`
  return text
}

// basisIncomplete：基差点数少于 24 时提示「该交易所现货数据不足，基差序列不完整」。
export const BASIS_MIN_POINTS = 24
export function basisIncomplete(basis) {
  return (Array.isArray(basis) ? basis.length : 0) < BASIS_MIN_POINTS
}