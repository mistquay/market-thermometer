// WP-8 U11：K 线周期记在浏览器本地，下次打开行情页沿用。
import { readStorage, writeStorage, type StorageArea, type StorageLike } from './safeStorage.ts'

export type QuoteInterval = '1m' | '5m' | '15m' | '30m' | '60m' | '1d'

export const QUOTE_INTERVAL_IDS: readonly QuoteInterval[] = ['1m', '5m', '15m', '30m', '60m', '1d']

export const QUOTE_INTERVAL_KEY = 'mt-quote-interval'

export function parseQuoteInterval(raw: unknown): QuoteInterval {
  return (QUOTE_INTERVAL_IDS as readonly unknown[]).includes(raw) ? (raw as QuoteInterval) : '1d'
}

export function readQuoteInterval(storage: StorageArea | StorageLike = 'local'): QuoteInterval {
  return parseQuoteInterval(readStorage(QUOTE_INTERVAL_KEY, storage))
}

/** 只在用户主动点选周期时调用；指数、场外基金等强制日线的情况不覆盖记住的偏好。 */
export function writeQuoteInterval(interval: QuoteInterval, storage: StorageArea | StorageLike = 'local'): void {
  writeStorage(QUOTE_INTERVAL_KEY, parseQuoteInterval(interval), storage)
}

/** 进入某个标的时使用的周期：只有日线的标的强制 1d，其余用记住的周期。 */
export function initialQuoteInterval(dailyOnly: boolean, remembered: QuoteInterval): QuoteInterval {
  return dailyOnly ? '1d' : remembered
}

export type WatchKey = { kind: string; code: string }

/** 自选列表尚未加载时返回 null（按钮应禁用），否则返回是否已关注。 */
export function isWatchedTarget(list: readonly WatchKey[] | null, target: WatchKey | null | undefined): boolean | null {
  if (list === null || !target) return null
  return list.some((item) => item.kind === target.kind && item.code === target.code)
}
