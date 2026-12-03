import type { NewsItem } from './api'

export type NewsMergeResult = { items: NewsItem[]; added: NewsItem[]; upgraded: NewsItem[] }
export function mergeNewsItems(current: NewsItem[], incoming: NewsItem[], limit?: number): NewsMergeResult
export function newsCursor(items: NewsItem[]): { firstSeen: number; id: string } | null
export function olderCursor(items: NewsItem[]): { ts: number; id: string } | null
export function filterNewsItems(items: NewsItem[], filter: { market: string; important: boolean; watched: boolean }): NewsItem[]
export function summaryRequestCursor(summary: { minFirstSeen: number }): string | undefined
export function newsMarkerDate(ts: number, tradingDates: string[]): string
