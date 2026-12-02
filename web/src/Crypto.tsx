import { fmtNumber } from './fmt'
import { Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { ArrowDownRight, ArrowUpRight, RefreshCw, SlidersHorizontal, X } from 'lucide-react'
import { api, type CryptoState, type CryptoTick, type Kline } from './api'
import { useTheme } from './theme'
import { RENDERERS, useKlineRenderer, type KlineData } from './kline/kline'
import { useToast } from './ui/Feedback'
import { useLiveStream } from './hooks/useLiveStream'
import { SetAlertButton } from './PriceAlerts'
import { TechnicalControls, useTechnicalSettings, withTechnicalIndicators } from './kline/TechnicalControls'
import { CryptoSignals, CryptoTickerStrip } from './CryptoDashboard'
import { cryptoHash, rememberPaletteVisit } from './paletteRoutes'
import { marketPalette, useCryptoPalette } from './marketPalette'

const IV_TEXT: Record<string, string> = { '1m': '1 分', '5m': '5 分', '15m': '15 分', '1h': '1 小时', '4h': '4 小时', '1d': '日线' }
const IV_MS: Record<string, number> = {
  '1m': 60_000,
  '5m': 300_000,
  '15m': 900_000,
  '1h': 3_600_000,
  '4h': 14_400_000,
  '1d': 86_400_000,
}
type CryptoBar = { symbol: string; source: string; bar: Kline; closed: boolean }

function label(ms: number, daily: boolean) {
  return new Date(ms).toISOString().slice(0, daily ? 10 : 16).replace('T', ' ')
}
const digitsFor = (p: number) => (p >= 100 ? 2 : p >= 1 ? 4 : 6)
const baseOf = (sym: string) => sym.replace(/(USDT|USDC|FDUSD|USD)$/, '')
const hashSymbol = () => new URLSearchParams(location.hash.split('?')[1]).get('symbol') ?? ''

export default function Crypto() {
  const [state, setState] = useState<CryptoState | null>(null)
  const [symbol, setSymbol] = useState('')
  const [interval, setInterval_] = useState('1h')
  const [bars, setBars] = useState<Kline[]>([])
  const [loadingMore, setLoadingMore] = useState(false)
  const [ticks, setTicks] = useState<Record<string, CryptoTick>>({})
  const [liveOn, setLiveOn] = useState(true)
  const [cfgModal, setCfgModal] = useState(false)
  const [symbolsText, setSymbolsText] = useState('BTCUSDT, ETHUSDT')
  const [everyMin, setEveryMin] = useState(15)
  const [useProxy, setUseProxy] = useState(false)
  const [savingCfg, setSavingCfg] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [renderer, setRenderer] = useKlineRenderer()
  const [technical, setTechnical] = useTechnicalSettings()
  const { theme } = useTheme()
  const palette = useCryptoPalette()
  const colors = marketPalette(palette)
  const toast = useToast()

  const moreRef = useRef(false)
  const loadingMoreRef = useRef(false)
  const earliestRef = useRef(0)
  const activeKeyRef = useRef('')
  const formedRef = useRef({ key: '', bucket: 0, exactMinute: 0 })

  const loadState = useCallback(() => api.crypto().then(setState, (e: Error) => setError(e.message)), [])
  useEffect(() => {
    loadState()
  }, [loadState])
  useEffect(() => {
    if (state?.configured) {
      if (!state.symbols.includes(symbol)) {
        const requested = hashSymbol()
        setSymbol(state.symbols.includes(requested) ? requested : state.symbols[0])
      }
      if (!state.intervals.includes(interval)) setInterval_(state.intervals[state.intervals.length - 1])
    }
  }, [state, symbol, interval])

  useEffect(() => {
    if (!state?.configured) return
    const onHash = () => {
      if (!/^#\/crypto(?:\?|$)/.test(location.hash)) return
      const requested = hashSymbol()
      if (state.symbols.includes(requested)) setSymbol(requested)
    }
    onHash()
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [state])

  useEffect(() => {
    if (symbol) rememberPaletteVisit({ href: cryptoHash(symbol), title: symbol, detail: '加密交易对' })
  }, [symbol])

  const selectSymbol = useCallback((code: string) => {
    setSymbol(code)
    location.hash = cryptoHash(code)
  }, [])

  const running = state?.configured && state.status.running
  useEffect(() => {
    if (!running) return
    const id = window.setInterval(loadState, 3000)
    return () => window.clearInterval(id)
  }, [running, loadState])

  // 拉取并合并最新尾部已收盘 K 线（不丢失用户向左拖出的历史数据）
  const syncTail = useCallback(
    (sym: string, iv: string, reqKey: string) => {
      api.cryptoKlines(sym, iv, 0, 20, true).then(
        (r) => {
          if (activeKeyRef.current !== reqKey || r.klines.length === 0) return
          setBars((prev) => {
            if (prev.length === 0) {
              earliestRef.current = r.klines[0].t
              return r.klines
            }
            const map = new Map(prev.map((b) => [b.t, b]))
            for (const b of r.klines) {
              map.set(b.t, b)
            }
            const next = Array.from(map.values()).sort((a, b) => a.t - b.t)
            earliestRef.current = next[0].t
            return next
          })
        },
        () => {},
      )
    },
    [],
  )

  useEffect(() => {
    if (!symbol) return
    let valid = true
    const reqKey = `${symbol}:${interval}`
    activeKeyRef.current = reqKey
    moreRef.current = false
    loadingMoreRef.current = false
    earliestRef.current = 0
    setLoadingMore(false)
    setBars([])
    setError('')
    api.cryptoKlines(symbol, interval, 0, 600, true).then(
      (r) => {
        if (!valid || activeKeyRef.current !== reqKey) return
        setBars(r.klines)
        moreRef.current = r.more
        earliestRef.current = r.klines[0]?.t ?? 0
      },
      (e: Error) => {
        if (!valid || activeKeyRef.current !== reqKey) return
        setError(e.message)
      },
    )
    return () => { valid = false }
  }, [symbol, interval])

  const applyTick = (tick: CryptoTick) => {
    const time = Date.parse(tick.time)
    if (!Number.isFinite(time) || !Number.isFinite(tick.price) || tick.price <= 0) return
    setTicks(prev => prev[tick.symbol] && Date.parse(prev[tick.symbol].time) > time ? prev : { ...prev, [tick.symbol]: tick })
    const key = `${symbol}:${interval}`
    if (tick.symbol !== symbol || activeKeyRef.current !== key) return
    const duration = IV_MS[interval] ?? 60_000
    const bucket = Math.floor(time / duration) * duration
    if (formedRef.current.key !== key) formedRef.current = { key, bucket: 0, exactMinute: 0 }
    const state = formedRef.current
    if (bucket < state.bucket) return
    if (state.bucket && bucket > state.bucket && (interval !== '1m' || state.exactMinute !== state.bucket)) {
      syncTail(symbol, interval, key)
    }
    state.bucket = bucket
    if (interval === '1m' && state.exactMinute >= bucket) return
    setBars((prev) => {
      const last = prev.at(-1)
      if (!last || bucket < last.t) return prev
      if (bucket === last.t) {
        return [...prev.slice(0, -1), { ...last, c: tick.price, h: Math.max(last.h, tick.price), l: Math.min(last.l, tick.price) }]
      }
      const open = bucket - last.t === duration ? last.c : tick.price
      return [...prev, { t: bucket, o: open, h: Math.max(open, tick.price), l: Math.min(open, tick.price), c: tick.price, v: 0, q: 0 }]
    })
  }
  const applyMinute = (event: CryptoBar) => {
    const key = `${symbol}:${interval}`
    if (interval !== '1m' || symbol !== event.symbol || activeKeyRef.current !== key) return
    const { bar } = event
    if (formedRef.current.key !== key) formedRef.current = { key, bucket: 0, exactMinute: 0 }
    formedRef.current.exactMinute = Math.max(formedRef.current.exactMinute, bar.t)
    setBars((prev) => {
      const last = prev.at(-1)
      if (!last || bar.t > last.t) return [...prev, bar]
      if (last.t === bar.t) return [...prev.slice(0, -1), bar]
      if (!event.closed || prev.at(-2)?.t !== bar.t) return prev
      return [...prev.slice(0, -2), bar, last]
    })
  }
  const topics = state?.configured ? [...new Set(state.symbols)].sort().map(code => `crypto:${code}`).join(',') : ''
  useLiveStream<{ crypto_tick: CryptoTick; crypto_bar: CryptoBar }>(
    topics && liveOn ? topics : null,
    { crypto_tick: applyTick, crypto_bar: applyMinute },
    async () => symbol ? { crypto_tick: await api.cryptoPrice(symbol) } : {},
  )

  const openModuleCfg = async () => {
    try {
      const r = await api.appConfig()
      setSymbolsText((r.config.crypto.symbols ?? ['BTCUSDT', 'ETHUSDT']).join(', '))
      setEveryMin(r.config.crypto.everyMin || 15)
      setUseProxy(!!r.config.crypto.proxy)
      setCfgModal(true)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e))
    }
  }

  const saveModuleCfg = async () => {
    setSavingCfg(true)
    try {
      const r = await api.appConfig()
      const syms = symbolsText
        .split(/[,，\s]+/)
        .map((x) => x.trim().toUpperCase())
        .filter(Boolean)
      await api.saveAppConfig({
        ...r.config,
        crypto: { ...r.config.crypto, symbols: syms, everyMin, proxy: useProxy },
      })
      toast.success('加密行情设置已更新并立即生效')
      setCfgModal(false)
      loadState()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e))
    } finally {
      setSavingCfg(false)
    }
  }

  const loadOlder = useCallback(() => {
    const reqKey = `${symbol}:${interval}`
    if (!symbol || !moreRef.current || loadingMoreRef.current || earliestRef.current <= 0) return
    loadingMoreRef.current = true
    setLoadingMore(true)
    const beforeT = earliestRef.current
    api
      .cryptoKlines(symbol, interval, beforeT, 500)
      .then(
        (r) => {
          if (activeKeyRef.current !== reqKey) return
          if (r.klines.length === 0) {
            moreRef.current = false
            return
          }
          setBars((prev) => {
            const seen = new Set(prev.map((x) => x.t))
            const fresh = r.klines.filter((x) => !seen.has(x.t))
            if (fresh.length === 0) {
              moreRef.current = false
              return prev
            }
            const next = [...fresh, ...prev]
            earliestRef.current = next[0].t
            moreRef.current = r.more
            return next
          })
        },
        (e: Error) => {
          if (activeKeyRef.current !== reqKey) return
          setError(e.message)
        },
      )
      .finally(() => {
        if (activeKeyRef.current === reqKey) {
          loadingMoreRef.current = false
          setLoadingMore(false)
        }
      })
  }, [symbol, interval])

  const kline = useMemo<KlineData | null>(() => {
    if (bars.length === 0) return null
    const daily = interval === '1d'
    const close = bars.map((b) => b.c)
    return withTechnicalIndicators({
      dates: bars.map((b) => label(b.t, daily)),
      times: daily ? undefined : bars.map((b) => b.t / 1000),
      tz: 0,
      close,
      open: bars.map((b) => b.o),
      high: bars.map((b) => b.h),
      low: bars.map((b) => b.l),
      volume: bars.map((b) => b.v),
      title: `${symbol} ${IV_TEXT[interval] ?? interval}`,
      digits: digitsFor(close[close.length - 1]),
      volUnit: baseOf(symbol),
    }, technical, undefined, palette)
  // Theme changes refresh CSS variables used while building this chart option.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bars, interval, symbol, theme, technical, palette])

  const sync = () => {
    setBusy(true)
    api
      .syncCrypto()
      .then(loadState, (e: Error) => setError(e.message))
      .finally(() => setBusy(false))
  }

  if (state && !state.configured) {
    return (
      <div className="page">
        <div className="page-head">
          <div>
            <h1>加密行情</h1>
            <p className="sub">7×24 小时本地数字资产 K 线与实时现价监控。</p>
          </div>
        </div>
        <div className="panel flex flex-col items-center justify-center gap-4 py-16 text-center">
          <div className="text-sm font-semibold text-[var(--ink)]">尚未安装或启用加密行情数据源插件</div>
          <p className="m-0 max-w-md text-xs leading-relaxed text-[var(--ink-2)]">
            前往「插件与模块」页面点击一键安装「币安 Binance」或「欧易 OKX」插件后，无需重启服务即可自动开始同步 BTC / ETH 行情。
          </p>
          <a href="#/plugins" className="btn btn-primary no-underline">
            前往插件商店一键安装 →
          </a>
        </div>
      </div>
    )
  }

  const last = bars[bars.length - 1]
  const chg = last && last.o > 0 ? last.c / last.o - 1 : null
  const cov = state?.configured ? state.coverage.filter((c) => c.symbol === symbol) : []
  const price = ticks[symbol]

  return (
    <div className="page">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="m-0">加密行情</h1>
          <p className="sub mt-1">7×24 本地 K 线与实时现价监控（存储于本地 DuckDB 时序库）。</p>
        </div>
        <div className="actions flex-wrap">
          {state?.configured && symbol && <SetAlertButton target={{ kind: 'crypto', code: symbol, name: '' }} />}
          <button type="button" className="btn" onClick={openModuleCfg}>
            <SlidersHorizontal className="h-3.5 w-3.5" />
            交易对与代理设置
          </button>
        </div>
      </div>

      {error && (
        <div className="error" role="alert">
          {error}
        </div>
      )}

      {state?.configured && <CryptoTickerStrip symbols={state.symbols} symbol={symbol} ticks={ticks} onSelect={selectSymbol} market={palette} />}
      {state?.configured && symbol && <CryptoSignals key={symbol} symbol={symbol} intervals={IV_TEXT} syncing={!!running} market={palette} />}

      {state?.configured && (
        <section className="panel overflow-hidden">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--line)] px-4 py-3">
            <div className="flex flex-wrap items-center gap-3">
              <div className="seg">
                {state.intervals.map((iv) => (
                  <button key={iv} className={iv === interval ? 'on' : ''} onClick={() => setInterval_(iv)}>
                    {IV_TEXT[iv] ?? iv}
                  </button>
                ))}
              </div>

              {price && (
                <div className="flex items-center gap-2.5 border-l border-[var(--line)] pl-3">
                  <button
                    type="button"
                    onClick={() => setLiveOn((v) => !v)}
                    title={liveOn ? '图表与现价每 2 秒实时刷新（点击暂停）' : '实时刷新已暂停（点击恢复）'}
                    className="inline-flex items-center gap-1.5 rounded-full border border-[var(--line)] bg-[var(--bg-subtle)] px-2 py-0.5 text-[11px] font-medium text-[var(--ink-2)] hover:border-[var(--accent)]"
                  >
                    <span className="relative flex h-2 w-2">
                      {liveOn && <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-[var(--ok)] opacity-60" />}
                      <span className={`relative inline-flex h-2 w-2 rounded-full ${liveOn ? 'bg-[var(--ok)]' : 'bg-[var(--ink-3)]'}`} />
                    </span>
                    {liveOn ? '实时 · 2s' : '已暂停'}
                  </button>
                  <span className="text-lg font-bold tracking-tight mono text-[var(--ink)]">
                    ${fmtNumber(price.price,digitsFor(price.price))}
                  </span>
                  {chg !== null && (
                    <span
                      className={`inline-flex items-center gap-0.5 rounded-full px-2 py-0.5 text-xs font-semibold mono ${chg >= 0 ? colors.upClass : colors.downClass}`}
                      style={{ backgroundColor: `color-mix(in srgb, ${chg >= 0 ? colors.up : colors.down} 14%, transparent)` }}
                    >
                      {chg >= 0 ? <ArrowUpRight className="h-3.5 w-3.5" /> : <ArrowDownRight className="h-3.5 w-3.5" />}
                      {fmtNumber(chg * 100,2)}%
                      <span className="ml-1 font-normal">本根 K 线</span>
                    </span>
                  )}
                  {price.pct24h !== undefined && <span className={price.pct24h >= 0 ? colors.upClass : colors.downClass}>{fmtNumber(price.pct24h,2)}% / 24h</span>}
                  <span className="text-[11px] text-[var(--ink-3)] uppercase">{price.source}</span>
                </div>
              )}
            </div>

            <div className="flex items-center gap-2">
              <div className="seg">
                {RENDERERS.map((r) => (
                  <button key={r.id} className={r.id === renderer.id ? 'on' : ''} onClick={() => setRenderer(r.id)}>
                    {r.label}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="border-b border-[var(--line)] px-4 py-2">
            <TechnicalControls settings={technical} onChange={setTechnical} />
          </div>
          <div className="p-2">
            {kline ? (
              <Suspense fallback={<div className="empty" style={{ height: 550 }}>加载图表…</div>}>
                <renderer.Component
                  palette={palette}
                  data={kline}
                  height={550}
                  seriesKey={`${symbol}:${interval}`}
                  onReachLeft={loadOlder}
                  loadingMore={loadingMore}
                />
              </Suspense>
            ) : (
              <div className="empty" style={{ height: 550 }}>
                {symbol ? '正在实时加载该周期 K 线…' : '加载中…'}
              </div>
            )}
          </div>
        </section>
      )}

      {state?.configured && (
        <section className="panel overflow-hidden">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--line)] px-5 py-3.5">
            <div className="flex flex-wrap items-center gap-2.5">
              <strong className="text-sm font-semibold">本地后台归档状态</strong>
              <span className={`tag ${state.status.running ? 'tag-cold' : 'tag-ok'}`}>
                {state.status.running ? '归档同步中' : `后台每 ${state.status.every} 全量归档`}
              </span>
              <span className="text-xs text-[var(--ink-3)]">（上方看盘图表已独立开启 2 秒实时刷新，无需等待后台归档）</span>
              {state.status.lastRun && (
                <span className="text-xs text-[var(--ink-2)] mono">
                  上次 {new Date(state.status.lastRun).toLocaleString('zh-CN')}
                </span>
              )}
              {state.status.errors > 0 && <span className="tag tag-bad">{state.status.errors} 项失败</span>}
            </div>
            <button className="btn" onClick={sync} disabled={busy || state.status.running}>
              <RefreshCw className={`h-3.5 w-3.5 ${state.status.running ? 'animate-spin' : ''}`} />
              {state.status.running ? '同步中…' : '立即同步'}
            </button>
          </div>
          <div className="table-scroll">
            <table className="table static">
              <thead>
                <tr>
                  <th>交易对</th>
                  <th>周期</th>
                  <th className="num">已存根数</th>
                  <th>最早时间</th>
                  <th>最新时间</th>
                  <th>来源插件</th>
                </tr>
              </thead>
              <tbody>
                {cov.map((c) => (
                  <tr key={c.interval}>
                    <td className="font-medium">{c.symbol}</td>
                    <td>{IV_TEXT[c.interval] ?? c.interval}</td>
                    <td className="num mono">{c.count.toLocaleString()}</td>
                    <td className="mono text-xs text-[var(--ink-2)]">{label(c.first, false)}</td>
                    <td className="mono text-xs text-[var(--ink-2)]">{label(c.last, false)}</td>
                    <td>
                      <span className="tag tag-muted">{c.source}</span>
                    </td>
                  </tr>
                ))}
                {cov.length === 0 && (
                  <tr>
                    <td colSpan={6} className="muted">
                      本地还没有 {symbol} 的数据，点击右上角「立即同步」即可拉取。
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {cfgModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4 backdrop-blur-xs" onClick={() => setCfgModal(false)}>
          <div className="w-full max-w-md rounded-2xl border border-[var(--line-strong)] bg-[var(--panel)] p-5 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between border-b border-[var(--line)] pb-3">
              <strong className="text-sm font-semibold">加密行情品种与同步设置</strong>
              <button type="button" onClick={() => setCfgModal(false)} className="text-[var(--ink-3)] hover:text-[var(--ink)]">
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="mt-4 space-y-3">
              <label className="field">
                <span>关注的交易对（逗号分隔）</span>
                <input className="mono" value={symbolsText} onChange={(e) => setSymbolsText(e.target.value)} placeholder="BTCUSDT, ETHUSDT, SOLUSDT" />
              </label>
              <label className="field">
                <span>自动同步间隔（分钟）</span>
                <input type="number" min={1} value={everyMin} onChange={(e) => setEveryMin(e.target.valueAsNumber || 15)} />
              </label>
              <label className="field-check text-xs">
                <input type="checkbox" checked={useProxy} onChange={(e) => setUseProxy(e.target.checked)} />
                <span>通过「系统设置」中配置的海外 HTTP 代理访问交易所</span>
              </label>
            </div>
            <div className="mt-5 flex justify-end gap-2">
              <button type="button" className="btn" onClick={() => setCfgModal(false)}>
                取消
              </button>
              <button type="button" className="btn btn-primary" disabled={savingCfg} onClick={saveModuleCfg}>
                {savingCfg ? '保存中…' : '保存并立即生效'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
