import type { CryptoKlineMeta } from './api'

export type { CryptoKlineMeta }
export const VENUE_LABEL: Record<string, string>
export const MARKET_LABEL: Record<string, string>
export function venueLabel(v: string): string
export function venueOptions(venues: string[] | undefined | null): string[]
export function parseVenueParams(hash: string | undefined | null): { venue: string | null; market: string | null }
export type StoredVenueMarket = { venue: string | null; market: string | null }
export function readStoredVenueMarket(storage: Pick<Storage, 'getItem'>): StoredVenueMarket
export function writeStoredVenueMarket(storage: Pick<Storage, 'setItem'>, venue: string, market: string): void
export function applyVenueMarket(current: { venue: string; market: string }, change: { venue?: string; market?: string }): { venue: string; market: string }
export function perpSupported(symbol: string, perpEnabled: boolean, perpSymbols: string[] | undefined | null): boolean
export function resolveVenueMarket(opts: {
  hash?: string | null
  stored?: StoredVenueMarket | null
  symbol?: string
  perpEnabled?: boolean
  perpSymbols?: string[] | null
}): { venue: string; market: string; notice: string }
export function hashVenueMarketChange(current: { venue: string; market: string }, opts: {
  hash?: string | null
  symbol?: string
  perpEnabled?: boolean
  perpSymbols?: string[] | null
}): { venue: string; market: string; notice: string; changed: boolean }
export function cryptoTopic(venue: string, market: string, symbol: string): string
export function effectiveVenue(meta: CryptoKlineMeta | null | undefined): string
export function fallbackNotice(requestedVenue: string, meta: CryptoKlineMeta | null | undefined): string
export function matchesChartSource(
  event: { venue?: string; market?: string; symbol?: string } | null | undefined,
  meta: CryptoKlineMeta | null | undefined,
  market: string,
  symbol: string,
): boolean
export const BACKFILL_DAYS: Record<string, number>
export function backfillDays(interval: string): number | null
export function backfillVenue(meta: CryptoKlineMeta | null | undefined): string