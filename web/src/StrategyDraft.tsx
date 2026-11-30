import { useState } from 'react'
import { api, type StrategyDraft as Draft } from './api'

export default function StrategyDraft({ onApply }: { onApply: (draft: Draft) => void }) {
  const [text, setText] = useState('')
  const [model, setModel] = useState(false)
  const [draft, setDraft] = useState<Draft | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const generate = async () => {
    setDraft(null)
    setError('')
    setBusy(true)
    try { setDraft(await api.draftStrategy(text, model)) }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  return <details className="panel p-4">
    <summary className="cursor-pointer text-sm font-semibold">用自然语言创建策略草稿</summary>
    <div className="mt-3 grid gap-3 text-xs">
      <label className="grid gap-1.5">买卖条件<textarea className="w-full" rows={3} maxLength={500} value={text} onChange={(e) => { setText(e.target.value); setDraft(null) }} placeholder="MA20 上穿 MA60 买入，RSI14 高于 70 卖出，止损 8%" /></label>
      <div className="flex flex-wrap items-center gap-3">
        <label className="flex items-center gap-2"><input type="checkbox" checked={model} disabled={busy} onChange={(e) => { setModel(e.target.checked); setDraft(null) }} />使用已配置模型</label>
        <button className="btn" type="button" disabled={busy || !text.trim()} onClick={generate}>{busy ? '生成中…' : '生成草稿'}</button>
      </div>
      {error && <div className="error" role="alert">{error}</div>}
      {draft && <div className="grid gap-2">
        <strong>规则草稿</strong>
        <pre className="max-h-64 overflow-auto rounded-md bg-[var(--bg-subtle)] p-3 mono">{JSON.stringify(draft, null, 2)}</pre>
        <button className="btn btn-primary justify-self-start" type="button" onClick={() => { onApply(draft); setDraft(null) }}>载入规则编辑器</button>
      </div>}
    </div>
  </details>
}
