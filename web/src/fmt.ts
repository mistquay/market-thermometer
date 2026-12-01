import type { Num } from './api'

export function fmtNumber(value: number | null | undefined, digits = 2): string {
  return value == null || !Number.isFinite(value) ? '—' : value.toFixed(digits)
}
export function round(value: number, digits = 2): number {
  const factor = 10 ** digits
  return Math.round(value * factor) / factor
}
export function num(value: number | null | undefined, digits = 2): string { return fmtNumber(value, digits) }
export function pct(value: number | null | undefined, digits = 1): string { return value == null || !Number.isFinite(value) ? '—' : `${(value * 100).toFixed(digits)}%` }
export function signedPct(value: number | null | undefined, digits = 1): string { return value == null || !Number.isFinite(value) ? '—' : `${value >= 0 ? '+' : ''}${(value * 100).toFixed(digits)}%` }
export function price(value: number | null | undefined, digits = 2): string { return fmtNumber(value, digits) }
export function money(value: number | null | undefined, digits = 2): string { return value == null || !Number.isFinite(value) ? '—' : value.toLocaleString('zh-CN', { minimumFractionDigits: digits, maximumFractionDigits: digits }) }
export function bigNum(value: number | null | undefined, digits = 1): string {
  if (value == null || !Number.isFinite(value)) return '—'
  const abs = Math.abs(value)
  if (abs >= 1e8) return `${(value / 1e8).toFixed(digits)} 亿`
  if (abs >= 1e4) return `${(value / 1e4).toFixed(digits)} 万`
  return value.toLocaleString('zh-CN', { maximumFractionDigits: digits })
}
export function isFiniteNum(value: Num): value is number { return value != null && Number.isFinite(value) }
