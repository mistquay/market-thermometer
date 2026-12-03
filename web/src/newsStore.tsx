import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, type NewsItem } from './api'
import { matchesNewsFilter, mergeNewsItems, needsServerRefill, newsCursor, newsLLMLabel, olderCursor, planIngest, planRefillStep, refillProgress, summaryRequestCursor } from './newsLogic.mjs'

export type NewsFilter = { market: string; important: boolean; watched: boolean; kind: 'flash' | 'announcement' }
export type NewsSummary = { topic: string; count: number; important: boolean; minFirstSeen: number }

const defaultFilter: NewsFilter = { market: '', important: false, watched: false, kind: 'flash' }
const filterKey = 'mt-news-filter'

export function readNewsFilter(): NewsFilter {
  try {
    const raw = localStorage.getItem(filterKey)
    if (!raw) return defaultFilter
    const parsed = JSON.parse(raw) as Partial<NewsFilter>
    return { market: typeof parsed.market === 'string' ? parsed.market : '', important: parsed.important === true, watched: parsed.watched === true, kind: parsed.kind === 'announcement' ? 'announcement' : 'flash' }
  } catch { return defaultFilter }
}

export function writeNewsFilter(filter: NewsFilter) { try { localStorage.setItem(filterKey, JSON.stringify(filter)) } catch { /* storage may be unavailable */ } }

export function newsRequestOptions(filter: NewsFilter) {
  return { limit: 50, market: filter.market || undefined, minImportance: filter.important ? 2 : undefined, watched: filter.watched || undefined, kind: filter.kind, collapse: 'cluster' as const }
}

type NewsState = { items: NewsItem[]; unread: number; filter: NewsFilter; critical: NewsItem | null; setFilter: (next: NewsFilter) => void; markRead: () => void; dismissCritical: () => void; loadMore: () => void; hasMore: boolean; loadingMore: boolean; openDrawer: () => void }
const NewsContext = createContext<NewsState | null>(null)

