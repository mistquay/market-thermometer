import { fmtNumber } from './fmt'
import { memo, useEffect, useState } from 'react'
import { api, type CryptoDirection, type CryptoFunding, type CryptoResonance, type CryptoTick, type CryptoTickerSnapshot } from './api'
import EChart, { cssVar } from './EChart'
import { pct } from './temperature'
import { useTheme } from './theme'
import { marketPalette, type Market } from './marketPalette'
import { DerivativesBadges } from './CryptoPerpPanel'

export function CryptoTickerStrip({ symbols, symbol, ticks, onSelect, market }: { symbols: string[]; symbol: string; ticks: Record<string, CryptoTick>; onSelect: (value: string) => void; market: Market }) {
  const [snapshots, setSnapshots] = useState<Record<string, CryptoTickerSnapshot>>({})
  const symbolsKey = [...new Set(symbols)].sort().join(',')
  useEffect(() => {
    let active = true
    const load = () => api.cryptoTickers().then(({ items }) => {
      if (active) setSnapshots(Object.fromEntries(items.map(item => [item.symbol, item])))
    }, () => {})
    void load()
    const timer = window.setInterval(load, 5 * 60_000)
    return () => { active = false; window.clearInterval(timer) }
  }, [symbolsKey])

  return <div className="flex gap-2 overflow-x-auto pb-1" aria-label="加密交易对">
    {[...new Set(symbols)].map(code => <TickerCard key={code} symbol={code} active={code === symbol} live={ticks[code]} snapshot={snapshots[code]} onSelect={onSelect} market={market} />)}
  </div>
}

const TickerCard = memo(function TickerCard({ symbol, active, snapshot, live, onSelect, market }: { symbol: string; active: boolean; snapshot?: CryptoTickerSnapshot; live?: CryptoTick; onSelect: (value: string) => void; market: Market }) {
  useTheme()
  const colors = marketPalette(market)
  const tick = live ?? snapshot?.tick
  const change = live?.pct24h ?? (live ? undefined : snapshot?.tick?.pct24h)
  const points = (snapshot?.points ?? []).map(point => [point.t, point.price])
  if (live && points.length > 0) {
    const time = Date.parse(live.time)
    if (time > points[points.length - 1][0]) points.push([time, live.price])
  }
  const first = points[0]?.[1]
  const last = points.at(-1)?.[1]
  const color = first === undefined || last === undefined || first === last ? cssVar('--accent') : last > first ? colors.up : colors.down

  return <button type="button" onClick={() => onSelect(symbol)} aria-pressed={active} className="panel min-w-36 shrink-0 text-left p-2.5"
    style={active ? { borderColor: 'var(--accent)', backgroundColor: 'var(--accent-soft)' } : undefined}>
    <span className="flex items-center justify-between gap-2 text-xs"><strong>{symbol}</strong><span className={change == null ? 'muted' : change >= 0 ? colors.upClass : colors.downClass}>{pct(change == null ? null : change / 100, 2)}</span></span>
    <span className="block text-lg font-semibold mono">{tick?.price ? `$${tick.price.toLocaleString('en-US', { maximumFractionDigits: tick.price >= 100 ? 2 : 6 })}` : '—'}</span>
    {points.length > 1 && <EChart height={36} option={{ animation: false, grid: { left: 1, right: 1, top: 2, bottom: 2 },
      xAxis: { type: 'time', show: false }, yAxis: { type: 'value', show: false, scale: true },
      series: [{ type: 'line', data: points, symbol: 'none', silent: true, lineStyle: { color, width: 1.5 } }],
    }} />}
    <span className="muted text-[10px]">24 小时{tick && !live ? ' · 本地收盘' : ''}</span>
  </button>
})

const dirLabel: Record<CryptoDirection, string> = { up: '多', down: '空', flat: '震荡', unavailable: '—' }
export function CryptoSignals({ symbol, intervals, syncing, market }: { symbol: string; intervals: Record<string, string>; syncing: boolean; market: Market }) {
  const [signals, setSignals] = useState<CryptoResonance>()
  const [funding, setFunding] = useState<CryptoFunding | null>(null)
  const colors = marketPalette(market)
  const dirClass = (direction: CryptoDirection) => direction === 'up' ? colors.upClass : direction === 'down' ? colors.downClass : 'muted'
  useEffect(() => {
    let active = true
    const load = () => api.cryptoResonance(symbol).then(result => { if (active) setSignals(result) }, () => {})
    void load()
    const timer = window.setInterval(load, 60_000)
    return () => { active = false; window.clearInterval(timer) }
  }, [symbol, syncing])
  useEffect(() => {
    let active = true
    const load = () => api.cryptoFunding(symbol).then(result => { if (active) setFunding(result.funding) }, () => { if (active) setFunding(null) })
    void load()
    const timer = window.setInterval(load, 5 * 60_000)
    return () => { active = false; window.clearInterval(timer) }
  }, [symbol])
  const alignment = !signals?.ready ? '本地日线数据不足' : signals.up === signals.down ? '方向分化' : `${signals.up > signals.down ? '偏多' : '偏空'} ${Math.max(signals.up, signals.down)}/${signals.ready}`

  return <section className="panel flex flex-wrap items-center gap-x-4 gap-y-2 px-3 py-2" aria-label="加密周期信号">
    <div className="flex items-center gap-2"><strong className="text-sm">周期共振</strong><DerivativesBadges signals={signals?.derivatives?.signals} /><div className="muted small">{signals ? alignment : '读取本地指标…'}</div></div>
    <div className="flex flex-wrap gap-3">
      {signals?.periods.map(period => <div key={period.interval} className="border-l border-[var(--line)] pl-2 text-xs" title={period.asOf ? `截至 ${new Date(period.asOf).toLocaleString('zh-CN')}` : undefined}>
        <div><strong>{intervals[period.interval] ?? period.interval}</strong> <span className={dirClass(period.trend)}>{dirLabel[period.trend]}</span></div>
        <div className="muted">RSI {fmtNumber(period.rsi,0)} · MACD <span className={dirClass(period.macd)}>{dirLabel[period.macd]}</span></div>
      </div>)}
    </div>
    {funding && <div className="border-l border-[var(--line)] pl-2 text-xs" title="按当前费率与结算间隔简单年化">
      <div><strong>资金费率</strong> <span className="mono">{pct(funding.rate, 4)}</span> <span className="muted uppercase">{funding.source}</span></div>
      <div className="muted">{funding.hours ? `${funding.hours} 小时结算 · ` : ''}简单年化 {pct(funding.annual, 2)}</div>
    </div>}
  </section>
}
