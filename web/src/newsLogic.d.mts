import type { NewsItem } from './api'

export type NewsMergeResult = { items: NewsItem[]; added: NewsItem[]; upgraded: NewsItem[] }
export function mergeNewsItems(current: NewsItem[], incoming: NewsItem[], limit?: number): NewsMergeResult
export function newsCursor(items: NewsItem[]): { firstSeen: number; id: string } | null
export function olderCursor(items: NewsItem[]): { ts: number; id: string } | null
export function matchesNewsFilter(item: NewsItem, filter: { market: string; important: boolean; watched: boolean; kind: 'flash' | 'announcement' }): boolean
export function needsServerRefill(item: NewsItem, filter: { market: string; important: boolean; watched: boolean; kind: 'flash' | 'announcement' }): boolean
export function planIngest(incoming: NewsItem[], seenIDs: Set<string>, opts?: { countUnread?: boolean }): { fresh: NewsItem[]; critical: NewsItem | null }
export function summaryRequestCursor(summary: { minFirstSeen: number }): string | undefined
export function planRefillStep(state: { stopped: boolean; generation: number; currentGeneration: number; count: number }): 'discard' | 'done' | 'continue'
export function newsQuery(opts?: { limit?: number; since?: number; after?: string; before?: string; market?: string; minImportance?: number; watched?: boolean; kind?: 'flash' | 'announcement'; collapse?: 'cluster'; codes?: string[] }): string
export function safeExternalURL(value: string): string
export function newsCodeKind(code: string): 'fund' | 'stock'
export function refillProgress(state: { prevCursor: string; nextCursor: string; freshCount: number; pages: number; maxPages?: number }): 'stop' | 'continue'
export type NewsPushSettings = { enabled: boolean; minImportance: number; watchedMinImportance: number; quietStart: string; quietEnd: string; dryRun?: boolean }
export const defaultNewsPush: NewsPushSettings
export function readNewsPush(cfg: unknown): NewsPushSettings
export function withNewsPush<T extends { news?: object }>(cfg: T, push: NewsPushSettings): T
export function newsMarkerDate(ts: number, tradingDates: string[]): string | null
export function newsLLMLabel(item: { llmSentiment?: string; llmSectors?: string[] } | null | undefined): string
