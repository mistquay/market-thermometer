import { useState } from 'react'
import { cssVar } from '../EChart'
import { boll, compareCloses, kdj, macd, rsi, sma } from './indicators'
import { type KlineData, type KlineLine } from './kline'
import { marketPalette, type Market } from '../marketPalette'

const panes = { volume: 'VOL', macd: 'MACD', rsi: 'RSI', kdj: 'KDJ' }
type Pane = keyof typeof panes
type Preferences = { ma: boolean; boll: boolean; pane: Pane; relative: boolean }
const defaults: Preferences = { ma: true, boll: false, pane: 'volume', relative: false }
const preferenceKey = 'mt.klineIndicators'

export function useTechnicalSettings() {
  const [settings, setSettings] = useState<Preferences>(() => {
    try {
      const stored: Partial<Preferences> | null = JSON.parse(localStorage.getItem(preferenceKey) ?? 'null')
      return {
        ma: stored?.ma !== false, boll: stored?.boll === true, relative: stored?.relative === true,
        pane: stored?.pane && Object.hasOwn(panes, stored.pane) ? stored.pane : defaults.pane,
      }
    } catch { return defaults }
  })
  return [settings, (next: Preferences) => {
    setSettings(next)
    try { localStorage.setItem(preferenceKey, JSON.stringify(next)) } catch { /* 本次查看仍可切换 */ }
  }] as const
}

export function TechnicalControls({ settings, onChange, relative }: {
  settings: Preferences; onChange: (next: Preferences) => void; relative?: boolean
}) {
  return <div className="flex flex-wrap items-center gap-2">
    <div className="seg" aria-label="主图叠加">
      <button type="button" className={settings.ma ? 'on' : ''} aria-pressed={settings.ma} onClick={() => onChange({ ...settings, ma: !settings.ma })} title="MA 5 / 20 / 60 / 250">MA</button>
      <button type="button" className={settings.boll ? 'on' : ''} aria-pressed={settings.boll} onClick={() => onChange({ ...settings, boll: !settings.boll })} title="布林通道 20 / 2">BOLL</button>
      {relative && <button type="button" className={settings.relative ? 'on' : ''} aria-pressed={settings.relative} onClick={() => onChange({ ...settings, relative: !settings.relative })} title="将沪深300收盘价与标的按首个共同交易日归一化">对比沪深300</button>}
    </div>
    <div className="seg" aria-label="技术副图">
      {Object.entries(panes).map(([value, label]) => <button type="button" key={value} className={settings.pane === value ? 'on' : ''} aria-pressed={settings.pane === value}
        onClick={() => onChange({ ...settings, pane: value as Pane })}>{label}</button>)}
    </div>
  </div>
}

export function withTechnicalIndicators(data: Omit<KlineData, 'lines'>, settings: Preferences, benchmark?: Record<string, number>, market: Market = 'cn'): KlineData {
  const { close, high, low, open, volume } = data
  const { up, down } = marketPalette(market)
  const [first, second, third, fourth] = ['--t-hot-1', '--t-cold-2', '--dim-2', '--warn'].map(cssVar)
  const lines: KlineLine[] = []
  if (settings.ma) {
    const colors = [first, second, third, fourth]
    for (const [i, period] of [5, 20, 60, 250].entries()) {
      lines.push({ name: `MA${period}`, color: colors[i], data: sma(close, period) })
    }
  }
  let band: KlineData['band']
  if (settings.boll) {
    const { mid, lower, upper } = boll(close)
    const color = cssVar('--accent')
    lines.push({ name: 'BOLL 中轨', color, data: mid }, { name: 'BOLL 上轨', color, data: upper }, { name: 'BOLL 下轨', color, data: lower })
    band = { lower, upper, color }
  }
  if (benchmark) {
    lines.push({ name: '沪深300（归一化）', color: cssVar('--ink-2'), data: compareCloses(data.dates, close, benchmark) })
  }
  let pane: NonNullable<KlineData['pane']>
  switch (settings.pane) {
    case 'macd': {
      const { dif, dea, bars } = macd(close)
      pane = { name: 'MACD', lines: [{ name: 'DIF', color: first, data: dif }, { name: 'DEA', color: second, data: dea }],
        bars: { name: 'MACD 柱', values: bars, colors: bars.map((v) => v !== null && v >= 0 ? up : down) } }
      break
    }
    case 'rsi':
      pane = { name: 'RSI', levels: [30, 70], lines: [{ name: 'RSI(6)', color: first, data: rsi(close, 6) }, { name: 'RSI(14)', color: second, data: rsi(close, 14) }] }
      break
    case 'kdj': {
      const { k, d, j } = kdj(close, high, low)
      pane = { name: 'KDJ', lines: [{ name: 'K', color: first, data: k }, { name: 'D', color: second, data: d }, { name: 'J', color: third, data: j }] }
      break
    }
    default:
      pane = { name: 'VOL', lines: [], bars: volume ? { name: data.volUnit ? `成交量 (${data.volUnit})` : '成交量 (股)', values: volume,
        colors: close.map((v, i) => v >= (open?.[i] ?? close[i - 1] ?? v) ? up : down) } : undefined }
  }
  return { ...data, lines, band, pane }
}
