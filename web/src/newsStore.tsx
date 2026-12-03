import { createContext, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, type NewsItem } from './api'

type NewsState = { items: NewsItem[]; unread: number; markRead: () => void }
const NewsContext = createContext<NewsState | null>(null)
const key = 'mt-news-filter'

export function NewsProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<NewsItem[]>([])
  const [unread, setUnread] = useState(0)
  const latest = useRef(0)
  useEffect(() => {
    let stopped = false
    const merge = (incoming: NewsItem[]) => setItems(current => {
      const byID = new Map(current.map(item => [item.id, item]))
      incoming.forEach(item => byID.set(item.id, item))
      const next = [...byID.values()].sort((a, b) => b.ts - a.ts || b.id.localeCompare(a.id)).slice(0, 300)
      latest.current = Math.max(latest.current, ...incoming.map(item => item.firstSeen || item.ts), 0)
      return next
    })
    api.news({ limit: 50 }).then(data => { if (!stopped) merge(data) }).catch(() => {})
    const stream = new EventSource('/api/stream?topics=news')
    stream.addEventListener('news', (event) => { try { const item = JSON.parse((event as MessageEvent).data) as NewsItem; merge([item]); setUnread(value => value + 1) } catch { /* ignore malformed event */ } })
    let reconnect = 0
    stream.onerror = () => { stream.close(); if (stopped) return; window.setTimeout(() => { api.news({ since: latest.current }).then(data => { if (!stopped) merge(data) }).catch(() => {}) }, 1000) }
    return () => { stopped = true; stream.close(); window.clearTimeout(reconnect) }
  }, [])
  const value = useMemo(() => ({ items, unread, markRead: () => setUnread(0) }), [items, unread])
  return <NewsContext.Provider value={value}>{children}</NewsContext.Provider>
}

export function useNews() { const value = useContext(NewsContext); if (!value) throw new Error('useNews must be used inside NewsProvider'); return value }

export function NewsList({ limit = 30, items }: { limit?: number; items?: NewsItem[] }) {
  const { items: all } = useNews(); const [market, setMarket] = useState(() => { try { return localStorage.getItem(key) ?? '' } catch { return '' } }); const [important, setImportant] = useState(false)
  const visible = (items ?? all).filter(item => (!market || item.market === market) && (!important || item.importance >= 2)).slice(0, limit)
  const setFilter = (value: string) => { setMarket(value); try { localStorage.setItem(key, value) } catch { /* ignore */ } }
  return <div className="space-y-2"><div className="flex flex-wrap gap-2 text-xs"><select className="input h-7" value={market} onChange={event => setFilter(event.target.value)}><option value="">全部市场</option><option value="cn">A 股</option><option value="global">全球</option><option value="crypto">加密</option></select><label className="flex items-center gap-1"><input type="checkbox" checked={important} onChange={event => setImportant(event.target.checked)} />只看重要</label></div>{visible.map(item => <article key={item.id} className={`border-b border-[var(--line)] pb-2 ${item.importance >= 2 ? 'text-[var(--bad)]' : ''}`} title={item.tags.join('、')}><div className="flex items-start gap-2 text-xs"><time className="mono text-[var(--ink-3)]">{new Date(item.ts).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })}</time>{item.importance === 3 && <span className="tag tag-bad">突发</span>}{item.importance === 2 && <span className="tag tag-warn">重要</span>}<span className="flex-1">{item.title}</span></div>{item.codes.length > 0 && <div className="mt-1 flex gap-1">{item.codes.map(code => <a key={code} href={`#/quote?kind=stock&code=${code}`} className="mono text-xs text-[var(--accent)]">{code}</a>)}</div>}{item.url && <a className="text-xs text-[var(--accent)]" href={item.url} target="_blank" rel="noopener noreferrer">查看来源</a>}</article>)}</div>
}
