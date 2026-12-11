import { fmtNumber, signedPct } from './fmt'
import { useEffect, useState } from 'react'
import { ArrowUpRight } from 'lucide-react'
import { api, type StyleGroup } from './api'
import EChart, { cssVar } from './EChart'
import { useTheme } from './theme'
import { ErrorState, LoadingState } from './ui/StateViews'

export default function StyleCompass() {
  const [groups, setGroups] = useState<StyleGroup[]>()
  const [error, setError] = useState('')
  useEffect(() => {
    let active = true
    api.styleCompass().then(({ groups }) => { if (active) setGroups(groups) }, (err: Error) => { if (active) setError(err.message) })
    return () => { active = false }
  }, [])

  return <section aria-labelledby="style-compass-title" className="space-y-3">
    <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
      <h2 id="style-compass-title" className="text-lg font-semibold">市场风格罗盘</h2>
      <span className="muted small">同日收盘比价</span>
    </div>
    {error ? <ErrorState error={error} /> : !groups ? <LoadingState inline label="正在读取本地风格比价…" className="px-3 py-3" />
      : groups.length === 0 ? <div className="panel empty">暂无可对齐的指数与 ETF 日线。</div> : (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-5">
          {groups.map(group => <StyleCard key={group.id} group={group} />)}
        </div>
      )}
  </section>
}

function StyleCard({ group }: { group: StyleGroup }) {
  useTheme()
  const { id, title, left, right, etfPool, asOf, stale, behindTradingDays, momentum20, momentum60, percentile, samples, leader, series } = group
  const href = `#/backtest?${new URLSearchParams({ workbench: 'rotation', universe: etfPool.join(',') })}`
  return <article className="panel min-w-0 space-y-2 p-3" aria-labelledby={`style-${id}`}>
    <div className="flex flex-wrap items-center justify-between gap-1">
      <h3 id={`style-${id}`} className="font-semibold">{title}</h3>
      <span className={stale ? 'muted small' : 'small text-[var(--accent)]'}>{leader}</span>
    </div>
    <div className="flex flex-wrap items-center gap-1.5 muted small mono">
      <span>{left.code} / {right.code}{!stale && ` · ${asOf}`}</span>
      {stale && <span className="tag tag-muted" title={`落后 ${behindTradingDays} 个交易日`}>数据截至 {asOf.slice(5)}</span>}
    </div>
    {series.length > 0 && <EChart height={96} option={{
      grid: { left: 6, right: 6, top: 8, bottom: 19 },
      tooltip: { trigger: 'axis', valueFormatter: (value: unknown) => fmtNumber(Number(value),4) },
      xAxis: { type: 'category', boundaryGap: false, data: series.map(point => point.date), axisLabel: { fontSize: 9, formatter: '{value}', hideOverlap: true } },
      yAxis: { type: 'value', scale: true, show: false },
      series: [{ type: 'line', name: '比价', data: series.map(point => point.value), showSymbol: series.length === 1, lineStyle: { width: 2, color: cssVar('--accent') }, itemStyle: { color: cssVar('--accent') } }],
    }} />}
    {series.length === 0 && <div className="muted small py-3">近一年暂无共同日线</div>}
    <dl className="grid grid-cols-3 gap-1 text-xs">
      <div><dt className="muted">20 日</dt><dd className="mono">{signedPct(momentum20)}</dd></div>
      <div><dt className="muted">60 日</dt><dd className="mono">{signedPct(momentum60)}</dd></div>
      <div title={`实际覆盖 ${samples} 个交易日`}><dt className="muted">五年分位</dt><dd className="mono">{signedPct(percentile, 0)}</dd></div>
    </dl>
    <p className="muted m-0 text-xs">按 20 日动量判定占优，60 日方向相反时标为分歧。</p>
    <a className="btn btn-ghost" href={href} aria-label={`用${title}的 ETF 池做轮动回测`}>轮动回测 <ArrowUpRight size={13} /></a>
  </article>
}

