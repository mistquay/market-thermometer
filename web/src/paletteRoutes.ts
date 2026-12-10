import { pageHref } from './navigationModel.ts'

export type PaletteVisit = { href: string; title: string; detail: string }

const historyKey = 'mt-recent-routes'

export function readPaletteVisits(): PaletteVisit[] {
  try {
    const records: unknown = JSON.parse(localStorage.getItem(historyKey) ?? '[]')
    return Array.isArray(records) ? records.filter((r): r is PaletteVisit =>
      r && typeof r.href === 'string' && r.href.startsWith('#/') && typeof r.title === 'string' && typeof r.detail === 'string').slice(0, 8) : []
  } catch { return [] }
}

export function rememberPaletteVisit(visit: PaletteVisit) {
  try {
    const recent = [visit, ...readPaletteVisits().filter(item => item.href !== visit.href)].slice(0, 8)
    localStorage.setItem(historyKey, JSON.stringify(recent))
  } catch { /* Navigation is usable without local storage. */ }
}

export function cryptoHash(symbol: string) {
  return pageHref('crypto', { symbol })
}

export function strategyHash(id: number, rotation: boolean) {
  return pageHref('backtest', { workbench: rotation ? 'rotation' : 'custom', strategy: String(id) })
}
