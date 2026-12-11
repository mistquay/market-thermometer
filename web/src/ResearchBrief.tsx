import { useEffect, useState } from 'react'
import { api, type ResearchBrief as Report } from './api'
import ResearchReportActions from './ResearchReport'
import { marketBriefDocument } from './researchReports'

export default function ResearchBrief({ initialDate = '' }: { initialDate?: string }) {
  const [history, setHistory] = useState<Report[]>([])
  const [selected, setSelected] = useState('')
  const [model, setModel] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const report = history.find((entry) => entry.date === selected)

  useEffect(() => {
    let active = true
    api.researchBriefs().then(({ items = [] }) => {
      if (!active) return
      setHistory((current) => [...new Map([...items, ...current].map((item) => [item.date, item])).values()].sort((a, b) => b.date.localeCompare(a.date)).slice(0, 30))
      setSelected((current) => current || items.find(item => item.date === initialDate)?.date || items[0]?.date || '')
    }, (e: Error) => { if (active) setError(e.message) })
    return () => { active = false }
  }, [initialDate])

  const load = async () => {
    setBusy(true)
    setError('')
    try {
      const generated = await api.researchBrief(model)
      setHistory((items) => [generated, ...items.filter((item) => item.date !== generated.date)].sort((a, b) => b.date.localeCompare(a.date)).slice(0, 30))
      setSelected(generated.date)
    }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  return <section className="panel p-4" aria-label="盘后投研简报">
    <div className="flex flex-wrap items-center gap-3">
      <h2 className="m-0 flex-1 text-base font-semibold">盘后投研简报</h2>
      {!!history.length && <label className="flex items-center gap-2 text-xs">历史日期
        <select value={selected} onChange={(e) => setSelected(e.target.value)}>
          {history.map((entry) => <option key={entry.date} value={entry.date}>{entry.date}</option>)}
        </select>
      </label>}
      <label className="flex items-center gap-2 text-xs"><input type="checkbox" checked={model} disabled={busy} onChange={(e) => setModel(e.target.checked)} />使用已配置模型整理</label>
      <button type="button" className="btn" disabled={busy} onClick={load}>{busy ? '生成中…' : '生成最新简报'}</button>
      {report && <ResearchReportActions report={marketBriefDocument(report)} />}
    </div>
    {(error || report?.modelError) && <div className="error" role="alert">{error || report?.modelError}</div>}
    {report && <div className="mt-3 grid gap-3">
      <div className="muted text-xs">行情日期 {report.date} · {report.modelUsed ? '模型整理' : '规则简报'}</div>
      {report.narrative && <p className="m-0 whitespace-pre-line text-sm">{report.narrative}</p>}
      <div className="grid gap-4 sm:grid-cols-2">
        {report.sections.map((section) => <div className="border-t border-[var(--line)] pt-2" key={section.title}>
          <h3 className="m-0 text-base font-semibold">{section.title}</h3>
          <ul className="mt-2 space-y-1 text-xs">{section.lines.map((line, index) => <li key={index}>{line}</li>)}</ul>
        </div>)}
      </div>
    </div>}
  </section>
}
