import { useState } from 'react'
import { api, type ResearchBrief as Report } from './api'

export default function ResearchBrief() {
  const [report, setReport] = useState<Report | null>(null)
  const [model, setModel] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const load = async () => {
    setBusy(true)
    setError('')
    try { setReport(await api.researchBrief(model)) }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  return <section className="panel p-4" aria-label="盘后投研简报">
    <div className="flex flex-wrap items-center gap-3">
      <h2 className="m-0 flex-1 text-base font-semibold">盘后投研简报</h2>
      <label className="flex items-center gap-2 text-xs"><input type="checkbox" checked={model} disabled={busy} onChange={(e) => setModel(e.target.checked)} />使用已配置模型整理</label>
      <button type="button" className="btn" disabled={busy} onClick={load}>{busy ? '生成中…' : report ? '刷新简报' : '生成简报'}</button>
    </div>
    {(error || report?.modelError) && <div className="error" role="alert">{error || report?.modelError}</div>}
    {report && <div className="mt-3 grid gap-3">
      <div className="muted text-xs">行情日期 {report.date}</div>
      {report.narrative && <p className="m-0 whitespace-pre-line text-sm">{report.narrative}</p>}
      <div className="grid gap-4 sm:grid-cols-2">
        {report.sections.map((section) => <div className="border-t border-[var(--line)] pt-2" key={section.title}>
          <h3 className="m-0 text-sm font-semibold">{section.title}</h3>
          <ul className="mt-2 space-y-1 text-xs">{section.lines.map((line, index) => <li key={index}>{line}</li>)}</ul>
        </div>)}
      </div>
    </div>}
  </section>
}
