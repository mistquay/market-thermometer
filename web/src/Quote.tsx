import { fmtNumber, SECURITY_KIND_TEXT, signedPct } from './fmt'
import { Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { ArrowDownRight, ArrowUpRight, CandlestickChart, NotebookPen, RefreshCw, Search, Star, Wallet, X } from 'lucide-react'
import { api, type IntradayBar, type LiveQuote, type NewsItem, type SecurityHit, type SecuritySeries } from './api'
import EChart, { type EChartsOption } from './EChart'
import { useChartTheme } from './hooks/useChartTheme'
import { RENDERERS, useKlineRenderer, type KlineData, type KlineMarker, type KlineTradeFocus } from './kline/kline'
import { NotesBox } from './NotesBox'
import QuoteQuickNav from './QuoteQuickNav'
import QuoteResearchPane from './QuoteResearchPane'
import { useToast } from './ui/Feedback'
import { useLiveStream } from './hooks/useLiveStream'
import { SetAlertButton } from './PriceAlerts'
import { TechnicalControls, useTechnicalSettings, withTechnicalIndicators } from './kline/TechnicalControls'
import { isQuoteTarget, quoteHash, readRecentSecurities, rememberSecurity, type RecentSec } from './quoteTargets'
import { rememberPaletteVisit } from './paletteRoutes'
import { newsMarkerDate } from './newsLogic'
import { StockBoardTags } from './StockBoardTags'
import { SecName } from './ui/SecName'
import { cleanSecName, NAME_PENDING, secLabel } from './ui/secNameModel'
import { useValuationLink } from './quoteValuationLink'
import { isDailyOrHigher } from './valuationLink'
import { readStorage, writeStorage } from './safeStorage'
import { initialQuoteInterval, isWatchedTarget, readQuoteInterval, writeQuoteInterval, type QuoteInterval } from './quotePrefs'
import { resolveHash } from './navigationModel'

const KIND_TEXT = SECURITY_KIND_TEXT
const CORE_ETFS: RecentSec[] = [
  ['510300', '沪深300ETF'], ['588000', '科创50ETF'], ['159915', '创业板ETF'], ['515080', '中证红利ETF'],
  ['513180', '恒生科技ETF'], ['513100', '纳指ETF'], ['518880', '黄金ETF'], ['511010', '国债ETF'],
].map(([code, name]) => ({ kind: 'fund', code, name }))
const MAJOR_INDICES: RecentSec[] = [
  ['000300', '沪深300'], ['000001', '上证指数'], ['399006', '创业板指'], ['000688', '科创50'],
].map(([code, name]) => ({ kind: 'index', code, name }))

/** 计算最新值分位以及 20% / 50% / 80% 历史分位带阈值。 */
function percentileBands(xs: (number | null)[]) {
  const idx = xs.map((x, i) => (x !== null && x > 0 ? i : -1)).filter((i) => i >= 0)
  if (idx.length < 20) return null
  const vals = idx.map((i) => xs[i] as number)
  const last = vals[vals.length - 1]
  const below = vals.filter((v) => v < last).length
  const equal = vals.filter((v) => v === last).length
  const sorted = [...vals].sort((a, b) => a - b)
  const q = (p: number) => sorted[Math.min(sorted.length - 1, Math.max(0, Math.floor((sorted.length - 1) * p)))]
  return {
    last,
    pct: ((below + 0.5 * equal) / vals.length) * 100,
    n: vals.length,
    from: idx[0],
    p20: q(0.2),
    p50: q(0.5),
    p80: q(0.8),
  }
}

type QuoteTarget = { kind: string; code: string; tradeFocus?: KlineTradeFocus }
const datePattern = /^\d{4}-\d{2}-\d{2}$/

function fromHash(): QuoteTarget | null {
  // V7：#/watch?kind=&code=、#/watch/<kind>/<code>、#/watch/<code>，以及旧 #/quote… 都由 resolveHash 统一解析。
  const route = resolveHash(location.hash)
  if (route.page !== 'quote') return null
  const [first = '', second = ''] = route.rest
  if (route.rest.length === 2 && /^(stock|fund|ofund)$/.test(first) && /^\d{6}$/.test(second)) return { kind: first, code: second }
  if (route.rest.length === 1 && /^\d{6}$/.test(first)) return { kind: 'stock', code: first }
  if (route.rest.length) return null
  const params = new URLSearchParams(route.query)
  const kind = params.get('kind') ?? '', code = params.get('code') ?? ''
  if (!isQuoteTarget(kind, code)) return null
  const date = params.get('date') ?? '', end = params.get('end') || date
  const tradeFocus = datePattern.test(date) && datePattern.test(end) && date <= end ? { from: date, to: end, open: params.get('open') === '1' } : undefined
  return { kind, code, tradeFocus }
}

/** 看盘页没有指定标的（#/watch 或旧 #/quote，不带参数）：自动打开最近看过或自选第一只。 */
function isBareQuoteHash() {
  const route = resolveHash(location.hash)
  return route.page === 'quote' && route.rest.length === 0 && route.query === ''
}

type FillItem = {
  id: number; accountId: number; accountName: string; side: 'buy' | 'sell'; fillDate: string; fillPrice: number; qty: number; amount: number; note?: string
}

type ValTab = 'pe' | 'pb' | 'both'
type ValWin = '3y' | '5y' | 'all'

const QUOTE_INTERVALS: { id: QuoteInterval; label: string }[] = [
  { id: '1m', label: '1分' },
  { id: '5m', label: '5分' },
  { id: '15m', label: '15分' },
  { id: '30m', label: '30分' },
  { id: '60m', label: '60分' },
  { id: '1d', label: '日线' },
]

export default function Quote() {
  const [target, setTarget] = useState(fromHash)
  const [series, setData] = useState<SecuritySeries | null>(null)
  const data = series?.kind === target?.kind && series?.code === target?.code ? series : null
  const [recent, setRecent] = useState(readRecentSecurities)
  const [watched, setWatched] = useState<RecentSec[] | null>(null)
  const [watchBusy, setWatchBusy] = useState(false)
  const [quickGroup, setQuickGroup] = useState('')
  const [liveQuote, setLiveQuote] = useState<LiveQuote | null>(null)
  const [workspaceQuotes, setWorkspaceQuotes] = useState<Record<string, LiveQuote>>({})
  const [recentAlertLogs, setRecentAlertLogs] = useState<Awaited<ReturnType<typeof api.priceAlertLogs>>>([])
  const [rightSections, setRightSections] = useState({ orderbook: true, alerts: true, notes: true })
  const [interval, setInterval_] = useState<QuoteInterval>(readQuoteInterval)
  const [intradayBars, setIntradayBars] = useState<IntradayBar[]>([])
  const [intradayLoading, setIntradayLoading] = useState(false)
  const [showOrderbook, setShowOrderbook] = useState(false)
  const [fills, setFills] = useState<FillItem[]>([])
  const [securityNews, setSecurityNews] = useState<NewsItem[]>([])
  const [mode, setMode] = useState<'qfq' | 'hfq' | 'none'>('qfq')
  const [valTab, setValTab] = useState<ValTab>('pe')
  const [valWin, setValWin] = useState<ValWin>('5y')
  const [followKline, setFollowKline] = useState(() => readStorage('mt-val-follow') !== 'off')
  const [q, setQ] = useState('')
  const [hits, setHits] = useState<SecurityHit[]>([])
  const [openHits, setOpenHits] = useState(false)
  const [error, setError] = useState('')
  const [loadingMore, setLoadingMore] = useState(false)
  const [narrow, setNarrow] = useState(() => window.matchMedia('(max-width: 767px)').matches)
  const [refreshing, setRefreshing] = useState(false)
  const [workspaceLeft, setWorkspaceLeft] = useState(() => Number(readStorage('mt-quote-left') || 220))
  const [workspaceRight, setWorkspaceRight] = useState(() => Number(readStorage('mt-quote-right') || 260))
  const [mobilePane, setMobilePane] = useState<'left' | 'right' | null>(null)
  const hasMoreRef = useRef(false)
  const loadingMoreRef = useRef(false)
  // P9-B4：加载更早 K 线失败后不再永久锁死 hasMore，只做 3 秒冷却，继续向左拖动即可重试。
  const olderRetryAtRef = useRef(0)
  const earliestRef = useRef('')
  const intradayNextOffsetRef = useRef(0)
  const intradayHasMoreRef = useRef(false)
  const activeKeyRef = useRef('')
  const seriesRequest = useRef(0)
  const intradayRequest = useRef(0)
  const searchRef = useRef<HTMLDivElement>(null)
  const notesRef = useRef<HTMLDivElement>(null)
  const chartTheme = useChartTheme()
  const toast = useToast()

  useEffect(() => {
    const media = window.matchMedia('(max-width: 767px)')
    const resize = () => setNarrow(media.matches)
    media.addEventListener('change', resize)
    return () => media.removeEventListener('change', resize)
  }, [])

  const workspaceItems = useMemo(() => {
    const seen = new Set<string>()
    return [...(watched ?? []), ...recent, ...CORE_ETFS].filter((item) => {
      const key = `${item.kind}:${item.code}`
      if (seen.has(key)) return false
      seen.add(key)
      return true
    })
  }, [recent, watched])

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (!event.altKey || (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') || workspaceItems.length === 0) return
      event.preventDefault()
      const index = workspaceItems.findIndex((item) => item.kind === target?.kind && item.code === target?.code)
      const next = workspaceItems[(index + (event.key === 'ArrowDown' ? 1 : -1) + workspaceItems.length) % workspaceItems.length]
      location.hash = quoteHash(next)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [target, workspaceItems])

  useEffect(() => {
    writeStorage('mt-quote-left', String(workspaceLeft))
    writeStorage('mt-quote-right', String(workspaceRight))
  }, [workspaceLeft, workspaceRight])

  const beginResize = useCallback((side: 'left' | 'right', event: React.PointerEvent<HTMLDivElement>) => {
    event.preventDefault()
    const startX = event.clientX
    const startWidth = side === 'left' ? workspaceLeft : workspaceRight
    const onMove = (move: PointerEvent) => {
      const delta = move.clientX - startX
      const next = Math.max(side === 'left' ? 180 : 220, Math.min(side === 'left' ? 340 : 380, startWidth + (side === 'left' ? delta : -delta)))
      if (side === 'left') setWorkspaceLeft(next)
      else setWorkspaceRight(next)
    }
    const onUp = () => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
    }
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp, { once: true })
  }, [workspaceLeft, workspaceRight])

  useEffect(() => {
    const on = () => setTarget(fromHash())
    window.addEventListener('hashchange', on)
    return () => window.removeEventListener('hashchange', on)
  }, [])

  useEffect(() => {
    let current = true
    api.stockWatch().then((items) => {
      if (current) setWatched(items.filter((item) => isQuoteTarget(item.kind, item.code)))
    }, () => { if (current) setWatched([]) })
    return () => { current = false }
  }, [])

  useEffect(() => {
    if (target || !isBareQuoteHash()) return
    const remembered = recent[0]
    if (!remembered && watched === null) return
    const preferred = remembered ?? watched?.find((item) => item.kind === 'stock' || item.kind === 'fund') ?? watched?.[0] ?? CORE_ETFS[0]
    const next = { kind: preferred.kind, code: preferred.code }
    history.replaceState(history.state, '', quoteHash(next))
    setTarget(next)
  }, [target, recent, watched])

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (searchRef.current && !searchRef.current.contains(e.target as Node)) setOpenHits(false)
    }
    document.addEventListener('mousedown', onClick)
    return () => document.removeEventListener('mousedown', onClick)
  }, [])

  useEffect(() => {
    if (!target) return
    const requestRef = seriesRequest
    const reqKey = `${target.kind}:${target.code}`
    const request = ++seriesRequest.current
    const current = () => seriesRequest.current === request
    activeKeyRef.current = reqKey
    hasMoreRef.current = false
    loadingMoreRef.current = false
    earliestRef.current = ''
    setLoadingMore(false)
    setRefreshing(false)
    setData(null)
    setLiveQuote(null)
    setIntradayBars([])
    // WP-8 U11：只有日线的标的强制 1d，其余恢复用户记住的周期。
    setInterval_(initialQuoteInterval(target.kind === 'ofund' || target.kind === 'index' || !!target.tradeFocus, readQuoteInterval()))
    setError('')
    setFills([])
    const options = { from: target.tradeFocus?.from }
    const applySeries = (res: SecuritySeries) => {
      if (!current()) return
      setData(res)
      hasMoreRef.current = !!res.hasMore
      earliestRef.current = res.dates[0] ?? ''
      if (res.dates.length) {
        const entry = { kind: res.kind, code: res.code, name: cleanSecName(res.code, res.name) }
        setRecent(rememberSecurity(entry))
        rememberPaletteVisit({ href: quoteHash(entry), title: secLabel(entry.code, entry.name), detail: 'K 线看盘' })
      }
    }
    api.securitySeries(target.kind, target.code, { ...options, local: true }).then(
      (res) => {
        if (!current()) return
        if (!res.needsRefresh || res.dates.length) applySeries(res)
        if (res.needsRefresh) {
          api.securitySeries(target.kind, target.code, options).then(applySeries, (e: Error) => {
            if (current() && !res.dates.length) setError(e.message)
          })
        }
      },
      (e: Error) => { if (current()) setError(e.message) },
    )
    if (target.kind === 'stock' || target.kind === 'fund') {
      api.securityFills(target.kind, target.code).then((result) => { if (current()) setFills(result) }, () => {})
    }
    return () => {
      requestRef.current++
      activeKeyRef.current = ''
    }
  }, [target])

  const newsKind = target?.kind
  const newsCode = target?.code
  useEffect(() => {
    if (!newsKind || (newsKind !== 'stock' && newsKind !== 'fund') || !newsCode) { setSecurityNews([]); return }
    let active = true
    setSecurityNews([])
    api.securityNews(newsKind, newsCode).then(news => { if (active) setSecurityNews(news) }).catch(() => { if (active) setSecurityNews([]) })
    return () => { active = false }
  }, [newsKind, newsCode])

  const stockTarget = target && (target.kind === 'stock' || target.kind === 'fund') ? target : null
  const lastMinute = useRef('')
  const minuteReady = useRef(false)
  const minuteRefresh = useRef(false)

  const pullIntraday = useCallback((initial: boolean) => {
    if (!target || (target.kind !== 'stock' && target.kind !== 'fund') || interval === '1d') return
    const request = intradayRequest.current
    minuteRefresh.current = true
    api.securityIntraday(target.kind, target.code, interval, 0, initial ? 320 : 5).then(
      (res) => {
        if (intradayRequest.current !== request) return
        if (initial) {
          setIntradayBars(res.bars)
          intradayNextOffsetRef.current = res.nextOffset
          intradayHasMoreRef.current = res.hasMore
          minuteReady.current = true
        } else if (res.bars.length > 0) {
          setIntradayBars((prev) => {
            const byTime = new Map(prev.map((bar) => [bar.t, bar]))
            for (const bar of res.bars) byTime.set(bar.t, bar)
            return Array.from(byTime.values()).sort((a, b) => a.t - b.t)
          })
        }
      },
      (e: Error) => { if (initial && intradayRequest.current === request) setError(e.message) },
    ).finally(() => {
      if (intradayRequest.current !== request) return
      minuteRefresh.current = false
      if (initial) setIntradayLoading(false)
    })
  }, [target, interval])

  useEffect(() => {
    const requestRef = intradayRequest
    intradayRequest.current++
    lastMinute.current = ''
    minuteReady.current = false
    minuteRefresh.current = false
    if (!stockTarget || interval === '1d') {
      setIntradayBars([])
      setIntradayLoading(false)
      return
    }
    intradayNextOffsetRef.current = 0
    intradayHasMoreRef.current = false
    loadingMoreRef.current = false
    setLoadingMore(false)
    setIntradayLoading(true)
    pullIntraday(true)
    return () => { requestRef.current++ }
  }, [stockTarget, interval, pullIntraday])

  useLiveStream<{ stock_quote: LiveQuote }>(
    stockTarget ? `quote:${stockTarget.kind}:${stockTarget.code}` : null,
    { stock_quote: (quote) => {
      if (`${quote.kind}:${quote.code}` !== activeKeyRef.current) return
      setLiveQuote(quote)
      if (!quote.trading || interval === '1d' || minuteRefresh.current) return
      const minute = quote.time.slice(0, 16)
      if (minute !== lastMinute.current) {
        lastMinute.current = minute
        pullIntraday(!minuteReady.current)
      }
    } },
    async () => stockTarget ? { stock_quote: await api.securityQuote(stockTarget.kind, stockTarget.code) } : {},
  )

  const workspaceTopic = useMemo(() => workspaceItems.slice(0, 12)
    .filter((item) => item.kind === 'stock' || item.kind === 'fund')
    .map((item) => `quote:${item.kind}:${item.code}`).join(','), [workspaceItems])
  useLiveStream<{ stock_quote: LiveQuote }>(workspaceTopic || null, {
    stock_quote: (quote) => setWorkspaceQuotes((current) => ({ ...current, [`${quote.kind}:${quote.code}`]: quote })),
  }, async () => ({}))

  useEffect(() => {
    if (!target || (target.kind !== 'stock' && target.kind !== 'fund')) {
      setRecentAlertLogs([])
      return
    }
    let active = true
    api.priceAlertLogs(20).then((items) => {
      if (active) setRecentAlertLogs(items.filter((item) => item.kind === target.kind && item.code === target.code).slice(0, 5))
    }, () => {})
    return () => { active = false }
  }, [target])

  const loadOlder = useCallback(() => {
    if (!target || (target.kind !== 'stock' && target.kind !== 'fund')) return
    if (interval !== '1d') {
      const request = intradayRequest.current
      if (!intradayHasMoreRef.current || loadingMoreRef.current || Date.now() < olderRetryAtRef.current) return
      loadingMoreRef.current = true
      setLoadingMore(true)
      const off = intradayNextOffsetRef.current
      api
        .securityIntraday(target.kind, target.code, interval, off, 320)
        .then(
          (res) => {
            if (intradayRequest.current !== request) return
            if (res.bars.length === 0) {
              intradayHasMoreRef.current = false
              return
            }
            intradayNextOffsetRef.current = res.nextOffset
            intradayHasMoreRef.current = res.hasMore
            setIntradayBars((prev) => {
              const seen = new Set(prev.map((x) => x.t))
              const fresh = res.bars.filter((x) => !seen.has(x.t))
              if (fresh.length === 0) {
                intradayHasMoreRef.current = false
                return prev
              }
              return [...fresh, ...prev]
            })
          },
          (e: Error) => {
            if (intradayRequest.current !== request) return
            olderRetryAtRef.current = Date.now() + 3000
            toast.error(`加载更早分钟线失败：${e.message}（继续向左拖动可重试）`)
          },
        )
        .finally(() => {
          if (intradayRequest.current === request) {
            loadingMoreRef.current = false
            setLoadingMore(false)
          }
        })
      return
    }
    const request = seriesRequest.current
    if (!hasMoreRef.current || loadingMoreRef.current || !earliestRef.current || Date.now() < olderRetryAtRef.current) return
    loadingMoreRef.current = true
    setLoadingMore(true)
    const before = earliestRef.current
    api
      .securitySeries(target.kind, target.code, { before })
      .then(
        (res) => {
          if (seriesRequest.current !== request) return
          const nextFirst = res.dates[0] ?? ''
          if (!nextFirst || nextFirst >= before) {
            hasMoreRef.current = false
            return
          }
          earliestRef.current = nextFirst
          hasMoreRef.current = !!res.hasMore
          setData(res)
        },
        (e: Error) => {
          if (seriesRequest.current !== request) return
          olderRetryAtRef.current = Date.now() + 3000
          toast.error(`加载更早 K 线失败：${e.message}（继续向左拖动可重试）`)
        },
      )
      .finally(() => {
        if (seriesRequest.current === request) {
          loadingMoreRef.current = false
          setLoadingMore(false)
        }
      })
  }, [target, interval, toast])

  const refreshLive = useCallback(() => {
    if (!target || (target.kind !== 'stock' && target.kind !== 'fund') || refreshing) return
    const request = seriesRequest.current
    const current = () => seriesRequest.current === request
    const showError = (e: Error) => { if (current()) toast.error(e.message) }
    setRefreshing(true)
    const tasks: Promise<unknown>[] = [
      api.securityQuote(target.kind, target.code).then(
        (qres) => {
          if (current()) setLiveQuote(qres)
        },
        () => {},
      ),
    ]
    if (interval === '1d') {
      tasks.push(
        api.securitySeries(target.kind, target.code, { refresh: true }).then(
          (res) => {
            if (!current()) return
            setData(res)
            hasMoreRef.current = !!res.hasMore
            earliestRef.current = res.dates[0] ?? ''
          },
          showError,
        ),
      )
    } else {
      const minuteRequest = intradayRequest.current
      tasks.push(
        api.securityIntraday(target.kind, target.code, interval, 0, 320).then(
          (res) => {
            if (intradayRequest.current !== minuteRequest) return
            setIntradayBars((prev) => {
              const map = new Map(prev.map((b) => [b.t, b]))
              for (const b of res.bars) map.set(b.t, b)
              return Array.from(map.values()).sort((a, b) => a.t - b.t)
            })
          },
          showError,
        ),
      )
    }
    Promise.all(tasks)
      .then(() => { if (current()) toast.success('行情已刷新') })
      .finally(() => { if (current()) setRefreshing(false) })
  }, [target, interval, refreshing, toast])

  useEffect(() => {
    if (!q.trim()) {
      setHits([])
      setOpenHits(false)
      return
    }
    let active = true
    const t = setTimeout(
      () =>
        api.searchSecurities(q).then(
          (r) => {
            if (!active) return
            setHits(r.items)
            setOpenHits(true)
          },
          () => {},
        ),
      200,
    )
    return () => { active = false; clearTimeout(t) }
  }, [q])

  const prices = useMemo(() => {
    if (!data) return []
    if (data.kind === 'ofund') return mode === 'none' ? data.close : data.adjusted
    if (mode === 'none') return data.close
    if (mode === 'hfq') return data.adjusted
    const n = data.adjusted.length
    const k = n > 0 && data.adjusted[n - 1] > 0 ? data.close[n - 1] / data.adjusted[n - 1] : 1
    return data.adjusted.map((x) => x * k)
  }, [data, mode])

  const modeText =
    data?.kind === 'ofund'
      ? mode === 'none'
        ? '单位净值'
        : '累计净值'
      : mode === 'qfq'
        ? '前复权'
        : mode === 'hfq'
          ? '后复权'
          : '不复权'
  const hasK = !!data?.high
  const tradeFocus = interval === '1d' && data && data.kind === target?.kind && data.code === target.code ? target.tradeFocus : undefined
  const [technical, setTechnical] = useTechnicalSettings()
  const [benchmark, setBenchmark] = useState<{ from: string; closes: Record<string, number> }>()
  const [benchmarkError, setBenchmarkError] = useState('')
  const comparisonFrom = technical.relative && interval === '1d' && data && data.kind !== 'ofund' && (data.kind !== 'index' || data.code !== '000300') ? data.dates[0] : undefined
  useEffect(() => {
    if (!comparisonFrom) return
    let current = true
    setBenchmarkError('')
    api.indicesHistory(['000300'], comparisonFrom).then(({ series }) => {
      if (!current) return
      const closes = series['000300']
      if (closes && Object.keys(closes).length) setBenchmark({ from: comparisonFrom, closes })
      else setBenchmarkError('暂无可用的沪深300日线')
    }, () => { if (current) setBenchmarkError('沪深300日线加载失败') })
    return () => { current = false }
  }, [comparisonFrom])

  const kline = useMemo<KlineData | null>(() => {
    void chartTheme // K 线渲染器在主题切换时按新 CSS 变量重建（chartTheme 变化即换肤）
    if (interval !== '1d' && target && (target.kind === 'stock' || target.kind === 'fund')) {
      if (intradayBars.length === 0) return null
      const close = intradayBars.map((b) => b.c)
      const ivLabel = QUOTE_INTERVALS.find((x) => x.id === interval)?.label ?? interval
      return withTechnicalIndicators({
        dates: intradayBars.map((b) => b.label),
        times: intradayBars.map((b) => b.t),
        tz: 28_800,
        close,
        open: intradayBars.map((b) => b.o),
        high: intradayBars.map((b) => b.h),
        low: intradayBars.map((b) => b.l),
        volume: intradayBars.map((b) => b.v),
        title: `${ivLabel} K 线（实时）`,
        digits: target.kind === 'fund' ? 3 : 2,
      }, technical)
    }
    if (!data || data.dates.length === 0) return null
    const scaled = (xs: (number | null)[] | undefined) =>
      hasK && xs ? xs.map((x, i) => (x === null ? null : (x * prices[i]) / data.close[i])) : null
    const dates = [...data.dates]
    const close = [...prices]
    const open = scaled(data.open) ? [...scaled(data.open)!] : null
    const high = scaled(data.high) ? [...scaled(data.high)!] : null
    const low = scaled(data.low) ? [...scaled(data.low)!] : null
    const volume = hasK && data.volume ? [...data.volume] : null

    // 盘中或最新报价领先于本地日线时，在日线末尾动态合成当日实时 K 线（不污染本地 DuckDB 日线库）
    if (
      liveQuote &&
      liveQuote.code === data.code &&
      liveQuote.price > 0 &&
      liveQuote.date &&
      (data.kind === 'stock' || data.kind === 'fund')
    ) {
      const lastDate = dates[dates.length - 1]
      const qClose = liveQuote.price
      const qOpen = liveQuote.open > 0 ? liveQuote.open : qClose
      const qHigh = liveQuote.high > 0 ? Math.max(liveQuote.high, qOpen, qClose) : Math.max(qOpen, qClose)
      const qLow = liveQuote.low > 0 ? Math.min(liveQuote.low, qOpen, qClose) : Math.min(qOpen, qClose)
      const ratio =
        mode === 'hfq' && data.close.length > 0 && data.close[data.close.length - 1] > 0
          ? prices[prices.length - 1] / data.close[data.close.length - 1]
          : 1
      if (liveQuote.date > lastDate) {
        dates.push(liveQuote.date)
        close.push(qClose * ratio)
        open?.push(qOpen * ratio)
        high?.push(qHigh * ratio)
        low?.push(qLow * ratio)
        volume?.push(liveQuote.volume)
      } else if (liveQuote.date === lastDate && liveQuote.trading) {
        const lastIdx = dates.length - 1
        close[lastIdx] = qClose * ratio
        if (open) open[lastIdx] = qOpen * ratio
        if (high) high[lastIdx] = qHigh * ratio
        if (low) low[lastIdx] = qLow * ratio
        if (volume) volume[lastIdx] = liveQuote.volume
      }
    }

    const markers: KlineMarker[] = fills.map((fl) => ({
      date: fl.fillDate,
      side: fl.side,
      text: fl.side === 'buy' ? `买 ${fl.qty}` : `卖 ${fl.qty}`,
      price: fl.fillPrice,
      detail: `${fl.fillDate} [${fl.accountName}] ${fl.side === 'buy' ? '买入' : '卖出'} ${fl.qty} 股 @ ${fmtNumber(fl.fillPrice,3)}`,
    }))
    if (tradeFocus) {
      markers.push({ date: tradeFocus.from, side: 'buy', text: '策略买入' })
      if (!tradeFocus.open) markers.push({ date: tradeFocus.to, side: 'sell', text: '策略清仓' })
    }
    const newsByDate = new Map<string, NewsItem[]>()
    for (const item of securityNews) { if (item.importance < 2) continue; const date = newsMarkerDate(item.ts, dates); if (!date) continue; const list = newsByDate.get(date) ?? []; if (list.length < 5) { list.push(item); newsByDate.set(date, list) } }
    for (const [date, list] of newsByDate) markers.push({ date, side: 'sell', text: `新闻 ${list.length}`, detail: list.map(item => item.title).join('；') })
    const base = {
      dates,
      close,
      open,
      high,
      low,
      volume,
      markers,
      tradeFocus,
      title: data.kind === 'index' ? '指数收盘' : hasK ? `日线（${modeText}）` : data.kind === 'ofund' ? modeText : `收盘（${modeText}）`,
      digits: data.kind === 'fund' ? 3 : 2,
    }
    return data.kind === 'ofund' ? { ...base, lines: [] } : withTechnicalIndicators(base, technical,
      comparisonFrom && benchmark?.from === comparisonFrom && !benchmarkError ? benchmark.closes : undefined)
  }, [data, prices, modeText, hasK, fills, securityNews, chartTheme, interval, intradayBars, target, liveQuote, mode, technical, comparisonFrom, benchmark, benchmarkError, tradeFocus])

  const [renderer, setRenderer] = useKlineRenderer()

  const valuation = useMemo(() => {
    if (!data?.peTtm && !data?.pb) return null
    const winBars = valWin === '3y' ? 756 : valWin === '5y' ? 1260 : data.dates.length
    const startCut = Math.max(0, data.dates.length - winBars)
    const rawPe = (data.peTtm ?? []).slice(startCut)
    const rawPb = (data.pb ?? []).slice(startCut)
    const pe = percentileBands(rawPe)
    const pb = percentileBands(rawPb)
    if (!pe && !pb) return null
    const ink = chartTheme.css('--ink-2')
    const inkMain = chartTheme.css('--ink')
    const line = chartTheme.css('--chart-grid') || chartTheme.css('--line')
    const cold = chartTheme.css('--t-cold-2')
    const hot = chartTheme.css('--t-hot-2')
    const coldBg = chartTheme.css('--t-cold-bg')
    const hotBg = chartTheme.css('--t-hot-bg')
    const relFrom = Math.min(pe?.from ?? Infinity, pb?.from ?? Infinity)
    const absFrom = startCut + relFrom
    const dates = data.dates.slice(absFrom)
    const peSeries = (data.peTtm ?? []).slice(absFrom).map((x) => (x !== null && x > 0 ? x : null))
    const pbSeries = (data.pb ?? []).slice(absFrom)
    const mvArr = data.totalMv ?? []
    let lastMv: number | null = null
    for (let i = mvArr.length - 1; i >= 0; i--) {
      if (mvArr[i] != null && (mvArr[i] as number) > 0) {
        lastMv = mvArr[i] as number
        break
      }
    }

    const effectiveTab: ValTab = valTab === 'pe' && !pe ? 'pb' : valTab === 'pb' && !pb ? 'pe' : valTab

    const makeBands = (b: NonNullable<typeof pe>) => ({
      markLine: {
        silent: true,
        symbol: 'none',
        lineStyle: { type: 'dashed' as const, width: 1.1 },
        label: { fontSize: 10.5, position: 'insideEndTop' as const },
        data: [
          { yAxis: b.p20, lineStyle: { color: cold }, label: { formatter: `20% 低估 ${fmtNumber(b.p20,2)}`, color: cold } },
          { yAxis: b.p50, lineStyle: { color: ink }, label: { formatter: `50% 中位 ${fmtNumber(b.p50,2)}`, color: ink } },
          { yAxis: b.p80, lineStyle: { color: hot }, label: { formatter: `80% 高估 ${fmtNumber(b.p80,2)}`, color: hot } },
        ],
      },
      markArea: {
        silent: true,
        data: [
          [{ yAxis: 0, itemStyle: { color: coldBg } }, { yAxis: b.p20 }],
          [{ yAxis: b.p80, itemStyle: { color: hotBg } }, { yAxis: Math.max(b.p80 * 1.4, b.last * 1.1) }],
        ],
      },
    })

    const option: EChartsOption =
      effectiveTab === 'both'
        ? {
            animation: false,
            tooltip: {
              trigger: 'axis',
              backgroundColor: chartTheme.css('--tooltip-bg') || chartTheme.css('--panel'),
              borderColor: chartTheme.css('--tooltip-border') || chartTheme.css('--line-strong'),
              borderWidth: 1,
              textStyle: { color: inkMain, fontSize: 12 },
              valueFormatter: (v: unknown) => (typeof v === 'number' ? fmtNumber(v,2) : '—'),
            },
            legend: { top: 0, left: 0, textStyle: { color: ink, fontSize: 12 }, itemWidth: 14, itemHeight: 3 },
            grid: { left: 52, right: 52, top: 34, bottom: 50 },
            xAxis: {
              type: 'category',
              data: dates,
              boundaryGap: false,
              axisLine: { lineStyle: { color: line } },
              axisTick: { show: false },
              axisLabel: { color: ink, fontSize: 11 },
            },
            yAxis: [
              { type: 'value', scale: true, splitLine: { lineStyle: { color: line, type: 'dashed' } }, axisLabel: { color: ink, fontSize: 11 } },
              { type: 'value', scale: true, splitLine: { show: false }, axisLabel: { color: ink, fontSize: 11 } },
            ],
            dataZoom: [
              { type: 'inside' },
              { type: 'slider', height: 18, bottom: 8, borderColor: chartTheme.css('--line'), textStyle: { color: ink } },
            ],
            series: [
              {
                name: 'PE(TTM)（左轴）',
                type: 'line',
                data: peSeries,
                showSymbol: false,
                connectNulls: false,
                lineStyle: { width: 1.8, color: chartTheme.css('--accent') },
                itemStyle: { color: chartTheme.css('--accent') },
              },
              {
                name: 'PB（右轴）',
                type: 'line',
                yAxisIndex: 1,
                data: pbSeries,
                showSymbol: false,
                lineStyle: { width: 1.5, color: chartTheme.css('--t-hot-1') },
                itemStyle: { color: chartTheme.css('--t-hot-1') },
              },
            ],
          }
        : (() => {
            const isPe = effectiveTab === 'pe'
            const b = (isPe ? pe : pb)!
            const c = isPe ? chartTheme.css('--accent') : chartTheme.css('--t-hot-1')
            const bands = makeBands(b)
            return {
              animation: false,
              tooltip: {
                trigger: 'axis',
                backgroundColor: chartTheme.css('--tooltip-bg') || chartTheme.css('--panel'),
                borderColor: chartTheme.css('--tooltip-border') || chartTheme.css('--line-strong'),
                borderWidth: 1,
                textStyle: { color: inkMain, fontSize: 12 },
                valueFormatter: (v: unknown) => (typeof v === 'number' ? fmtNumber(v,2) : '—'),
              },
              legend: { top: 0, left: 0, textStyle: { color: ink, fontSize: 12 }, itemWidth: 14, itemHeight: 3 },
              grid: { left: 52, right: 24, top: 34, bottom: 50 },
              xAxis: {
                type: 'category',
                data: dates,
                boundaryGap: false,
                axisLine: { lineStyle: { color: line } },
                axisTick: { show: false },
                axisLabel: { color: ink, fontSize: 11 },
              },
              yAxis: {
                type: 'value',
                scale: true,
                splitLine: { lineStyle: { color: line, type: 'dashed' } },
                axisLabel: { color: ink, fontSize: 11 },
              },
              dataZoom: [
                { type: 'inside' },
                { type: 'slider', height: 18, bottom: 8, borderColor: chartTheme.css('--line'), textStyle: { color: ink } },
              ],
              series: [
                {
                  name: isPe ? 'PE(TTM)' : '市净率 PB',
                  type: 'line',
                  data: isPe ? peSeries : pbSeries,
                  showSymbol: false,
                  connectNulls: false,
                  lineStyle: { width: 2, color: c },
                  itemStyle: { color: c },
                  ...bands,
                },
              ],
            }
          })()
    return { pe, pb, lastMv, option, effectiveTab, from: data.dates[absFrom], dates }
  }, [data, valTab, valWin, chartTheme])

  // Q-LINK：估值图跟随日线及以上 K 线的可见区间与十字光标（开关记在本地，默认开）。
  const valLink = useValuationLink({ enabled: followKline && isDailyOrHigher(interval) && !!valuation, dates: valuation?.dates ?? [], option: valuation?.option })
  const toggleFollowKline = () => {
    const next = !followKline
    setFollowKline(next)
    writeStorage('mt-val-follow', next ? 'on' : 'off')
  }

  const n = prices.length
  const stats =
    n > 1
      ? {
          last: prices[n - 1],
          d1: prices[n - 1] / prices[n - 2] - 1,
          y1: n > 250 ? prices[n - 1] / prices[n - 251] - 1 : null,
          hi: Math.max(...prices.slice(-250)),
          lo: Math.min(...prices.slice(-250)),
        }
      : null

  const rangePos = stats && stats.hi > stats.lo ? ((stats.last - stats.lo) / (stats.hi - stats.lo)) * 100 : 50

  // WP-8 U11：“加自选”是开关，与选股页星标一致；自选列表加载前（null）按钮禁用。
  const isWatched = isWatchedTarget(watched, data)
  const toggleWatch = () => {
    if (!data || isWatched === null || watchBusy) return
    const item = { code: data.code, kind: data.kind, name: data.name }
    const same = (sec: RecentSec) => sec.code === item.code && sec.kind === item.kind
    setWatchBusy(true)
    const op = isWatched ? api.unwatchStock(item.kind, item.code) : api.watchStock(item.kind, item.code)
    op.then(
      () => {
        setWatched((prev) => isWatched ? (prev ?? []).filter((sec) => !same(sec)) : [item, ...(prev ?? []).filter((sec) => !same(sec))])
        toast.success(isWatched ? `已将 ${secLabel(item.code, item.name)} 移出自选清单` : `已将 ${secLabel(item.code, item.name)} 加入自选清单`)
      },
      (e: Error) => toast.error(e.message),
    ).finally(() => setWatchBusy(false))
  }

  const groups = [
    { key: 'watch', label: '自选', items: watched ?? [] },
    { key: 'recent', label: '最近浏览', items: recent },
    { key: 'core', label: '核心 ETF', items: CORE_ETFS },
    { key: 'index', label: '宽基指数', items: MAJOR_INDICES },
  ].filter((group) => group.items.length > 0)
  const activeGroup = groups.find((group) => group.key === quickGroup) ?? groups.find((group) => group.key === 'watch') ?? groups.find((group) => group.key === 'core')!

  return (
    <div className="page">
      {/* 顶部标题 + 子视图切换 + 悬浮式证券搜索栏 */}
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="m-0">K线看盘与估值分位</h1>
          <p className="sub mt-1">
            本地日线、模拟盘买卖点叠加与历史估值分位带。支持股票、场内 ETF 与场外基金统一检索。
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <div ref={searchRef} className="relative w-full sm:w-72">
          <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[var(--ink-3)]" />
          <input
            placeholder="输入 6 位代码或名称搜索…"
            value={q}
            onFocus={() => hits.length > 0 && setOpenHits(true)}
            onChange={(e) => setQ(e.target.value)}
            onKeyDown={(e) => e.key === 'Escape' && setOpenHits(false)}
            className="h-9 w-full rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] pr-8 pl-9 text-sm text-[var(--ink)] placeholder:text-[var(--ink-3)] focus:border-[var(--accent)] focus:ring-2 focus:ring-[var(--accent-soft)] focus:outline-none"
          />
          {q && (
            <button
              type="button"
              onClick={() => {
                setQ('')
                setHits([])
                setOpenHits(false)
              }}
              className="absolute top-1/2 right-2.5 -translate-y-1/2 text-[var(--ink-3)] hover:text-[var(--ink)]"
              aria-label="清空"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}

          {openHits && hits.length > 0 && (
            <ul className="absolute top-full right-0 left-0 z-30 mt-1.5 max-h-80 list-none overflow-y-auto rounded-xl border border-[var(--line-strong)] bg-[var(--panel)] p-1.5 shadow-[var(--shadow-md)]">
              {hits.map((h) => (
                <li key={h.kind + h.code}>
                  <a
                    href={quoteHash(h)}
                    onClick={() => {
                      setQ('')
                      setHits([])
                      setOpenHits(false)
                    }}
                    className="flex items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-sm text-[var(--ink)] no-underline transition-colors hover:bg-[var(--panel-2)]"
                  >
                    <SecName className="min-w-0" code={h.code} name={h.name} kind={h.kind} />
                    <div className="flex shrink-0 items-center gap-1.5">
                      <span className="tag tag-muted">{KIND_TEXT[h.kind]}</span>
                      {!h.hasData && <span className="tag tag-warn">无数据</span>}
                    </div>
                  </a>
                </li>
              ))}
            </ul>
          )}
          </div>
        </div>
      </div>

      <QuoteQuickNav groups={groups} activeKey={activeGroup.key} target={target} onGroupChange={setQuickGroup} />

      <div className="quote-workspace-shell" style={{ '--quote-left': `${workspaceLeft}px`, '--quote-right': `${workspaceRight}px` } as React.CSSProperties}>
        <div className="quote-workspace">
        <aside className={`quote-workspace-pane ${mobilePane === 'left' ? 'mobile-open' : ''}`} aria-label="自选与最近浏览">
          <div className="quote-workspace-title">自选 / 最近浏览</div>
          <div className="quote-workspace-list">
            {workspaceItems.slice(0, 12).map((item) => (
              <a key={`${item.kind}:${item.code}`} href={quoteHash(item)} className={target?.kind === item.kind && target.code === item.code ? 'on' : ''}>
                <SecName className="min-w-0 flex-1" code={item.code} name={item.name} kind={item.kind} />
                {workspaceQuotes[`${item.kind}:${item.code}`] && <span className={`mono text-[11px] ${workspaceQuotes[`${item.kind}:${item.code}`].changePct >= 0 ? 'up' : 'down'}`}>
                  {fmtNumber(workspaceQuotes[`${item.kind}:${item.code}`].price, item.kind === 'fund' ? 3 : 2)} {signedPct(workspaceQuotes[`${item.kind}:${item.code}`].changePct, 1)}
                </span>}
              </a>
            ))}
          </div>
          <button type="button" className="quote-mobile-close" onClick={() => setMobilePane(null)}>关闭</button>
        </aside>
        <div className="quote-resizer quote-resizer-left" role="separator" aria-orientation="vertical" aria-label="调整左栏宽度" onPointerDown={(event) => beginResize('left', event)} />
        {!data && <section className="quote-workspace-center" aria-label="当前证券">
          <CandlestickChart className="h-4 w-4 text-[var(--accent)]" />
          <span>{target ? `${secLabel(target.code, workspaceItems.find((item) => item.kind === target.kind && item.code === target.code)?.name)} ${KIND_TEXT[target.kind] ?? ''}` : '选择证券查看 K 线'}</span>
          <span className="muted text-xs">Alt + ↑ / ↓ 切换</span>
        </section>}
        <div className="quote-resizer quote-resizer-right" role="separator" aria-orientation="vertical" aria-label="调整右栏宽度" onPointerDown={(event) => beginResize('right', event)} />
        <QuoteResearchPane data={data} liveQuote={liveQuote} news={securityNews} recentAlertLogs={recentAlertLogs} rightSections={rightSections} setRightSections={setRightSections} mobilePane={mobilePane} setMobilePane={setMobilePane} />
        </div>
        <div className="quote-mobile-actions" aria-label="移动端工作区抽屉">
          <button type="button" className="btn btn-ghost text-xs" onClick={() => setMobilePane('left')}>自选 / 最近</button>
          <button type="button" className="btn btn-ghost text-xs" onClick={() => setMobilePane('right')}>盘口 / 研究</button>
        </div>

      {error && (
        <div className="error" role="alert">
          {error}
        </div>
      )}

      {data && (
        <section className="panel overflow-hidden">
          {/* 证券信息与关键行情条 + 快捷操作 */}
          <div className="flex flex-wrap items-center justify-between gap-4 border-b border-[var(--line)] px-5 py-4">
            <div className="flex flex-wrap items-center gap-4">
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-lg font-bold tracking-tight text-[var(--ink)]">{cleanSecName(data.code, data.name) || <span className="muted text-base font-medium">{NAME_PENDING}</span>}</span>
                  <span className="mono rounded bg-[var(--panel-2)] px-1.5 py-0.5 text-xs text-[var(--ink-2)]">
                    {data.code}
                  </span>
                  <span className="tag tag-muted">{KIND_TEXT[data.kind]}</span>
                  {data.kind === 'stock' && <StockBoardTags code={data.code} />}
                  {fills.length > 0 && <span className="tag tag-cold">含 {fills.length} 笔模拟成交标注</span>}
                  {liveQuote && (
                    <span className={`tag ${liveQuote.trading ? 'tag-ok' : 'tag-muted'} inline-flex items-center gap-1`}>
                      {liveQuote.trading && <span className="h-1.5 w-1.5 animate-ping rounded-full bg-[var(--ok)]" />}
                      {liveQuote.trading ? '盘中实时' : '最新报价'} · {liveQuote.source.toUpperCase()}
                    </span>
                  )}
                </div>
                {(liveQuote || stats) && (() => {
                  const showPrice = liveQuote ? liveQuote.price : stats!.last
                  const showChg = liveQuote ? liveQuote.changePct : stats!.d1
                  const showTime = liveQuote ? liveQuote.time : data.dates[n - 1]
                  const digits = data.kind === 'fund' ? 3 : 2
                  return (
                    <div className="mt-1 flex flex-wrap items-center gap-2.5">
                      <span className="text-2xl font-bold tracking-tight mono text-[var(--ink)]">
                        {fmtNumber(showPrice,digits)}
                      </span>
                      <span
                        className={`inline-flex items-center gap-0.5 rounded-full px-2 py-0.5 text-xs font-semibold mono ${
                          showChg > 0
                            ? 'bg-[color-mix(in_srgb,var(--cn-up)_14%,transparent)] up'
                            : showChg < 0
                              ? 'bg-[color-mix(in_srgb,var(--cn-down)_14%,transparent)] down'
                              : 'bg-[var(--panel-2)] text-[var(--ink-2)]'
                        }`}
                      >
                        {showChg > 0 ? (
                          <ArrowUpRight className="h-3.5 w-3.5" />
                        ) : showChg < 0 ? (
                          <ArrowDownRight className="h-3.5 w-3.5" />
                        ) : null}
                        {signedPct(showChg, 2)}
                      </span>
                      <span className="text-xs text-[var(--ink-3)] mono">{showTime}</span>
                      {liveQuote && liveQuote.amount > 0 && (
                        <span className="text-xs text-[var(--ink-2)] mono">
                          额 {fmtNumber(liveQuote.amount / 1e8,2)} 亿
                        </span>
                      )}
                      {liveQuote && (liveQuote.bids?.length || liveQuote.asks?.length) ? (
                        <button
                          type="button"
                          className="text-xs text-[var(--accent)] hover:underline"
                          onClick={() => setShowOrderbook((v) => !v)}
                        >
                          {showOrderbook ? '收起五档' : '五档盘口'}
                        </button>
                      ) : null}
                      {stats?.y1 !== null && stats?.y1 !== undefined && (
                        <span className="text-xs text-[var(--ink-2)]">
                          近一年{' '}
                          <strong className={`mono ${stats.y1 > 0 ? 'up' : stats.y1 < 0 ? 'down' : ''}`}>
                            {signedPct(stats.y1)}
                          </strong>
                        </span>
                      )}
                    </div>
                  )
                })()}
              </div>

              {stats && (
                <div className="hidden border-l border-[var(--line)] pl-4 xl:block">
                  <div className="flex items-center justify-between gap-6 text-[11px] text-[var(--ink-3)]">
                    <span>52 周低 {fmtNumber(stats.lo,2)}</span>
                    <span>52 周高 {fmtNumber(stats.hi,2)}</span>
                  </div>
                  <div className="relative mt-1.5 h-1.5 w-44 rounded-full bg-[var(--bg-subtle)]">
                    <div
                      className="absolute top-1/2 h-3 w-3 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-[var(--panel)] bg-[var(--accent)]"
                      style={{ left: `${Math.min(100, Math.max(0, rangePos))}%` }}
                    />
                  </div>
                </div>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {(data.kind === 'stock' || data.kind === 'fund') && (
                <>
                  <SetAlertButton target={{ kind: data.kind, code: data.code, name: data.name ?? '' }} />
                  <button
                    type="button"
                    className="btn btn-ghost h-8 px-2.5 text-xs"
                    disabled={refreshing}
                    onClick={refreshLive}
                    title="从行情源实时补齐最新日线"
                  >
                    <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />
                    {refreshing ? '刷新中…' : '刷新行情'}
                  </button>
                  <button type="button" className="btn btn-ghost h-8 px-2.5 text-xs" onClick={toggleWatch} disabled={isWatched === null || watchBusy}
                    aria-pressed={isWatched === true} title={isWatched ? '已在自选中，点击移出自选' : '加入自选股'}>
                    <Star className={`h-3.5 w-3.5 text-[var(--warn)] ${isWatched ? 'fill-[var(--warn)]' : ''}`} />
                    {isWatched ? '已自选' : '加自选'}
                  </button>
                  <a
                    href={`#/sim?code=${encodeURIComponent(data.code)}&name=${encodeURIComponent(data.name || '')}`}
                    className="btn h-8 px-2.5 text-xs"
                    title="带入此标的到 A 股模拟盘下单"
                  >
                    <Wallet className="h-3.5 w-3.5" />
                    模拟下单
                  </a>
                </>
              )}
              <button
                type="button"
                className="btn btn-ghost h-8 px-2.5 text-xs"
                onClick={() => notesRef.current?.scrollIntoView({ behavior: 'smooth' })}
              >
                <NotebookPen className="h-3.5 w-3.5" />
                记笔记
              </button>
              <div className="seg" title="图表引擎（保存在本浏览器）">
                {RENDERERS.map((r) => (
                  <button key={r.id} className={r.id === renderer.id ? 'on' : ''} onClick={() => setRenderer(r.id)}>
                    {r.label}
                  </button>
                ))}
              </div>
              {interval === '1d' && data.kind !== 'index' && (
                <div className="seg">
                  {data.kind === 'ofund' ? (
                    <>
                      <button className={mode !== 'none' ? 'on' : ''} onClick={() => setMode('qfq')}>
                        累计净值
                      </button>
                      <button className={mode === 'none' ? 'on' : ''} onClick={() => setMode('none')}>
                        单位净值
                      </button>
                    </>
                  ) : (
                    <>
                      <button className={mode === 'qfq' ? 'on' : ''} onClick={() => setMode('qfq')}>
                        前复权
                      </button>
                      <button className={mode === 'hfq' ? 'on' : ''} onClick={() => setMode('hfq')}>
                        后复权
                      </button>
                      <button className={mode === 'none' ? 'on' : ''} onClick={() => setMode('none')}>
                        不复权
                      </button>
                    </>
                  )}
                </div>
              )}
            </div>
          </div>

          {/* 周期切换栏 + 可展开盘中五档盘口 */}
          {(data.kind === 'stock' || data.kind === 'fund') && (
            <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--line)] bg-[var(--bg-subtle)]/40 px-5 py-2">
              <div className="flex flex-wrap items-center gap-2">
                <div className="seg">
                  {QUOTE_INTERVALS.map((iv) => (
                    <button key={iv.id} className={iv.id === interval ? 'on' : ''} onClick={() => { setInterval_(iv.id); writeQuoteInterval(iv.id) }}>
                      {iv.label}
                    </button>
                  ))}
                </div>
                <TechnicalControls settings={technical} onChange={setTechnical} relative={interval === '1d'} />
                {comparisonFrom && benchmarkError && <span className="muted text-xs" role="status">{benchmarkError}</span>}
                {interval !== '1d' && (
                  <span className="text-[11px] text-[var(--ink-3)]">
                    向左拖动自动加载更早分钟线{liveQuote?.trading ? ' · 盘中随报价更新' : ''}
                  </span>
                )}
              </div>
              {liveQuote && (
                <div className="flex flex-wrap items-center gap-3 text-xs mono text-[var(--ink-2)]">
                  <span>今开 {fmtNumber(liveQuote.open,data.kind === 'fund' ? 3 : 2)}</span>
                  <span>昨收 {fmtNumber(liveQuote.preClose,data.kind === 'fund' ? 3 : 2)}</span>
                  <span className="up">最高 {fmtNumber(liveQuote.high,data.kind === 'fund' ? 3 : 2)}</span>
                  <span className="down">最低 {fmtNumber(liveQuote.low,data.kind === 'fund' ? 3 : 2)}</span>
                </div>
              )}
            </div>
          )}

          {data.kind === 'index' && <div className="flex flex-wrap items-center gap-2 border-b border-[var(--line)] px-5 py-2">
            <TechnicalControls settings={technical} onChange={setTechnical} relative={data.code !== '000300'} />
            {comparisonFrom && benchmarkError && <span className="muted text-xs" role="status">{benchmarkError}</span>}
          </div>}
          {tradeFocus && <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-[var(--line)] bg-[var(--accent-soft)]/25 px-5 py-2 text-xs">
            <strong className="text-[var(--accent)]">策略交易区间</strong>
            <span className="mono">{tradeFocus.from} 至 {tradeFocus.to}</span>
            <span className="muted">{tradeFocus.open ? '回测期末仍持有' : '首次买入至清仓'}</span>
            {(!data.dates.includes(tradeFocus.from) || !data.dates.includes(tradeFocus.to)) && <span className="muted">本地日线未覆盖完整区间</span>}
          </div>}

          {showOrderbook && liveQuote && (liveQuote.bids?.length || liveQuote.asks?.length) && (
            <div className="grid grid-cols-1 gap-3 border-b border-[var(--line)] bg-[var(--bg-subtle)]/60 px-5 py-2.5 text-xs mono sm:grid-cols-2">
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
                <span className="font-sans font-medium text-[var(--ink-2)]">买盘</span>
                {(liveQuote.bids ?? []).map((lv, i) => (
                  <span key={i} className="up">
                    买{i + 1} {fmtNumber(lv.price,data.kind === 'fund' ? 3 : 2)}{' '}
                    <span className="text-[var(--ink-3)]">({lv.vol}手)</span>
                  </span>
                ))}
              </div>
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
                <span className="font-sans font-medium text-[var(--ink-2)]">卖盘</span>
                {(liveQuote.asks ?? []).map((lv, i) => (
                  <span key={i} className="down">
                    卖{i + 1} {fmtNumber(lv.price,data.kind === 'fund' ? 3 : 2)}{' '}
                    <span className="text-[var(--ink-3)]">({lv.vol}手)</span>
                  </span>
                ))}
              </div>
            </div>
          )}

          <div className="p-2">
            {intradayLoading ? (
              <div className="empty" style={{ height: 540 }}>正在加载实时分钟 K 线…</div>
            ) : kline ? (
              <Suspense fallback={<div className="empty" style={{ height: hasK || interval !== '1d' ? 540 : 480 }}>加载图表…</div>}>
                <renderer.Component
                  palette="cn"
                  data={kline}
                  height={narrow ? 352 : hasK || interval !== '1d' ? 540 : 480}
                  seriesKey={`${data.kind}:${data.code}:${interval}:${tradeFocus ? `${tradeFocus.from}:${tradeFocus.to}` : ''}`}
                  onReachLeft={data.kind === 'stock' || data.kind === 'fund' ? loadOlder : undefined}
                  loadingMore={loadingMore}
                  onVisibleRange={valLink.onVisibleRange}
                  onCrosshairDate={valLink.onCrosshairDate}
                />
              </Suspense>
            ) : (
              <div className="empty">本地没有这只证券的数据。</div>
            )}
          </div>

          {data.kind === 'stock' && !hasK && n > 0 && (
            <p className="disclaimer border-t border-[var(--line)] px-5 py-3">
              没有扩展数据（K 线、成交量、估值）：可在「数据同步」页回填扩展字段，或运行 <code className="mono">mt ext-backfill</code>。
            </p>
          )}
        </section>
      )}

      </div>

      {data && fills.length > 0 && (
        <section className="panel overflow-hidden">
          <div className="panel-head border-b border-[var(--line)]">
            <strong>模拟盘成交复盘（{fills.length} 笔）</strong>
            <span className="muted text-xs">已直接标注在上方 K 线图上（红买 ▲ / 绿卖 ▼）</span>
            <a href="#/sim" className="btn btn-ghost ml-auto text-xs">
              前往模拟盘 →
            </a>
          </div>
          <div className="table-scroll">
            <table className="table static">
              <thead>
                <tr>
                  <th>成交日</th>
                  <th>账户</th>
                  <th>方向</th>
                  <th className="num">成交价</th>
                  <th className="num">数量</th>
                  <th className="num">金额</th>
                  <th>备注</th>
                </tr>
              </thead>
              <tbody>
                {fills.map((fl) => (
                  <tr key={fl.id}>
                    <td className="mono small nowrap">{fl.fillDate}</td>
                    <td className="small nowrap">{fl.accountName}</td>
                    <td>
                      <span className={`tag ${fl.side === 'buy' ? 'tag-up' : 'tag-down'}`}>{fl.side === 'buy' ? '买入' : '卖出'}</span>
                    </td>
                    <td className="num mono small">{fmtNumber(fl.fillPrice,3)}</td>
                    <td className="num mono small">{fl.qty.toLocaleString('zh-CN')}</td>
                    <td className="num mono small">{fl.amount.toLocaleString('zh-CN', { maximumFractionDigits: 0 })}</td>
                    <td className="muted small">{fl.note || '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {valuation && (
        <section className="panel overflow-hidden">
          <div className="panel-head flex-wrap border-b border-[var(--line)]">
            <strong className="text-sm font-semibold">历史估值通道与分位带</strong>
            <div className="seg">
              <button className={valWin === '3y' ? 'on' : ''} onClick={() => setValWin('3y')}>
                近 3 年
              </button>
              <button className={valWin === '5y' ? 'on' : ''} onClick={() => setValWin('5y')}>
                近 5 年
              </button>
              <button className={valWin === 'all' ? 'on' : ''} onClick={() => setValWin('all')}>
                全历史
              </button>
            </div>
            <span className="muted text-xs">分位按{valWin === '3y' ? '近 3 年' : valWin === '5y' ? '近 5 年' : '全历史'}计算，与可见区间无关</span>
            <label className="flex cursor-pointer items-center gap-1.5 text-xs text-[var(--ink-2)]" title="开启后估值图缩放与十字光标跟随上方日线 K 线；分时/分钟线不联动">
              <input type="checkbox" className="h-3.5 w-3.5 accent-[var(--accent)]" checked={followKline} onChange={toggleFollowKline} />
              跟随 K 线
            </label>
            <div className="seg ml-auto">
              {valuation.pe && (
                <button className={valuation.effectiveTab === 'pe' ? 'on' : ''} onClick={() => setValTab('pe')}>
                  PE 分位通道
                </button>
              )}
              {valuation.pb && (
                <button className={valuation.effectiveTab === 'pb' ? 'on' : ''} onClick={() => setValTab('pb')}>
                  PB 分位通道
                </button>
              )}
              {valuation.pe && valuation.pb && (
                <button className={valuation.effectiveTab === 'both' ? 'on' : ''} onClick={() => setValTab('both')}>
                  PE / PB 双轴
                </button>
              )}
            </div>
          </div>

          {/* 3 列傻瓜化估值水位摘要卡片 */}
          <div className="grid grid-cols-1 gap-3 border-b border-[var(--line)] bg-[var(--bg-subtle)]/50 p-4 sm:grid-cols-3">
            <div className="rounded-xl border border-[var(--line)] bg-[var(--panel)] p-3">
              <div className="flex items-center justify-between text-xs text-[var(--ink-2)]">
                <span>市盈率 PE(TTM)</span>
                {valuation.pe ? (
                  <span className={`tag ${valuation.pe.pct <= 25 ? 'tag-cold' : valuation.pe.pct >= 75 ? 'tag-hot' : 'tag-muted'}`}>
                    {valuation.pe.pct <= 25 ? '低估机会区' : valuation.pe.pct >= 75 ? '高估警戒区' : '合理区间'} · {fmtNumber(valuation.pe.pct,0)}% 分位
                  </span>
                ) : (
                  <span className="tag tag-muted">亏损或无 PE</span>
                )}
              </div>
              <div className="mt-1.5 text-xl font-bold mono text-[var(--ink)]">
                {valuation.pe ? fmtNumber(valuation.pe.last,2) : '—'}
              </div>
              {valuation.pe && (
                <div className="mt-1 text-[11px] mono text-[var(--ink-3)]">
                  机会线 {fmtNumber(valuation.pe.p20,1)} · 中位 {fmtNumber(valuation.pe.p50,1)} · 警戒线 {fmtNumber(valuation.pe.p80,1)}
                </div>
              )}
            </div>

            <div className="rounded-xl border border-[var(--line)] bg-[var(--panel)] p-3">
              <div className="flex items-center justify-between text-xs text-[var(--ink-2)]">
                <span>市净率 PB</span>
                {valuation.pb && (
                  <span className={`tag ${valuation.pb.pct <= 25 ? 'tag-cold' : valuation.pb.pct >= 75 ? 'tag-hot' : 'tag-muted'}`}>
                    {valuation.pb.pct <= 25 ? '低估机会区' : valuation.pb.pct >= 75 ? '高估警戒区' : '合理区间'} · {fmtNumber(valuation.pb.pct,0)}% 分位
                  </span>
                )}
              </div>
              <div className="mt-1.5 text-xl font-bold mono text-[var(--ink)]">
                {valuation.pb ? fmtNumber(valuation.pb.last,2) : '—'}
              </div>
              {valuation.pb && (
                <div className="mt-1 text-[11px] mono text-[var(--ink-3)]">
                  机会线 {fmtNumber(valuation.pb.p20,2)} · 中位 {fmtNumber(valuation.pb.p50,2)} · 警戒线 {fmtNumber(valuation.pb.p80,2)}
                </div>
              )}
            </div>

            <div className="rounded-xl border border-[var(--line)] bg-[var(--panel)] p-3">
              <div className="flex items-center justify-between text-xs text-[var(--ink-2)]">
                <span>最新总市值与样本区间</span>
                <span className="tag tag-muted mono">{valuation.from} 起</span>
              </div>
              <div className="mt-1.5 text-xl font-bold mono text-[var(--ink)]">
                {valuation.lastMv != null ? `${fmtNumber(valuation.lastMv,1)} 亿` : '—'}
              </div>
              <div className="mt-1 text-[11px] text-[var(--ink-3)]">
                蓝色阴影 ≤20% 历史低估带，红色阴影 ≥80% 历史高估带
              </div>
            </div>
          </div>

          <div className="p-3">
            <EChart option={valuation.option} height={330} onReady={valLink.onChartReady} />
          </div>
        </section>
      )}

      {data && (
        <div ref={notesRef}>
          <NotesBox target={`${data.kind}:${data.code}`} label={secLabel(data.code, data.name)} />
        </div>
      )}

      {!data && !error && (
        <div className="panel flex flex-col items-center justify-center gap-3 py-20 text-center">
          <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-[var(--panel-2)] text-[var(--ink-3)]">
            <CandlestickChart className="h-6 w-6" />
          </span>
          {target || isBareQuoteHash() ? <div className="text-sm font-medium text-[var(--ink)]" role="status">{target ? `正在加载 ${target.code} 行情…` : '正在读取默认看盘标的…'}</div> : <>
            <div className="text-sm font-medium text-[var(--ink)]">选择证券查看走势</div>
            <p className="m-0 max-w-md text-xs text-[var(--ink-2)]">
            在右上角输入 6 位代码或简称，也可以随时按 <kbd className="mono rounded border border-[var(--line)] px-1.5 py-0.5">Ctrl K</kbd> 全局搜索直达。
            </p>
          </>}
        </div>
      )}
    </div>
  )
}
