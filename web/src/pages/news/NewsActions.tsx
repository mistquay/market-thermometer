import { useEffect, useState } from 'react'
import { NotebookPen } from 'lucide-react'
import { api, type NewsItem, type ResearchNote } from '../../api'
import { newsHeadline } from '../../newsLogic'
import { sourceLabel } from '../../newsStore'
import { categoryLabel, codeKind } from '../../notifyRules'
import { SetAlertButton } from '../../PriceAlerts'
import { secLabel } from '../../ui/secNameModel'
import { useToast } from '../../ui/Feedback'
import { newsNoteDraft } from './newsPageModel'
import { ErrorState } from '../../ui/StateViews'

/**
 * V11 资讯详情的就地操作（方案 9.1）：记笔记、为关联股票设告警，都不离开资讯页。
 * 笔记复用 /api/notes（记到关联证券时 target 与看盘页笔记一致，看盘页“该标的研究笔记”里能看到）；
 * 告警复用盯盘告警弹窗（PriceAlerts.SetAlertButton），备注预填资讯标题。
 */
export function NewsActions({ item }: { item: NewsItem }) {
  const codes = item.codes.filter(code => /^\d{6}$/.test(code)).slice(0, 3)
  const [noteOpen, setNoteOpen] = useState(false)
  const headline = newsHeadline(item).headline
  // 切换到另一条资讯时收起笔记表单。
  useEffect(() => { setNoteOpen(false) }, [item.id])
  const name = (code: string) => item.names?.[code] ?? ''
  return (
    <div className="grid gap-2" data-ux-block="news-actions">
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" className={`btn h-7 px-2 text-xs ${noteOpen ? 'btn-primary' : 'btn-ghost'}`} aria-expanded={noteOpen} onClick={() => setNoteOpen(open => !open)}>
          <NotebookPen className="h-3.5 w-3.5" aria-hidden />记笔记
        </button>
        {codes.map(code => (
          <SetAlertButton key={code} className="btn btn-ghost h-7 px-2 text-xs" label={codes.length > 1 ? `设告警：${name(code) || code}` : '为关联股票设告警'}
            target={{ kind: codeKind(code), code, name: name(code) }} note={`资讯：${Array.from(headline).slice(0, 80).join('')}`} />
        ))}
      </div>
      {noteOpen && <NewsNoteForm item={item} headline={headline} codes={codes} onDone={() => setNoteOpen(false)} />}
    </div>
  )
}

function NewsNoteForm({ item, headline, codes, onDone }: { item: NewsItem; headline: string; codes: string[]; onDone: () => void }) {
  const toast = useToast()
  const sources = [...new Set([...(item.sources ?? []), item.source].filter(Boolean))]
  const draftFor = (code: string | null) => newsNoteDraft({ id: item.id, ts: item.ts, headline, category: item.category, sources, url: item.url }, code, { category: categoryLabel(item.category), sources: sources.map(sourceLabel).join('、') })
  const [code, setCode] = useState<string | null>(codes[0] ?? null)
  const [draft, setDraft] = useState(() => draftFor(codes[0] ?? null))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [recent, setRecent] = useState<ResearchNote[] | null>(null)
  const targetLabel = code ? secLabel(code, item.names?.[code]) : '通用笔记'
  // 记到哪只证券：改选时只换 target，保留已经写好的标题与内容。
  const pick = (next: string | null) => { setCode(next); setDraft(current => ({ ...current, target: draftFor(next).target })) }
  useEffect(() => {
    let alive = true
    api.notes(draft.target, 3).then(list => { if (alive) setRecent(list) }, () => { if (alive) setRecent([]) })
    return () => { alive = false }
  }, [draft.target])
  const save = async () => {
    if (!draft.title.trim()) { setError('请填写标题'); return }
    setBusy(true)
    setError('')
    try {
      await api.saveNote({ target: draft.target, title: draft.title.trim(), content: draft.content, tags: draft.tags.trim() })
      toast.success(`已记入${targetLabel}的研究笔记`)
      onDone()
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally { setBusy(false) }
  }
  return (
    <form className="grid gap-2 rounded-md border border-[var(--line)] bg-[var(--panel-2)] p-2.5 text-xs" data-ux-block="news-note-form" onSubmit={event => { event.preventDefault(); void save() }}>
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-[var(--ink-2)]">记到</span>
        {codes.length > 0 ? (
          <select className="input h-7 text-xs" value={code ?? ''} aria-label="笔记记到哪只证券" onChange={event => pick(event.target.value || null)}>
            {codes.map(c => <option key={c} value={c}>{secLabel(c, item.names?.[c])}</option>)}
            <option value="">通用笔记（不挂证券）</option>
          </select>
        ) : <span>通用笔记（这条资讯没有关联证券）</span>}
        {recent && recent.length > 0 && <span className="muted">已有 {recent.length >= 3 ? '3 条以上' : `${recent.length} 条`}笔记</span>}
      </div>
      <input className="input h-7 text-xs" value={draft.title} maxLength={120} aria-label="笔记标题" onChange={event => setDraft({ ...draft, title: event.target.value })} />
      <textarea className="input min-h-[7rem] py-1.5 text-xs leading-relaxed" value={draft.content} maxLength={20000} aria-label="笔记内容" autoFocus
        onChange={event => setDraft({ ...draft, content: event.target.value })} />
      <input className="input h-7 text-xs" value={draft.tags} maxLength={200} aria-label="笔记标签（逗号分隔）" placeholder="标签，逗号分隔" onChange={event => setDraft({ ...draft, tags: event.target.value })} />
      {error && <ErrorState error={error} className="m-0" />}
      <div className="flex flex-wrap items-center gap-2">
        <button type="submit" className="btn btn-primary h-7 px-3 text-xs" disabled={busy}>{busy ? '保存中…' : '保存笔记'}</button>
        <button type="button" className="btn btn-ghost h-7 px-2 text-xs" onClick={onDone}>取消</button>
        <span className="muted">保存后在看盘页“该标的研究笔记”和“研究 · 研究笔记”里都能看到。</span>
      </div>
    </form>
  )
}
