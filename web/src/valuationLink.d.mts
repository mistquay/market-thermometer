export type ValuationZoom = { startValue: number; endValue: number }
export function valuationZoomRange(visible: { from: string; to: string } | null, dates: string[]): ValuationZoom | null
export function valuationCrosshairIndex(date: string | null, dates: string[]): number | null
export function isDailyOrHigher(interval: string): boolean
