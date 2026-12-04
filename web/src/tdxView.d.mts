export function flowAmount(value: number | null | undefined): string
export function flowSignClass(value: number | null | undefined): '' | 'up' | 'down'
export function beijingTimeLabel(ms: number | null | undefined): string
export function inCnTradingSession(nowMs: number | null | undefined): boolean
export function shouldAutoRefresh(nowMs: number | null | undefined, hidden: boolean): boolean
export function topBoardValueText(type: string, value: number | null | undefined): string
export function splitBoardTags(names: string[], max?: number): { visible: string[]; extraCount: number; extraLabel: string; extraTitle: string }
export function industrySourceLabel(source: string | undefined): string
export function benchmarkSourceLabel(source: string | undefined): string