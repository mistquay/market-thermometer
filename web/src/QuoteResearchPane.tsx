import { fmtNumber } from './fmt'
import { useEffect, useState, type Dispatch, type SetStateAction } from 'react'
import { api, type LiveQuote, type NewsItem, type SecuritySeries } from './api'
import { NotesBox } from './NotesBox'

export default function QuoteResearchPane({ data, liveQuote, recentAlertLogs, rightSections, setRightSections, mobilePane, setMobilePane }: { data: SecuritySeries | null; liveQuote: LiveQuote | null; recentAlertLogs: { id: number; triggeredAt: number; message: string }[]; rightSections: { orderbook: boolean; alerts: boolean; notes: boolean }; setRightSections: Dispatch<SetStateAction<{ orderbook: boolean; alerts: boolean; notes: boolean }>>; mobilePane: 'left' | 'right' | null; setMobilePane: (next: 'left' | 'right' | null) => void }) {
  const [news, setNews] = useState<NewsItem[]>([])
  useEffect(() => { if (!data || (data.kind !== 'stock' && data.kind !== 'fund')) { setNews([]); return }; api.securityNews(data.kind, data.code).then(setNews).catch(() => setNews([])) }, [data?.kind, data?.code])
  return (
        <aside className={`quote-workspace-pane quote-workspace-actions ${mobilePane === 'right' ? 'mobile-open' : ''}`} aria-label="盘口与研究工具">
          <div className="quote-workspace-title">盘口与研究</div>
          <details open={rightSections.orderbook} onToggle={(event) => { const open = event.currentTarget.open; setRightSections((current) => ({ ...current, orderbook: open })) }}>
            <summary className="cursor-pointer text-xs font-semibold">五档盘口</summary>
            {liveQuote && (liveQuote.bids?.length || liveQuote.asks?.length) ? <div className="mt-2 grid gap-1 text-[11px] mono">
              {(liveQuote.asks ?? []).slice(0, 5).reverse().map((level, index) => <div className="down" key={`ask-${index}`}>卖{5 - index} {fmtNumber(level.price, data?.kind === 'fund' ? 3 : 2)} <span className="text-[var(--ink-3)]">{level.vol}</span></div>)}
              {(liveQuote.bids ?? []).slice(0, 5).map((level, index) => <div className="up" key={`bid-${index}`}>买{index + 1} {fmtNumber(level.price, data?.kind === 'fund' ? 3 : 2)} <span className="text-[var(--ink-3)]">{level.vol}</span></div>)}
            </div> : <div className="muted mt-2 text-xs">暂无盘口数据</div>}
          </details>
          <details open={rightSections.alerts} onToggle={(event) => { const open = event.currentTarget.open; setRightSections((current) => ({ ...current, alerts: open })) }}>
            <summary className="cursor-pointer text-xs font-semibold">最近价格告警</summary>
            <div className="mt-2 grid gap-1.5 text-[11px]">{recentAlertLogs.length ? recentAlertLogs.map((entry) => <div key={entry.id}><span className="mono">{new Date(entry.triggeredAt).toLocaleString('zh-CN')}</span><div className="text-[var(--ink-2)]">{entry.message}</div></div>) : <div className="muted">暂无触发记录</div>}</div>
          </details>
          <details open={rightSections.notes} onToggle={(event) => { const open = event.currentTarget.open; setRightSections((current) => ({ ...current, notes: open })) }}>
            <summary className="cursor-pointer text-xs font-semibold">该标的研究笔记</summary>
            <div className="mt-2"><NotesBox target={data ? `${data.kind}:${data.code}` : ''} label={data ? `${data.code} ${data.name}` : '当前标的'} /></div>
          </details>
          <details open={news.length > 0}>
            <summary className="cursor-pointer text-xs font-semibold">新闻 / 公告</summary>
            <div className="mt-2 grid gap-1.5 text-[11px]">{news.slice(0, 20).map(item => <div key={item.id} className={item.importance >= 2 ? 'text-[var(--bad)]' : ''}><span className="mono text-[var(--ink-3)]">{new Date(item.ts).toLocaleDateString('zh-CN')}</span> {item.title}</div>)}{news.length === 0 && <div className="muted">暂无关联新闻</div>}</div>
          </details>
          <button type="button" className="quote-mobile-close" onClick={() => setMobilePane(null)}>关闭</button>
        </aside>
  )
}
