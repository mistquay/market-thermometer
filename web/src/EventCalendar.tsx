import { useCallback, useEffect, useMemo, useState } from 'react'
import { RefreshCw } from 'lucide-react'
import { api, type CalendarEvent, type EventSyncReport } from './api'
import { SYNC_SCOPES, eventSourceLabel, eventTypeLabel, eventTypeOptions, filterEvents, sortEvents, syncSummary } from './eventCalendarView'
import { SecName } from './ui/SecName'
import { Panel } from './ui/Panel'
import { ErrorState } from './ui/StateViews'

export default function EventCalendar() {
  const [items, setItems] = useState<CalendarEvent[]>([])
  const [fallback, setFallback] = useState('')
  const [syncAvailable, setSyncAvailable] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [scope, setScope] = useState<'watchlist' | 'market'>('watchlist')
  const [filter, setFilter] = useState('all')
  const [report, setReport] = useState<EventSyncReport | null>(null)
  const load = useCallback(() => api.eventCalendar().then((result) => { setItems(result.items ?? []); setFallback(result.fallback); setSyncAvailable(Boolean(result.syncAvailable)) }, (e: Error) => setError(e.message)), [])
  useEffect(() => { void load() }, [load])
  const importCSV = async (file?: File) => {
    if (!file) return
    setBusy(true); setError(''); setNotice('')
    try { const result = await api.importCorporateEvents(await file.text()); await load(); setNotice(`已导入 ${result.imported} 条 CSV 事件`) }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  const sync = async () => {
    setSyncing(true); setError(''); setNotice('')
    try { const result = await api.syncCorporateEvents(scope); setReport(result); setNotice(syncSummary(result)); await load() }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setSyncing(false) }
  }
  const options = useMemo(() => eventTypeOptions(items), [items])
  const visible = useMemo(() => sortEvents(filterEvents(items, filter)), [items, filter])
  const failedKinds = (report?.kinds ?? []).filter((k) => k.error)
  return <div className="page">
    <div className="page-head">
      <div><h1>自选与持仓事件日历</h1><p className="sub">展示自选和组合持仓的财报、除权除息、业绩预告、限售解禁、股东增减持、回购、机构调研及 CSV 导入事件。联网同步按全市场近期时间窗串行限速拉取，再按范围过滤，不逐只批量请求。</p></div>
      <div className="flex gap-2 items-center">
        {syncAvailable && <>
          <label className="sr-only" htmlFor="event-sync-scope">同步范围</label>
          <select id="event-sync-scope" className="input h-8" value={scope} disabled={syncing} onChange={(e) => setScope(e.target.value === 'market' ? 'market' : 'watchlist')}>
            {SYNC_SCOPES.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
          </select>
          <button type="button" className="btn btn-primary" disabled={syncing} onClick={() => void sync()}><RefreshCw size={14} className={syncing ? 'animate-spin' : undefined} />{syncing ? '同步中…' : '同步最新事件'}</button>
        </>}
        <label className="btn"><input className="sr-only" type="file" accept=".csv,text/csv" disabled={busy} onChange={(e) => void importCSV(e.target.files?.[0])} />导入事件 CSV</label>
      </div>
    </div>
    {error && <ErrorState error={error} />}
    {notice && <p className="muted text-xs" role="status">{notice}</p>}
    {failedKinds.length > 0 && <p className="muted text-xs">失败子源：{failedKinds.map((k) => `${k.label}（${k.error}）`).join('；')}。其余子源结果已保存。</p>}
    {fallback && <p className="muted text-xs">{fallback}。CSV 列格式为 kind,code,type,date,title。</p>}
    <Panel title="事件列表" subtitle={items.length ? `${visible.length} 条 · 按日期排序` : undefined} data-ux-block="calendar-events" helpKey="calendar-events"
      actions={items.length > 0 && <><label className="muted text-xs" htmlFor="event-type-filter">事件类型</label><select id="event-type-filter" className="input" value={filter} onChange={(e) => setFilter(e.target.value)}>{options.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}</select></>}
      empty={visible.length === 0 && (items.length === 0
        ? { title: '当前范围没有事件', hint: '在自选或组合里加入 A 股标的后点「同步最新事件」，或导入 CSV。', action: { label: '去自选与看盘', href: '#/watch' } }
        : { title: '当前筛选下没有事件', hint: '换一个事件类型，或看全部类型。', action: { label: '看全部类型', onClick: () => setFilter('all') } })}>
      <div className="table-scroll"><table className="table"><thead><tr><th>日期</th><th>标的</th><th>类型</th><th>事件</th><th>来源</th></tr></thead><tbody>{visible.map((item, index) => <tr key={`${item.id}-${index}`}><td className="mono whitespace-nowrap">{item.date ?? item.start?.slice(0, 10)}</td><td className="whitespace-nowrap">{item.code ? <SecName code={item.code} name={item.name} kind={item.kind} /> : <span className="mono">{item.series ?? '—'}</span>}</td><td className="whitespace-nowrap">{eventTypeLabel(item)}</td><td>{item.title}</td><td className="muted">{eventSourceLabel(item)}</td></tr>)}</tbody></table></div>
    </Panel>
  </div>
}
