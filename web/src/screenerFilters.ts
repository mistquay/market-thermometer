// 选股器筛选条件的类型、默认值与会话保存（WP-8 U10）。
// 条件存进 sessionStorage：同一标签页里切到别的页面再回来、或刷新，条件都还在；关掉标签页后回到默认。
import type { FactorWeights } from './api'
import { readStorageJSON, removeStorage, writeStorageJSON, type StorageArea, type StorageLike } from './safeStorage.ts'

export type ScreenerFilter = {
  kind: 'stock' | 'fund' | 'all'
  q: string
  asOf: string
  roeMin: string
  divYieldMin: string
  profitYoYMin: string
  debtRatioMax: string
  vol20Max: string
  peMin: string
  peMax: string
  pbMin: string
  pbMax: string
  pePctMax: string
  pbPctMax: string
  mvMin: string
  mvMax: string
  amtMin: string
  aboveMa200: '' | '1' | '0'
  watched: boolean
  ret20Min: string
  ret20Max: string
  industry: string
  board: string
  industryPePctMax: string
  sort: string
  desc: '1' | '0'
  limit: number
  factorWeights?: FactorWeights
}

export const SCREENER_INIT: ScreenerFilter = {
  kind: 'stock',
  q: '',
  asOf: '',
  roeMin: '', divYieldMin: '', profitYoYMin: '', debtRatioMax: '', vol20Max: '',
  peMin: '',
  peMax: '',
  pbMin: '',
  pbMax: '',
  pePctMax: '',
  pbPctMax: '',
  mvMin: '50',
  mvMax: '',
  amtMin: '',
  aboveMa200: '',
  watched: false,
  ret20Min: '',
  ret20Max: '',
  industry: '',
  board: '',
  industryPePctMax: '',
  sort: 'mv',
  desc: '1',
  limit: 200,
}

export const SCREENER_DEFAULT_TOP_N = 20

export type ScreenerSession = { filter: ScreenerFilter; preset: string; topN: number }

export const SCREENER_SESSION_KEY = 'mt-screener-session-v1'

const FACTOR_KEYS = ['value', 'quality', 'dividend', 'growth', 'momentum', 'lowVol'] as const

function cleanFactorWeights(raw: unknown): FactorWeights | undefined {
  if (!raw || typeof raw !== 'object') return undefined
  const src = raw as Record<string, unknown>
  const out = {} as FactorWeights
  for (const key of FACTOR_KEYS) {
    const v = Number(src[key] ?? 0)
    out[key] = Number.isFinite(v) ? Math.min(100, Math.max(0, v)) : 0
  }
  return out
}

/** 只接受已知字段且类型与默认值一致的取值，其余回落默认；枚举字段校验取值范围。 */
export function cleanScreenerFilter(raw: unknown): ScreenerFilter {
  const src = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {}
  const out: Record<string, unknown> = { ...SCREENER_INIT }
  for (const [key, def] of Object.entries(SCREENER_INIT)) {
    const v = src[key]
    if (typeof v === typeof def) out[key] = v
  }
  if (!['stock', 'fund', 'all'].includes(out.kind as string)) out.kind = SCREENER_INIT.kind
  if (!['', '1', '0'].includes(out.aboveMa200 as string)) out.aboveMa200 = SCREENER_INIT.aboveMa200
  if (out.desc !== '1' && out.desc !== '0') out.desc = SCREENER_INIT.desc
  const limit = out.limit as number
  if (!Number.isSafeInteger(limit) || limit < 1 || limit > 500) out.limit = SCREENER_INIT.limit
  const weights = cleanFactorWeights(src.factorWeights)
  if (weights) out.factorWeights = weights
  return out as ScreenerFilter
}

export function clampTopN(n: unknown): number {
  const v = Math.trunc(Number(n))
  return Number.isFinite(v) && v >= 1 ? Math.min(100, v) : SCREENER_DEFAULT_TOP_N
}

export function readScreenerSession(storage: StorageArea | StorageLike = 'session'): ScreenerSession {
  const raw = readStorageJSON(SCREENER_SESSION_KEY, storage)
  const obj = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {}
  return {
    filter: cleanScreenerFilter(obj.filter),
    preset: typeof obj.preset === 'string' ? obj.preset.slice(0, 64) : '',
    topN: clampTopN(obj.topN ?? SCREENER_DEFAULT_TOP_N),
  }
}

export function writeScreenerSession(session: ScreenerSession, storage: StorageArea | StorageLike = 'session'): void {
  writeStorageJSON(SCREENER_SESSION_KEY, session, storage)
}

export function clearScreenerSession(storage: StorageArea | StorageLike = 'session'): void {
  removeStorage(SCREENER_SESSION_KEY, storage)
}

/** 条件是否与默认值不同（用于提示“已恢复上次的筛选条件”）。 */
export function isDefaultScreenerFilter(filter: ScreenerFilter): boolean {
  return JSON.stringify(cleanScreenerFilter(filter)) === JSON.stringify(SCREENER_INIT)
}

function range(label: string, lo: string, hi: string, unit = ''): string {
  if (lo && hi) return `${label} ${lo}–${hi}${unit}`
  if (lo) return `${label} ≥ ${lo}${unit}`
  if (hi) return `${label} ≤ ${hi}${unit}`
  return ''
}

/**
 * 列出多因子回测引擎无法逐期点时复现的筛选条件（WP-8 U12），供回测页明示“未应用”。
 * 已经带入回测的因子权重、成交额下限与 TopN，以及排序与条数不在其中。names 把行业 / 板块代码换成名称。
 */
export function describeUnappliedScreenerConditions(filter: ScreenerFilter, names: Record<string, string> = {}): string[] {
  const f = cleanScreenerFilter(filter)
  return [
    f.kind === 'fund' ? '仅场内基金（多因子回测只覆盖 A 股）' : '',
    f.q.trim() ? `代码 / 名称含「${f.q.trim()}」` : '',
    f.asOf ? `历史截面 ${f.asOf}` : '',
    range('ROE', f.roeMin, '', '%'),
    range('股息率', f.divYieldMin, '', '%'),
    range('净利润同比', f.profitYoYMin, '', '%'),
    range('负债率', '', f.debtRatioMax, '%'),
    range('20日年化波动', '', f.vol20Max, '%'),
    range('PE(TTM)', f.peMin, f.peMax),
    range('PB', f.pbMin, f.pbMax),
    range('5年PE分位', '', f.pePctMax, '%'),
    range('5年PB分位', '', f.pbPctMax, '%'),
    range('总市值', f.mvMin, f.mvMax, ' 亿'),
    f.aboveMa200 === '1' ? '站上 MA200' : f.aboveMa200 === '0' ? '位于 MA200 下方' : '',
    f.watched ? '仅看自选' : '',
    range('前20日涨跌', f.ret20Min, f.ret20Max, '%'),
    f.industry ? `行业 ${names[f.industry] ?? f.industry}` : '',
    f.board ? `板块 ${names[f.board] ?? f.board}` : '',
    range('行内PE分位', '', f.industryPePctMax, '%'),
  ].filter(Boolean)
}
