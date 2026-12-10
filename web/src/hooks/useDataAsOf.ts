import { useEffect, useState } from 'react'
import { api, type FreshnessKey } from '../api'
import { createFreshnessCache, latestOf } from './freshnessCache'
import { useJobFinished } from './useJobFinished'

const cache = createFreshnessCache(() => api.dataFreshness())

/**
 * “数据截至”徽标的数据来源：与数据页「数据健康总览」（DataFreshness）同一个接口，
 * 多个面板共享一次请求；后台同步结束后自动刷新。取不到时返回空串（徽标不显示）。
 */
export function useDataAsOf(key: FreshnessKey): string {
  const [asOf, setAsOf] = useState('')
  const [revision, setRevision] = useState(0)
  useJobFinished(() => {
    cache.invalidate()
    setRevision((value) => value + 1)
  })
  useEffect(() => {
    let alive = true
    // 徽标只是辅助信息：请求失败时不显示徽标，不打断页面（错误由数据页的健康总览呈现）。
    cache.get().then((report) => { if (alive) setAsOf(latestOf(report, key)) }, () => { if (alive) setAsOf('') })
    return () => { alive = false }
  }, [key, revision])
  return asOf
}