export function NewsProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<NewsItem[]>([])
  const [unread, setUnread] = useState(0)
  const [filter, setFilterState] = useState(readNewsFilter)
  const [critical, setCritical] = useState<NewsItem | null>(null)
  const [hasMore, setHasMore] = useState(true)
  const [loadingMore, setLoadingMore] = useState(false)
  const filterRef = useRef(filter)
  const generationRef = useRef(0)
  const firstSeenRef = useRef(0)
  const itemsRef = useRef<NewsItem[]>([])
  const seenRef = useRef(new Set<string>())
  const readyRef = useRef(false)
  const ingest = useCallback((incoming: NewsItem[], countUnread: boolean) => {
    if (incoming.length === 0) return
    const { fresh, critical } = planIngest(incoming, seenRef.current, { countUnread })
    for (const item of incoming) seenRef.current.add(item.id)
    const merged = mergeNewsItems(itemsRef.current, incoming).items
    itemsRef.current = merged
    setItems(merged)
    if (countUnread && fresh.length > 0) setUnread(value => value + fresh.length)
    if (critical) setCritical(critical)
    firstSeenRef.current = Math.max(firstSeenRef.current, ...incoming.map(item => item.firstSeen || item.ts))
  }, [])
  const loadPage = useCallback(async (reset: boolean, before?: { ts: number; id: string }) => {
    const generation = generationRef.current
    setLoadingMore(!reset)
    try {
      const options = newsRequestOptions(filterRef.current)
      const data = await api.news(before ? { ...options, before: `${before.ts},${before.id}` } : options)
      if (generation !== generationRef.current) return
      const merged = reset ? mergeNewsItems([], data).items : mergeNewsItems(itemsRef.current, data).items
      itemsRef.current = merged
      setItems(merged)
      for (const item of data) seenRef.current.add(item.id)
      if (reset) readyRef.current = true
      if (data.length) firstSeenRef.current = Math.max(firstSeenRef.current, ...data.map(item => item.firstSeen || item.ts))
      setHasMore(data.length >= 50)
    } catch { if (reset) { itemsRef.current = []; setItems([]) } } finally { if (generation === generationRef.current) setLoadingMore(false) }
  }, [])
  useEffect(() => {
    filterRef.current = filter
    writeNewsFilter(filter)
    generationRef.current += 1
    itemsRef.current = []
    setItems([])
    setHasMore(true)
    void loadPage(true)
  }, [filter, loadPage])
  useEffect(() => {
    let stopped = false
    let stream: EventSource | null = null
    let reconnectTimer = 0
    let reconnectDelay = 1000
    let refilling = false
    let refillPending = false
    const refill = async (after?: string) => {
      if (refilling) { refillPending = true; return }
      refilling = true
      const generation = generationRef.current
      try {
        let cursor = after
        let pages = 0
        while (!stopped) {
          try {
            const data = await api.news({ ...newsRequestOptions(filterRef.current), after: cursor, since: cursor ? undefined : firstSeenRef.current || undefined })
            const step = planRefillStep({ stopped, generation, currentGeneration: generationRef.current, count: data.length })
            if (step === 'discard') return
            const freshCount = data.filter(item => !seenRef.current.has(item.id)).length
            ingest(data, readyRef.current)
            if (step === 'done') return
            pages += 1
            const next = newsCursor(data)
            const nextCursor = next ? `${next.firstSeen},${next.id}` : ''
            if (refillProgress({ prevCursor: cursor ?? '', nextCursor, freshCount, pages }) === 'stop') return
            cursor = nextCursor
          } catch { return }
        }
      } finally {
        refilling = false
        if (refillPending && !stopped && generation === generationRef.current) { refillPending = false; void refill(firstSeenRef.current > 0 ? `${firstSeenRef.current},` : undefined) }
      }
    }
    const connect = () => {
      if (stopped) return
      stream = new EventSource('/api/stream?topics=news')
      stream.onopen = () => { reconnectDelay = 1000; void refill(firstSeenRef.current > 0 ? `${firstSeenRef.current},` : undefined) }
      stream.addEventListener('news', event => {
        try {
          const item = JSON.parse((event as MessageEvent).data) as NewsItem
          firstSeenRef.current = Math.max(firstSeenRef.current, item.firstSeen || item.ts)
          if (needsServerRefill(item, filterRef.current)) { void refill(summaryRequestCursor({ minFirstSeen: item.firstSeen || item.ts })); return }
          if (!matchesNewsFilter(item, filterRef.current)) return
          ingest([item], readyRef.current)
        } catch { /* malformed events are ignored */ }
      })
      stream.addEventListener('news_summary', event => { try { void refill(summaryRequestCursor(JSON.parse((event as MessageEvent).data) as NewsSummary)) } catch { /* ignore malformed summary */ } })
      stream.onerror = () => { stream?.close(); stream = null; if (stopped) return; reconnectTimer = window.setTimeout(connect, reconnectDelay); reconnectDelay = Math.min(reconnectDelay * 2, 30000) }
    }
    connect()
    return () => { stopped = true; stream?.close(); window.clearTimeout(reconnectTimer) }
  }, [ingest])
  const loadMore = useCallback(() => { const cursor = olderCursor(items); if (!loadingMore && hasMore && cursor) void loadPage(false, cursor) }, [loadingMore, hasMore, items, loadPage])
  const value = useMemo<NewsState>(() => ({ items, unread, filter, critical, setFilter: setFilterState, markRead: () => setUnread(0), dismissCritical: () => setCritical(null), loadMore, hasMore, loadingMore, openDrawer: () => window.dispatchEvent(new CustomEvent('mt-open-news')) }), [items, unread, filter, critical, loadMore, hasMore, loadingMore])
  return <NewsContext.Provider value={value}>{children}</NewsContext.Provider>
}

export function useNews() { const value = useContext(NewsContext); if (!value) throw new Error('useNews must be used inside NewsProvider'); return value }

