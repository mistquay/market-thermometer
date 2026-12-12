import type { Num } from './api'

export function fmtNumber(value: number | null | undefined, digits = 2): string {
  return value == null || !Number.isFinite(value) ? '—' : value.toFixed(digits)
}
export function round(value: number, digits = 2): number {
  const factor = 10 ** digits
  return Math.round(value * factor) / factor
}
export function num(value: number | null | undefined, digits = 2): string { return fmtNumber(value, digits) }
/** 不带正号的百分比（权重、仓位、胜率、波动等）。 */
export function pct(value: number | null | undefined, digits = 1): string { return value == null || !Number.isFinite(value) ? '—' : `${(value * 100).toFixed(digits)}%` }
/** 涨跌方向 class（up/down/空串），|x| < eps 视为持平。 */
export function dir(x: number | null | undefined, eps = 0.0005): '' | 'up' | 'down' {
  if (x == null || !Number.isFinite(x) || Math.abs(x) < eps) return ''
  return x > 0 ? 'up' : 'down'
}
/** 证券类型中文名（组合、看盘等共用）。 */
export const SECURITY_KIND_TEXT: Record<string, string> = { stock: '股票', fund: '场内基金', ofund: '场外基金', index: '指数' }
/** 涨跌类百分比：正数带 +，0 与负数不加（0 显示为 0.0%）。 */
export function signedPct(value: number | null | undefined, digits = 1): string { return value == null || !Number.isFinite(value) ? '—' : `${value > 0 ? '+' : ''}${(value * 100).toFixed(digits)}%` }
export function price(value: number | null | undefined, digits = 2): string { return fmtNumber(value, digits) }
/** 人民币金额：千分位 + 固定小数位（模拟盘、跟单等）。 */
export function money(value: number | null | undefined, digits = 2): string { return value == null || !Number.isFinite(value) ? '—' : value.toLocaleString('zh-CN', { minimumFractionDigits: digits, maximumFractionDigits: digits }) }
/** 盈亏类人民币金额：正数带 +，0 与负数同 money（色弱用户靠符号而不只靠红绿区分盈亏）。 */
export function signedMoney(value: number | null | undefined, digits = 2): string {
  const text = money(value, digits)
  return value != null && Number.isFinite(value) && value > 0 ? `+${text}` : text
}
/** 美元金额（Polymarket 模拟盘 / 评估）：$ 前缀、负数用 − 号、不加千分位，例如 −$12.50。 */
export function usdMoney(value: number | null | undefined, digits = 2): string {
  if (value == null || !Number.isFinite(value)) return '—'
  return `${value < 0 ? '−' : ''}$${Math.abs(value).toFixed(digits)}`
}
export function bigNum(value: number | null | undefined, digits = 1): string {
  if (value == null || !Number.isFinite(value)) return '—'
  const abs = Math.abs(value)
  if (abs >= 1e8) return `${(value / 1e8).toFixed(digits)} 亿`
  if (abs >= 1e4) return `${(value / 1e4).toFixed(digits)} 万`
  return value.toLocaleString('zh-CN', { maximumFractionDigits: digits })
}
export function isFiniteNum(value: Num): value is number { return value != null && Number.isFinite(value) }

// v4 P18（复评 P2-7）：加密页的时间与顶栏时钟、Polymarket 页一致，一律按北京时间显示（不用 toISOString 的 UTC，也不跟浏览器时区）。
const SH_PARTS = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai', hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
/** 毫秒时间戳 → 北京时间“YYYY-MM-DD HH:MM”（dateOnly 时只要日期）。 */
export function beijingStamp(ms: number, dateOnly = false): string {
  if (!Number.isFinite(ms)) return '—'
  const p = Object.fromEntries(SH_PARTS.formatToParts(new Date(ms)).map((x) => [x.type, x.value]))
  const date = `${p.year}-${p.month}-${p.day}`
  return dateOnly ? date : `${date} ${p.hour === '24' ? '00' : p.hour}:${p.minute}`
}
