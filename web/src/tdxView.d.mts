export function flowAmount(value: number | null | undefined): string
export function flowSignClass(value: number | null | undefined): '' | 'up' | 'down'
export function beijingTimeLabel(ms: number | null | undefined): string
export function inCnTradingSession(nowMs: number | null | undefined): boolean
export function shouldAutoRefresh(nowMs: number | null | undefined, hidden: boolean): boolean
export function topBoardValueText(type: string, value: number | null | undefined): string