const sourceNames: Record<string, string> = { eastmoney_101: '东方财富', eastmoney_102: '东方财富', eastmoney_notice: '东方财富公告', sina_724: '新浪', wallstreetcn: '华尔街见闻', ths_724: '同花顺', jin10: '金十', okx_announce: 'OKX 公告', coindesk_rss: 'CoinDesk', cointelegraph_rss: 'Cointelegraph' }
function sourceLabel(source: string) { return sourceNames[source] ?? source }
function safeExternalURL(value: string) { return /^https?:\/\//i.test(value) ? value : '' }
function codeKind(code: string) { return /^(15|16|50|51|56|58)/.test(code) ? 'fund' : 'stock' }

function NewsFilters() {
  const { filter, setFilter } = useNews()
  const update = (patch: Partial<NewsFilter>) => setFilter({ ...filter, ...patch })
  return <div className="flex flex-wrap gap-2 text-xs"><select className="input h-7" value={filter.market} onChange={event => update({ market: event.target.value })}><option value="">全部市场</option><option value="cn">A 股</option><option value="global">全球</option><option value="crypto">加密</option></select><select className="input h-7" value={filter.kind} onChange={event => update({ kind: event.target.value === 'announcement' ? 'announcement' : 'flash' })}><option value="flash">快讯</option><option value="announcement">公告</option></select><label className="flex items-center gap-1"><input type="checkbox" checked={filter.important} onChange={event => update({ important: event.target.checked })} />只看重要</label><label className="flex items-center gap-1"><input type="checkbox" checked={filter.watched} onChange={event => update({ watched: event.target.checked })} />只看自选持仓</label></div>
}

function NewsItemView({ item, compact }: { item: NewsItem; compact?: boolean }) {
  const [expanded, setExpanded] = useState(false)
  const url = safeExternalURL(item.url)
  const sources = item.sources.length > 1 ? item.sources : [item.source]
  return <article className={`border-b border-[var(--line)] pb-2 ${item.importance >= 2 ? 'text-[var(--bad)]' : ''}`} title={compact ? (item.content || item.title) : item.tags.join('、')}><div className="flex items-start gap-2 text-xs"><time className="mono shrink-0 text-[var(--ink-3)]">{new Date(item.ts).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })}</time>{item.importance === 3 && <span className="tag tag-bad">突发</span>}{item.importance === 2 && <span className="tag tag-warn">重要</span>}<button type="button" className={`min-w-0 flex-1 text-left ${compact ? 'truncate' : ''}`} onClick={() => setExpanded(value => !value)}>{item.title}</button></div>{!compact && expanded && <div className="mt-1 whitespace-pre-wrap text-xs text-[var(--ink-2)]">{item.content || '暂无正文'}</div>}{!compact && <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-[var(--ink-3)]"><span>{sources.length > 1 ? `${sources.length} 个来源` : sourceLabel(sources[0])}</span>{sources.length > 1 && expanded && <span>{sources.map(sourceLabel).join('、')}</span>}{newsLLMLabel(item) && <span className={`tag ${item.llmSentiment === '利好' ? 'tag-bad' : 'tag-ok'}`} title={typeof item.llmConfidence === 'number' ? `模型置信度 ${item.llmConfidence}` : undefined}>{newsLLMLabel(item)}</span>}{item.codes.map(code => <a key={code} href={`#/quote?kind=${codeKind(code)}&code=${code}`} className="mono text-[var(--accent)]">{code}</a>)}{url && <a className="text-[var(--accent)]" href={url} target="_blank" rel="noopener noreferrer">查看来源</a>}</div>}</article>
}

export function NewsList({ limit, compact = false }: { limit?: number; compact?: boolean }) {
  const { items, loadMore, hasMore, loadingMore, openDrawer } = useNews()
  const visible = limit ? items.slice(0, limit) : items
  return <div className="space-y-2">{!compact && <NewsFilters />}{visible.length === 0 ? <div className="muted py-6 text-center">暂无符合条件的新闻</div> : <div className={compact ? 'max-h-56 overflow-y-auto' : ''}>{visible.map(item => <NewsItemView item={item} compact={compact} key={item.id} />)}</div>}{compact ? <button type="button" className="btn btn-ghost text-xs" onClick={openDrawer}>查看全部</button> : <div className="pt-1">{hasMore && <button type="button" className="btn btn-ghost text-xs" disabled={loadingMore} onClick={loadMore}>{loadingMore ? '加载中…' : '加载更多'}</button>}</div>}</div>
}

export function CriticalNewsBanner() { const { critical, dismissCritical } = useNews(); if (!critical) return null; return <div className="notice mb-3 flex items-center justify-between gap-2 text-xs" role="status"><span><strong>突发</strong> {critical.title}</span><button type="button" className="btn btn-ghost h-6 px-2 text-xs" onClick={dismissCritical}>关闭</button></div> }
