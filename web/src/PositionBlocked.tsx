import { useState } from 'react'
import { AlertTriangle } from 'lucide-react'
import { api, type Overview } from './api'

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e)) || '未知错误'

/** V3：估值档未知时说明缺什么、影响什么、怎么补，并给出一键补齐（增量同步核心指标，历史不足的指标会从头拉取）。 */
export function PositionBlockedNotice({ blocked }: { blocked: NonNullable<Overview['positionBlocked']> }) {
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const start = async () => {
    setBusy(true)
    setMessage('')
    try {
      await api.startSync(false, true)
      setMessage('正在补齐核心指标，完成后首页自动刷新')
    } catch (e) {
      setMessage(`没能开始补齐：${errorText(e)}`)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="notice flex flex-wrap items-center gap-2.5" role="status">
      <AlertTriangle className="h-4 w-4 shrink-0 text-[var(--warn)]" />
      <span>
        {blocked.reason}
        <span className="muted"> · 影响：估值、仓位建议</span>
      </span>
      <button type="button" className="btn btn-ghost h-7 px-2 text-xs" disabled={busy} onClick={start}>
        {busy ? '正在开始…' : `${blocked.fix.label} →`}
      </button>
      {blocked.fix.estimate && <span className="muted text-xs">{blocked.fix.estimate}</span>}
      {message && <span className="muted text-xs" role="status">{message}</span>}
    </div>
  )
}
