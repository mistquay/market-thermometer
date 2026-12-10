import { useCallback, useEffect, useState } from 'react'
import { api } from '../api'
import { withModuleDefaults } from '../moduleCatalog'

/**
 * V16：功能模块开关的读写（研究首页的一键启用、系统设置里的模块开关共用）。
 * 以后端 /api/modules 为准；保存后广播 mt-modules-changed，App 的导航与其他页面同步刷新。
 */
export function useUIModules() {
  const [modules, setModules] = useState<Record<string, boolean> | null>(null)
  const [error, setError] = useState('')

  const load = useCallback(() => {
    setError('')
    api.uiModules().then(
      (next) => setModules(withModuleDefaults(next)),
      (e: unknown) => setError(e instanceof Error ? e.message : String(e)),
    )
  }, [])

  useEffect(() => {
    load()
    const onChanged = (event: Event) => {
      const detail = (event as CustomEvent<Record<string, boolean>>).detail
      if (detail) setModules(withModuleDefaults(detail))
      else load()
    }
    window.addEventListener('mt-modules-changed', onChanged)
    return () => window.removeEventListener('mt-modules-changed', onChanged)
  }, [load])

  /** 只提交要改的键（后端逐键合并）；失败时抛出，由调用方提示。 */
  const save = useCallback(async (patch: Record<string, boolean>) => {
    const saved = await api.saveUIModules(patch)
    setModules(withModuleDefaults(saved))
    window.dispatchEvent(new CustomEvent('mt-modules-changed', { detail: saved }))
    return saved
  }, [])

  return { modules, error, reload: load, save }
}
