import { useState } from 'react'
import { AlertTriangle } from 'lucide-react'
import { api, ApiError, type DataBlocked } from './api'

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e)) || '未知错误'

/**
 * V3：温度或仓位因数据不足给不出时，说明缺什么、影响什么、怎么补，并给出一键补齐
 * （只同步核心指标；本地历史不足的指标会从头拉取）。不再用“—”或按“合理”档的 50% 冒充结论。
 */
export function DataBlockedNotice({ items }: { items: { blocked: DataBlocked; affects: string }[] }) {
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  if (items.length === 0) return null
  const start = async () => {
    setBusy(true)
    setMessage('')
    try {
      await api.startSync(false, true)
      setMessage('正在补齐核心指标，完成后首页自动刷新')
    } catch (e) {
      // 初始化或其他同步正占用后台任务：核心指标会由初始化按退避自动重试，不必反复点。
      setMessage(e instanceof ApiError && e.status === 409 ? '后台正在初始化或同步，核心指标会自动重试，完成后首页自动刷新' : `没能开始补齐：${errorText(e)}`)
    } finally {
      setBusy(false)
    }
  }
  const fix = items[0].blocked.fix
  return (
    <div className="notice flex flex-wrap items-center gap-x-2.5 gap-y-1.5" role="status">
      <AlertTriangle className="h-4 w-4 shrink-0 text-[var(--warn)]" />
      <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
        {items.map(({ blocked, affects }) => (
          <li key={blocked.reason}>
            {blocked.reason}
            <span className="muted"> · 影响：{affects}</span>
          </li>
        ))}
      </ul>
      <button type="button" className="btn btn-ghost h-7 px-2 text-xs" disabled={busy} onClick={start}>
        {busy ? '正在开始…' : `${fix.label} →`}
      </button>
      {fix.estimate && <span className="muted text-xs">{fix.estimate}</span>}
      {message && <span className="muted text-xs" role="status">{message}</span>}
    </div>
  )
}
