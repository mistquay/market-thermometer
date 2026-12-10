import { pageHref } from './navigationModel.ts'

export type RecentSec = { kind: string; code: string; name: string }

const RECENT_KEY = 'mt-recent-securities'

export function isQuoteTarget(kind: string, code: string) {
  if (kind === 'index') return /^(?:\d{6}|global:[A-Z0-9]+)$/.test(code)
  return (kind === 'stock' || kind === 'fund' || kind === 'ofund') && /^\d{6}$/.test(code)
}

export function quoteHash({ kind, code }: Pick<RecentSec, 'kind' | 'code'>) {
  return pageHref('quote', { kind, code })
}

export function readRecentSecurities(): RecentSec[] {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(RECENT_KEY) ?? '[]')
    if (!Array.isArray(parsed)) return []
    return parsed.filter((item): item is RecentSec =>
      item && typeof item.kind === 'string' && typeof item.code === 'string' && typeof item.name === 'string' && isQuoteTarget(item.kind, item.code),
    ).slice(0, 6)
  } catch {
    return []
  }
}

export function rememberSecurity(item: RecentSec): RecentSec[] {
  const next = [item, ...readRecentSecurities().filter((entry) => entry.kind !== item.kind || entry.code !== item.code)].slice(0, 6)
  try { localStorage.setItem(RECENT_KEY, JSON.stringify(next)) } catch { /* storage is optional */ }
  return next
}
