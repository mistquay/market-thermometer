import { useCallback, useMemo } from 'react'
import { api } from '../api'
import { withModuleDefaults } from '../moduleCatalog'
import { QUERY_KEYS, queryCache, useQuery } from './useQuery'

/** 模块开关变化后的广播事件：detail 为保存后的完整开关表；不带 detail 时重新读取。 */
export const MODULES_CHANGED_EVENT = 'mt-modules-changed'

/** 模块开关只在用户保存时变化（保存都会广播），挂载时 1 分钟内的数据直接复用。 */
export const MODULES_STALE_MS = 60_000

export const fetchUIModules = () => api.uiModules()

// v4 P1：全站一个监听，把广播写进共享缓存（App 导航、研究首页、首页、看盘页共用 QUERY_KEYS.modules）。
if (typeof window !== 'undefined') {
  window.addEventListener(MODULES_CHANGED_EVENT, (event) => {
    const detail = (event as CustomEvent<Record<string, boolean> | undefined>).detail
    if (detail) queryCache.set(QUERY_KEYS.modules, detail)
    else queryCache.invalidate(QUERY_KEYS.modules)
  })
}

/**
 * V16：功能模块开关的读写（研究首页的一键启用、系统设置里的模块开关共用）。
 * 以后端 /api/modules 为准；保存后广播 mt-modules-changed，App 的导航与其他页面同步刷新。
 * v4 P1：读取走共享缓存，多处同时挂载只请求一次（首屏由 bootstrap 预置，不发请求）。
 */
export function useUIModules() {
  const query = useQuery(QUERY_KEYS.modules, fetchUIModules, { staleMs: MODULES_STALE_MS })
  const modules = useMemo(() => (query.data ? withModuleDefaults(query.data) : null), [query.data])
  const error = query.error === undefined ? '' : query.error instanceof Error ? query.error.message : String(query.error)
  const { refetch } = query
  const reload = useCallback(() => { void refetch() }, [refetch])

  /** 只提交要改的键（后端逐键合并）；失败时抛出，由调用方提示。 */
  const save = useCallback(async (patch: Record<string, boolean>) => {
    const saved = await api.saveUIModules(patch)
    queryCache.set(QUERY_KEYS.modules, saved)
    window.dispatchEvent(new CustomEvent(MODULES_CHANGED_EVENT, { detail: saved }))
    return saved
  }, [])

  return { modules, error, reload, save }
}
