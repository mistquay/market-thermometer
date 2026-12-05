import { useEffect, useState } from 'react'
import { api, type CalendarEvent } from './api'

export default function EventCalendar() {
  const [items, setItems] = useState<CalendarEvent[]>([])
  const [fallback, setFallback] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const load = () => api.eventCalendar().then((result) => { setItems(result.items); setFallback(result.fallback) }, (e: Error) => setError(e.message))
  useEffect(() => { void load() }, [])
  const importCSV = async (file?: File) => {
    if (!file) return
    setBusy(true); setError('')
    try { const result = await api.importCorporateEvents(await file.text()); setItems([]); await load(); setFallback(`已导入 ${result.imported} 条 CSV 事件`) }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  return <div className="page">
    <div className="page-head"><div><h1>自选与持仓事件日历</h1><p className="sub">展示自选和组合持仓的财报、除权除息及 CSV 导入事件。当前不批量联网拉取，避免触发数据源封禁。</p></div><label className="btn"><input className="sr-only" type="file" accept=".csv,text/csv" disabled={busy} onChange={(e) => void importCSV(e.target.files?.[0])} />导入事件 CSV</label></div>
    {error && <div className="error" role="alert">{error}</div>}
    {fallback && <p className="muted text-xs">{fallback}。CSV 列格式为 kind,code,type,date,title。</p>}
    {items.length === 0 ? <section className="panel p-5"><p className="muted m-0">当前范围没有事件。可在自选或组合中加入 A 股标的，或导入 CSV。</p></section> : <section className="panel overflow-hidden"><div className="table-scroll"><table className="table"><thead><tr><th>日期</th><th>标的</th><th>事件</th><th>来源</th></tr></thead><tbody>{[...items].sort((a, b) => String(a.date ?? a.start).localeCompare(String(b.date ?? b.start))).map((item, index) => <tr key={`${item.id}-${index}`}><td className="mono">{item.date ?? item.start?.slice(0, 10)}</td><td className="mono">{item.code ?? item.series ?? '—'}</td><td>{item.title}</td><td className="muted">{item.source ?? 'Polymarket'}</td></tr>)}</tbody></table></div></section>}
  </div>
}
