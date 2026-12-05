import type { DerivativesSignal } from './api'

export function panelVenue(pageVenue: string, perpVenues: string[] | undefined | null): string
export function triggeredSignals(signals: DerivativesSignal[] | undefined | null): DerivativesSignal[]
export function insufficientSignals(signals: DerivativesSignal[] | undefined | null): DerivativesSignal[]
export function signalBadgeLabel(kind: string): string
export function liqSideLabel(side: string): string
export function liqSideTitle(side: string): string
export function liqTimeLabel(ms: number): string
export function chartTimeLabel(ms: number): string
export function fmtRatePct(rate: number | null | undefined): string
export function fmtAnnualPct(annual: number | null | undefined): string
export function fmtUsdAbbr(value: number | null | undefined): string
export function cryptoPriceDigits(p: number): number
export function fmtLiqPrice(price: number | null | undefined): string
export function fmtLiqQty(qty: number | null | undefined): string
export const LIQ_WINDOW_MS: number
export type LiqRow =
  | { kind: 'liq'; time: number; side: 'long' | 'short'; price: number; qty: number | null; qtyUsd: number | null }
  | { kind: 'summary'; count: number; qtyUsd: number; qtyUsdMissing: number; from: number; to: number }
export function liqTotals(rows: LiqRow[] | undefined | null, nowMs: number): { long: number; short: number }
export function liqSummaryText(s: { count: number; qtyUsd: number; qtyUsdMissing: number; from: number; to: number } | null | undefined): string
export const BASIS_POINT_RATIO: number
export function basisIncomplete(basis: unknown[] | undefined | null, days?: number): boolean
export const PERP_SETTINGS_HREF: string
