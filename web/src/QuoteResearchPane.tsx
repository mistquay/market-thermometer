import { fmtNumber } from './fmt'
import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from 'react'
import { api, type LiveQuote, type NewsItem, type SecuritySeries, type TdxCapitalFlow } from './api'
import { NotesBox } from './NotesBox'
import QuoteResearchExt from './QuoteResearchExt'
import { useLatest } from './hooks/useLatest'
import { resolveHash } from './navigationModel'
import { beijingTimeLabel, flowAmount, flowSignClass } from './tdxView'
import { AIDiagnoseStockButton } from './ui/AIWorkflowButtons'

// V11：从资讯通知或资讯页点进来（#/watch/stock/600519?news=<id>）时，把那条资讯置顶并高亮。
function useFocusNews(): string {
  const read = () => new URLSearchParams(resolveHash(location.hash).query).get('news') ?? ''
  const [id, setId] = useState(read)
  useEffect(() => {
    const onHash = () => setId(new URLSearchParams(resolveHash(location.hash).query).get('news') ?? '')
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])
  return id
}
function isFocusedNews(item: NewsItem, focus: string): boolean {
  return focus !== '' && (item.id === focus || (item.clusterId !== '' && item.clusterId === focus))
}
function orderedNews(news: NewsItem[], focus: string): NewsItem[] {
  const index = news.findIndex(item => isFocusedNews(item, focus))
  return index <= 0 ? news : [news[index], ...news.slice(0, index), ...news.slice(index + 1)]
}

export default function QuoteResearchPane({ data, liveQuote, news, recentAlertLogs, rightSections, setRightSections, mobilePane, setMobilePane }: { data: SecuritySeries | null; liveQuote: LiveQuote | null; news: NewsItem[]; recentAlertLogs: { id: number; triggeredAt: number; message: string }[]; rightSections: { orderbook: boolean; alerts: boolean; notes: boolean }; setRightSections: Dispatch<SetStateAction<{ orderbook: boolean; alerts: boolean; notes: boolean }>>; mobilePane: 'left' | 'right' | null; setMobilePane: (next: 'left' | 'right' | null) => void }) {
  const focusNews = useFocusNews()
  const focusRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (focusNews && news.length) focusRef.current?.scrollIntoView({ block: 'nearest' }) }, [focusNews, news])
  return (
        <aside className={`quote-workspace-pane quote-workspace-actions ${mobilePane === 'right' ? 'mobile-open' : ''}`} aria-label="盘口与研究工具">
          <div className="quote-workspace-title">盘口与研究</div>
          {data && (data.kind === 'stock' || data.kind === 'fund') && <AIDiagnoseStockButton code={data.code} name={data.name} kind={data.kind} className="w-full justify-center text-xs" />}
          <details open={rightSections.orderbook} onToggle={(event) => { const open = event.currentTarget.open; setRightSections((current) => ({ ...current, orderbook: open })) }}>
            <summary className="cursor-pointer text-xs font-semibold">五档盘口</summary>
            {liveQuote && (liveQuote.bids?.length || liveQuote.asks?.length) ? <div className="mt-2 grid gap-1 text-[11px] mono">
              {(liveQuote.asks ?? []).slice(0, 5).reverse().map((level, index) => <div className="down" key={`ask-${index}`}>卖{5 - index} {fmtNumber(level.price, data?.kind === 'fund' ? 3 : 2)} <span className="text-[var(--ink-3)]">{level.vol}</span></div>)}
              {(liveQuote.bids ?? []).slice(0, 5).map((level, index) => <div className="up" key={`bid-${index}`}>买{index + 1} {fmtNumber(level.price, data?.kind === 'fund' ? 3 : 2)} <span className="text-[var(--ink-3)]">{level.vol}</span></div>)}
            </div> : <div className="muted mt-2 text-xs">暂无盘口数据</div>}
          </details>
          {data?.kind === 'stock' && <CapitalFlowPanel code={data.code} />}
          {data?.kind === 'stock' && <QuoteResearchExt code={data.code} />}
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
            <div className="mt-2 grid gap-1.5 text-[11px]">{orderedNews(news, focusNews).slice(0, 20).map(item => {
              const focused = isFocusedNews(item, focusNews)
              return <div key={item.id} ref={focused ? focusRef : undefined} data-ux-block={focused ? 'focused-news' : undefined} className={`${item.importance >= 2 ? 'text-[var(--bad)]' : ''} ${focused ? 'rounded-md bg-[var(--accent-soft)] px-1.5 py-1 font-semibold' : ''}`}>{focused && <span className="tag tag-warn mr-1">刚才的通知</span>}<span className="mono text-[var(--ink-3)]">{new Date(item.ts).toLocaleDateString('zh-CN')}</span> {item.title}</div>
            })}{news.length === 0 && <div className="muted">暂无关联新闻</div>}</div>
          </details>
          <button type="button" className="quote-mobile-close" onClick={() => setMobilePane(null)}>关闭</button>
        </aside>
  )
}

// T2：个股资金流（通达信 MAC）。默认折叠，展开时才请求；切换个股取消上一个未完成请求。
// available=false 只显示一行灰字，不阻塞其他面板。金额单位元，万/亿缩写，正负沿用涨跌配色。
function CapitalFlowPanel({ code }: { code: string }) {
  const [open, setOpen] = useState(false)
  const [resp, setResp] = useState<TdxCapitalFlow | null>(null)
  const latest = useLatest()
  useEffect(() => {
    if (!open) return
    setResp(null)
    const task = latest.start()
    api.tdxCapitalFlow(code, task.signal).then(
      (r) => { if (task.current()) setResp(r) },
      (e: Error) => { if (task.current()) setResp({ available: false, reason: e.message, code, source: 'tdx-mac', asOf: 0, cached: false }) },
    )
  }, [code, open, latest])
  const flow = resp?.available ? resp.flow : undefined
  const rows = flow ? [
    { label: '今日主力流入', value: flow.todayMainIn },
    { label: '今日主力流出', value: flow.todayMainOut },
    { label: '今日主力净额', value: flow.todayMainNetIn },
    { label: '今日散户净额', value: flow.todayRetailNetIn },
    { label: '五日主力净额', value: flow.fiveDayMainNetIn },
    { label: '五日超大单', value: flow.fiveDaySuperNet },
    { label: '五日大单', value: flow.fiveDayLargeNet },
    { label: '五日中单', value: flow.fiveDayMediumNet },
    { label: '五日小单', value: flow.fiveDaySmallNet },
  ] : []
  return (
    <details open={open} onToggle={(event) => setOpen(event.currentTarget.open)}>
      <summary className="cursor-pointer text-xs font-semibold">资金流（通达信）</summary>
      <div className="mt-2 text-[11px]">
        {!resp ? <div className="muted">加载中…</div> : !resp.available ? <div className="muted">资金流暂不可用：{resp.reason || '未知原因'}</div> : (
          <>
            <div className="grid grid-cols-2 gap-x-3 gap-y-1">
              {rows.map((row) => (
                <div key={row.label} className="flex items-baseline justify-between gap-2">
                  <span className="text-[var(--ink-2)]">{row.label}</span>
                  <span className={`mono ${flowSignClass(row.value)}`}>{flowAmount(row.value)}</span>
                </div>
              ))}
            </div>
            <div className="muted mt-1.5">来源 通达信 · {beijingTimeLabel(resp.asOf)}（北京时间）{resp.cached ? ' · 缓存' : ''}</div>
          </>
        )}
      </div>
    </details>
  )
}
