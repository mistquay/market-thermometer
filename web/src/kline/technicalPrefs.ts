// K 线技术指标偏好（主图叠加、均线周期、副图）：纯函数，供 TechnicalControls 与单测共用。

export const PANES = { volume: 'VOL', macd: 'MACD', rsi: 'RSI', kdj: 'KDJ' } as const
export type Pane = keyof typeof PANES

/** 可选均线周期；颜色取 styles.css 的 --ma<周期>，两种主题都有定义。 */
export const MA_OPTIONS = [5, 10, 20, 30, 60, 120, 250] as const
/** 默认三条（方案 12.4）：MA5 黄、MA20 蓝、MA60 品红。 */
export const DEFAULT_MA_PERIODS: readonly number[] = [5, 20, 60]

export type TechnicalPreferences = { ma: boolean; maPeriods: number[]; boll: boolean; pane: Pane; relative: boolean }

export const DEFAULT_TECHNICAL: TechnicalPreferences = { ma: true, maPeriods: [...DEFAULT_MA_PERIODS], boll: false, pane: 'volume', relative: false }

export const TECHNICAL_PREFS_KEY = 'mt.klineIndicators'

/** 只保留支持的周期，按从短到长排序去重；一个都不剩时回到默认三条。 */
export function normalizeMaPeriods(raw: unknown): number[] {
  if (!Array.isArray(raw)) return [...DEFAULT_MA_PERIODS]
  const allowed = new Set<number>(MA_OPTIONS)
  const out = MA_OPTIONS.filter((p) => raw.includes(p) && allowed.has(p))
  return out.length ? [...out] : [...DEFAULT_MA_PERIODS]
}

/** 勾选或取消一个周期；最后一条不能取消（要隐藏均线请关掉“MA”）。 */
export function toggleMaPeriod(periods: readonly number[], period: number): number[] {
  if (periods.includes(period)) {
    const rest = periods.filter((p) => p !== period)
    return rest.length ? rest : [...periods]
  }
  return normalizeMaPeriods([...periods, period])
}

export function parseTechnicalPreferences(raw: string | null): TechnicalPreferences {
  let stored: Partial<TechnicalPreferences> | null = null
  try { stored = JSON.parse(raw ?? 'null') } catch { return { ...DEFAULT_TECHNICAL, maPeriods: [...DEFAULT_MA_PERIODS] } }
  if (!stored || typeof stored !== 'object') return { ...DEFAULT_TECHNICAL, maPeriods: [...DEFAULT_MA_PERIODS] }
  return {
    ma: stored.ma !== false, boll: stored.boll === true, relative: stored.relative === true,
    maPeriods: normalizeMaPeriods(stored.maPeriods),
    pane: stored.pane && Object.hasOwn(PANES, stored.pane) ? stored.pane : DEFAULT_TECHNICAL.pane,
  }
}

type StorageLike = Pick<Storage, 'getItem' | 'setItem'>

export function readTechnicalPreferences(storage: StorageLike | undefined = globalThis.localStorage): TechnicalPreferences {
  try { return parseTechnicalPreferences(storage?.getItem(TECHNICAL_PREFS_KEY) ?? null) } catch { return parseTechnicalPreferences(null) }
}

export function writeTechnicalPreferences(next: TechnicalPreferences, storage: StorageLike | undefined = globalThis.localStorage): void {
  try { storage?.setItem(TECHNICAL_PREFS_KEY, JSON.stringify(next)) } catch { /* 本次查看仍可切换 */ }
}

/** 均线按钮的提示：列出当前周期。 */
export function maSummary(periods: readonly number[]): string {
  return periods.map((p) => `MA${p}`).join(' / ')
}
