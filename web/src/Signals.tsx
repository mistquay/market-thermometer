import { useEffect, useMemo, useState } from 'react'
import { Info, Radio } from 'lucide-react'
import { api, type ScoreSeries, type SignalsResp } from './api'
import EChart from './EChart'
import { asMarkers, priceWithSignals } from './charts'
import { EVENT_TEXT, fmt, humanizeReason, PHASE_HINT, PHASE_TEXT, TIER_SHORT } from './temperature'
import { useTheme } from './theme'

const FILTERS = [
  { key: 'signal', label: '正式买卖信号', types: ['BUY_DIP', 'SELL_PEAK'] },
  { key: 'state', label: '含观察区与警戒区变化', types: ['BUY_DIP', 'SELL_PEAK', 'ARMED_BOTTOM', 'ARMED_TOP', 'DISARMED'] },
  { key: 'tier', label: '估值档位切换', types: ['VALUATION_TIER_CHANGE'] },
  { key: 'all', label: '全部记录', types: [] as string[] },
] as const

const TYPE_CLASS: Record<string, string> = {
  BUY_DIP: 'tag-cold',
  SELL_PEAK: 'tag-hot',
  ARMED_BOTTOM: 'tag-muted',
  ARMED_TOP: 'tag-warn',
  DISARMED: 'tag-muted',
  VALUATION_TIER_CHANGE: 'tag-muted',
  DATA_DEGRADED: 'tag-warn',
}

export default function Signals() {
  const [data, setData] = useState<SignalsResp | null>(null)
  const [prices, setPrices] = useState<ScoreSeries | null>(null)
  const [filter, setFilter] = useState<(typeof FILTERS)[number]['key']>('signal')
  const [error, setError] = useState('')
  const { theme } = useTheme()

  useEffect(() => {
    api.signals().then(setData, (e) => setError(e.message))
    api.scores().then(setPrices, (e) => setError(e.message))
  }, [])

  const shown = useMemo(() => {
    const f = FILTERS.find((x) => x.key === filter)!
    const evs = data?.events ?? []
    return (f.types.length ? evs.filter((e) => (f.types as readonly string[]).includes(e.type)) : evs).slice().reverse()
  }, [data, filter])

  const option = useMemo(() => {
    if (!prices || !data || prices.dates.length === 0) return null
    const idx = prices.series.tS.findIndex((x) => x !== null)
    if (idx < 0) return null
    return priceWithSignals(prices.dates.slice(idx), prices.series.close.slice(idx), asMarkers(data.events))
  // Theme changes refresh CSS variables used while building this chart option.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [prices, data, theme])

  if (error) return <div className="error" role="alert">{error}</div>
  if (!data) return null
  const nSignals = data.events.filter((e) => e.type === 'BUY_DIP' || e.type === 'SELL_PEAK').length

  return (
    <div className="page">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="m-0">择时信号记录</h1>
          <p className="sub mt-1">
            把左侧「冰点/过热观察」与右侧「企稳/回落确认」分成两步，避免下跌途中过早抄底、上涨途中过早卖飞。
          </p>
        </div>
        <div className="seg">
          <a href="#/overview" className="px-3 py-1.5 text-xs no-underline text-[var(--ink-2)] hover:text-[var(--ink)]">今日市场</a>
          <a href="#/history" className="px-3 py-1.5 text-xs no-underline text-[var(--ink-2)] hover:text-[var(--ink)]">历史走势</a>
          <a href="#/signals" className="on px-3 py-1.5 text-xs font-medium no-underline text-[var(--accent)]">择时信号</a>
        </div>
      </div>

      {/* 通俗化当前状态解释卡 */}
      <section className="panel flex flex-col gap-3 p-5 md:flex-row md:items-center md:justify-between">
        <div className="space-y-1">
          <div className="flex items-center gap-2">
            <Radio className="h-4 w-4 text-[var(--accent)]" />
            <span className="text-xs font-semibold text-[var(--ink-2)]">当前所处阶段：</span>
            <strong className="text-base text-[var(--ink)]">{PHASE_TEXT[data.phase] ?? '平稳观望'}</strong>
            <span className="tag tag-muted mono">历史正式买卖信号 {nSignals} 次</span>
          </div>
          <p className="m-0 text-xs leading-relaxed text-[var(--ink-2)]">
            {PHASE_HINT[data.phase] ?? PHASE_HINT.IDLE}
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-2 rounded-lg border border-[var(--line)] bg-[var(--bg-subtle)] px-3 py-2 text-xs text-[var(--ink-2)]">
          <Info className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <span>流程：进入观察/警戒区 → 企稳或拐头确认 → 发出正式信号</span>
        </div>
      </section>

      {option && (
        <section className="panel">
          <div className="panel-head">
            <strong>历史买卖信号分布</strong>
            <span className="muted">▲ 底部买入信号 · ▼ 顶部减仓信号（空心代表高估区的轻仓观察信号）</span>
          </div>
          <EChart option={option} height={360} />
        </section>
      )}

      <section className="panel overflow-hidden">
        <div className="panel-head border-b border-[var(--line)]">
          <strong>信号与阶段变动明细</strong>
          <div className="seg" role="group" aria-label="事件筛选" style={{ marginLeft: 'auto' }}>
            {FILTERS.map((f) => (
              <button key={f.key} className={f.key === filter ? 'on' : ''} aria-pressed={f.key === filter} onClick={() => setFilter(f.key)}>
                {f.label}
              </button>
            ))}
          </div>
        </div>
        {shown.length === 0 ? (
          <div className="empty">没有符合筛选条件的记录。</div>
        ) : (
          <div className="table-scroll">
            <table className="table static">
              <thead>
                <tr>
                  <th>日期</th>
                  <th>信号类型</th>
                  <th className="num">指数收盘</th>
                  <th className="num">市场温度</th>
                  <th>当时估值</th>
                  <th>触发原因说明</th>
                </tr>
              </thead>
              <tbody>
                {shown.map((e, i) => (
                  <tr key={`${e.date}-${e.type}-${i}`}>
                    <td className="mono">{e.date}</td>
                    <td>
                      <span className={`tag ${TYPE_CLASS[e.type] ?? 'tag-muted'}`}>{EVENT_TEXT[e.type] ?? e.type}</span>
                      {e.observe && <span className="tag tag-muted" style={{ marginLeft: 4 }}>仅观察</span>}
                    </td>
                    <td className="num mono">{fmt(e.close, 2)}</td>
                    <td className="num mono">{fmt(e.tS)}°</td>
                    <td>{e.tier ? `${TIER_SHORT[e.tier] ?? e.tier} (${fmt(e.v, 0)})` : '—'}</td>
                    <td className="muted">{humanizeReason(e.reason)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  )
}
