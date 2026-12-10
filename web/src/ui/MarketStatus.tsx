import { useEffect, useState } from 'react'
import { api, type MarketStatus as MarketStatusData } from '../api'
import { useVisibilityPoll } from '../hooks/useVisibilityPoll'
import { beijingClock, marketStatusRefreshDelay } from '../topBarModel'

/**
 * V7 顶栏市场状态：“交易中 10:42:15” / “午间休市” / “已收盘” / “休市”。
 * 状态与时间都以服务端为准（北京时间 + 本地交易日历），在状态切换点重新拉取；时钟按服务端时间差每秒走一次。
 */
export function MarketStatus({ className = '' }: { className?: string }) {
  const [status, setStatus] = useState<MarketStatusData | null>(null)
  const [offset, setOffset] = useState(0)
  const [now, setNow] = useState(() => Date.now())

  useEffect(() => {
    let timer = 0
    let alive = true
    const request = new AbortController()
    const load = () => {
      api.marketStatus(request.signal).then((next) => {
        if (!alive) return
        setStatus(next)
        const server = Date.parse(next.now)
        if (Number.isFinite(server)) setOffset(server - Date.now())
        timer = window.setTimeout(load, marketStatusRefreshDelay(next.nextChange, next.now))
      }, () => {
        if (alive) timer = window.setTimeout(load, 60_000)
      })
    }
    load()
    return () => { alive = false; request.abort(); window.clearTimeout(timer) }
  }, [])

  // 时钟每秒走一次；标签页隐藏时暂停（useVisibilityPoll），回到前台立即对时。
  useVisibilityPoll(() => setNow(Date.now()), 1000)

  if (!status) return null
  const clock = beijingClock(now + offset)
  const title = `${status.tradingDay ? 'A 股交易日' : 'A 股休市日'} · 北京时间 ${clock}（服务器时间）`
  return (
    <div className={`mkt-status ${className}`} role="status" aria-live="off" title={title} data-ux-block="market-status" data-phase={status.phase}>
      <span className={`status-dot ${status.live ? 'live' : 'idle'}`} aria-hidden />
      <span>{status.label}</span>
      <span className="mono hidden tabular-nums text-[var(--ink-3)] xl:inline">{clock}</span>
    </div>
  )
}
