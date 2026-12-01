import { fmtNumber } from './fmt'
import { ArrowUpRight } from 'lucide-react'
import type { MarketBreadth, Num } from './api'

const buckets: Record<string, { text: string; color: string }> = {
  limitUp: { text: '涨停', color: 'var(--cn-up)' },
  aboveFive: { text: '涨幅 > 5%', color: 'var(--cn-up)' },
  up: { text: '涨幅 0–5%', color: 'var(--cn-up)' },
  flat: { text: '平盘', color: 'var(--ink-3)' },
  down: { text: '跌幅 0–5%', color: 'var(--cn-down)' },
  belowFive: { text: '跌幅 > 5%', color: 'var(--cn-down)' },
  limitDown: { text: '跌停', color: 'var(--cn-down)' },
}

function HeatCell({ value }: { value: Num }) {
  const tone = value === null || value === 0 ? '' : value > 0 ? 'up' : 'down'
  const tint = value === null || value === 0 ? undefined : `color-mix(in sRGB, var(${value > 0 ? '--cn-up' : '--cn-down'}) ${Math.min(24, 5 + Math.abs(value) * 280)}%, transparent)`
  return <td className="num mono"><span className={`inline-block min-w-14 rounded px-1.5 py-0.5 ${tone}`} style={{ backgroundColor: tint }}>
    {value === null ? '—' : `${value > 0 ? '+' : ''}${fmtNumber(value * 100,1)}%`}
  </span></td>
}

export default function MarketBreadthPanel({ data, error }: { data?: MarketBreadth; error: string }) {
  const available = data?.themes.filter((item) => item.date).length ?? 0
  return <section className="panel overflow-hidden" aria-labelledby="market-breadth-title">
    <div className="panel-head flex-wrap border-b border-[var(--line)]">
      <h2 id="market-breadth-title" className="m-0 text-sm font-semibold">市场赚钱效应与主题 ETF 热度</h2>
      {data?.asOf && <span className="muted ml-auto text-xs">本地收盘日线 · 截至 <time dateTime={data.asOf}>{data.asOf}</time></span>}
    </div>
    {error ? <p className="error mx-4 my-3" role="alert">{error}</p> : !data ? <p className="muted px-4 py-3 text-sm" role="status">正在汇总本地日线…</p> : (
      <div className="grid divide-y divide-[var(--line)] xl:grid-cols-[minmax(16rem,1fr)_minmax(0,2fr)] xl:divide-x xl:divide-y-0">
        <div className="grid content-start gap-5 p-4 text-xs">
          <div>
            <div className="flex flex-wrap items-baseline justify-between gap-1">
              <h3 className="m-0 text-sm font-semibold">涨跌家数</h3>
              <span className="muted">{data.comparedCount.toLocaleString()} / {data.stockCount.toLocaleString()} 只有前收</span>
            </div>
            {data.stockCount === 0 ? <p className="muted">暂无 A 股日线。</p> : <ul className="mt-2 grid list-none gap-1.5 p-0">
              {data.distribution.map(({ key, count }) => {
                const bucket = buckets[key]
                return <li key={key} className="grid grid-cols-[5.2rem_minmax(2rem,1fr)_3.3rem] items-center gap-2">
                  <span className="text-[var(--ink-2)]">{bucket.text}</span>
                  <span aria-hidden className="h-1.5 overflow-hidden rounded-full bg-[var(--bg-subtle)]">
                    <span className="block h-full rounded-full" style={{ width: `${data.comparedCount ? count / data.comparedCount * 100 : 0}%`, background: bucket.color }} />
                  </span>
                  <strong className="mono text-right tabular-nums">{count.toLocaleString()}</strong>
                </li>
              })}
            </ul>}
            <p className="muted mb-0">涨跌停按主板 10%、创业板和科创板 20%、北交所 30% 近似计算。</p>
          </div>
          <div>
            <h3 className="m-0 text-sm font-semibold">站上均线</h3>
            <dl className="mb-0 grid grid-cols-3 gap-2 pt-2">
              {data.movingAverage.map(({ period, above, coverage }) => <div key={period}>
                <dt className="muted mono">MA{period}</dt>
                <dd className="m-0 mono text-base font-semibold">{coverage ? `${fmtNumber(100 * above / coverage,1)}%` : '—'}</dd>
                <dd className="muted m-0">{above.toLocaleString()} / {coverage.toLocaleString()} 只</dd>
              </div>)}
            </dl>
          </div>
        </div>
        <div className="min-w-0">
          <div className="flex flex-wrap items-baseline justify-between gap-2 px-4 pt-4 pb-2">
            <h3 className="m-0 text-sm font-semibold">核心主题 ETF</h3>
            <span className="muted text-xs">{available} / {data.themes.length} 只有本地数据</span>
          </div>
          <div className="table-scroll"><table className="table static text-xs" aria-label="核心主题 ETF 热度">
            <thead><tr><th>主题</th><th>日线日期</th><th className="num">1 日</th><th className="num">5 日</th><th className="num">20 日</th><th className="num">距 MA20</th></tr></thead>
            <tbody>{data.themes.map((item) => <tr key={item.code}>
              <th scope="row" className="nowrap"><a className="inline-flex items-center gap-1.5 text-[var(--ink)] hover:text-[var(--accent)]" href={`#/quote/fund/${item.code}`}>
                {item.name}<span className="mono text-[var(--ink-3)]">{item.code}</span><ArrowUpRight className="h-3 w-3 text-[var(--accent)]" aria-hidden />
              </a></th>
              <td className="muted mono nowrap">{item.date || '—'}</td>
              <HeatCell value={item.ret1d} /><HeatCell value={item.ret5d} /><HeatCell value={item.ret20d} /><HeatCell value={item.distMa20} />
            </tr>)}</tbody>
          </table></div>
        </div>
      </div>
    )}
  </section>
}
