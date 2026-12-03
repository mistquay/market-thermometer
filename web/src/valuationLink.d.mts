export type ValuationZoom = { startValue: number; endValue: number }
export function valuationZoomRange(visible: { from: string; to: string } | null, dates: string[]): ValuationZoom | null
export function valuationCrosshairIndex(date: string | null, dates: string[]): number | null
export function isDailyOrHigher(interval: string): boolean
export function planValuationFollow(prevEnabled: boolean, enabled: boolean): 'reset' | 'align' | 'none'
export type ValuationFollowAction = { type: 'hideTip' } | { type: 'updateAxisPointer'; currTrigger: 'leave' }
export function valuationFollowPlan(prevEnabled: boolean, enabled: boolean): { action: 'reset' | 'align' | 'none'; actions: ValuationFollowAction[] }
