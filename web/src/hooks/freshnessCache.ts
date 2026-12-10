import type { FreshnessKey, FreshnessReport } from '../api'

/**
 * 数据健康总览（/api/data/freshness）的短时去重缓存：同一页面上多个面板的“数据截至”徽标
 * 共用一次请求。失败不缓存；后台任务结束后由调用方 invalidate。
 */
export function createFreshnessCache(fetcher: () => Promise<FreshnessReport>, ttlMs = 60_000, now: () => number = Date.now) {
  let entry: { at: number; promise: Promise<FreshnessReport> } | undefined
  return {
    get(): Promise<FreshnessReport> {
      if (entry && now() - entry.at < ttlMs) return entry.promise
      const current = { at: now(), promise: fetcher() }
      entry = current
      current.promise.catch(() => { if (entry === current) entry = undefined })
      return current.promise
    },
    invalidate() { entry = undefined },
  }
}

/** 某个数据域的最新数据日期；没有该域或尚无数据时返回空串。 */
export function latestOf(report: Pick<FreshnessReport, 'domains'>, key: FreshnessKey): string {
  return report.domains.find((domain) => domain.key === key)?.latest ?? ''
}
