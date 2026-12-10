import { useCallback, useState } from 'react'
import { api, ApiError } from './api'

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e)) || '未知错误'

/**
 * V3 的“一键补齐核心指标”：只同步核心指标（本地历史不足的指标会从头拉取）。
 * 初始化或其他同步正占用后台任务（409）时不报错，提示会自动重试。
 */
export function useCoreSyncFix(): { busy: boolean; message: string; start: () => Promise<void> } {
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const start = useCallback(async () => {
    setBusy(true)
    setMessage('')
    try {
      await api.startSync(false, true)
      setMessage('正在补齐核心指标，完成后首页自动刷新')
    } catch (e) {
      setMessage(e instanceof ApiError && e.status === 409 ? '后台正在初始化或同步，核心指标会自动重试，完成后首页自动刷新' : `没能开始补齐：${errorText(e)}`)
    } finally {
      setBusy(false)
    }
  }, [])
  return { busy, message, start }
}
