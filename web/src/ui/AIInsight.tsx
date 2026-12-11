import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { ChevronDown, RotateCw, Sparkles } from 'lucide-react'
import { api } from '../api'
import type { AIInsight, AIInsightFact } from '../api/types'
import { useVisibilityPoll } from '../hooks/useVisibilityPoll'
import { SafeInline } from './SafeMarkdown'
import { ErrorState } from './StateViews'
import { HelpTip } from './HelpTip'
import { placePopover } from './controlsModel'
import { factMap, factValue, fallbackNote, insightBadge, shouldPoll, splitCites, insightTitle } from './aiInsightModel'

// v4 P2：统一的 AI 解读卡（方案 8.3）。结论 + 要点；每个 [F#] 引用渲染成可聚焦的小标，悬停或点按显示原值、日期与来源；
// “规则摘要 / AI 解读 · 模型 · 生成于 14:32”；“依据”展开整份事实包；“重新生成”（计入当日额度）；没配模型时给“去配置”。
// 外部文本与模型输出一律按纯文本或安全行内 Markdown 渲染，不使用 dangerouslySetInnerHTML。

// v4 P16：引用浮层原来是一直排版在小标下方的 absolute 元素（只是不可见），小标靠右时在 390 宽度会把页面撑出横向滚动。
// 改为：关着时 hidden（不占版面，屏幕阅读器仍可经 aria-describedby 读到）；打开时挂到 body（或所在的弹窗）里，
// 用 fixed 定位并夹在视口内（与 ⓘ 浮层同一套 placePopover）。
function CiteChip({ id, fact }: { id: string; fact?: AIInsightFact }) {
  const tipId = useId()
  const [open, setOpen] = useState(false)
  const [pos, setPos] = useState<{ top: number; left: number } | null>(null)
  const [host, setHost] = useState<HTMLElement | null>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const tipRef = useRef<HTMLSpanElement>(null)

  useLayoutEffect(() => {
    if (!open) return
    const place = () => {
      const anchor = buttonRef.current?.getBoundingClientRect()
      const tip = tipRef.current
      if (!anchor || !tip) return
      const at = placePopover(anchor, { width: tip.offsetWidth, height: tip.offsetHeight }, { width: window.innerWidth, height: window.innerHeight }, 6, 8)
      setPos({ top: at.top, left: at.left })
    }
    place()
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => {
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place, true)
    }
  }, [open])

  const show = () => {
    if (open) return
    setHost(buttonRef.current?.closest<HTMLElement>('dialog[open]') ?? null)
    setPos(null)
    setOpen(true)
  }
  const hide = () => { setOpen(false); setPos(null) }
  const body = fact ? (
    <>
      <span className="block text-[var(--ink-3)]">{fact.label}</span>
      <span className="mono block text-[13px] font-semibold text-[var(--ink)]">{factValue(fact)}</span>
      <span className="mt-1 block text-[var(--ink-3)]">{[fact.asOf, fact.source].filter(Boolean).join(' · ')}</span>
    </>
  ) : (
    <span className="block">找不到这条依据</span>
  )
  return (
    <span className="relative inline-block align-baseline" onMouseEnter={show} onMouseLeave={hide}>
      <button ref={buttonRef} type="button" aria-describedby={tipId} aria-label={fact ? `依据 ${id}：${fact.label} ${factValue(fact)}` : `依据 ${id}`}
        onFocus={show} onBlur={hide} onClick={show} onKeyDown={(event) => { if (event.key === 'Escape' && open) { event.stopPropagation(); hide() } }}
        className="mx-0.5 rounded bg-[var(--accent-soft)] px-1 py-px align-[1px] text-[10px] leading-none font-semibold text-[var(--accent)] focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">
        {id}
      </button>
      {open && typeof document !== 'undefined'
        ? createPortal(
          <span ref={tipRef} role="tooltip" id={tipId}
            className="pointer-events-none fixed z-[70] block w-60 max-w-[calc(100vw-1rem)] rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] p-2.5 text-left text-xs leading-snug font-normal text-[var(--ink-2)] shadow-lg"
            style={{ top: pos?.top ?? -9999, left: pos?.left ?? -9999, visibility: pos ? 'visible' : 'hidden' }}>
            {body}
          </span>,
          host ?? document.body,
        )
        : <span role="tooltip" id={tipId} hidden>{body}</span>}
    </span>
  )
}

export function CitedText({ text, facts }: { text: string; facts: Map<string, AIInsightFact> }) {
  return (
    <>
      {splitCites(text).map((seg, i) => seg.type === 'text'
        ? <SafeInline key={i} text={seg.text} />
        : seg.ids.map((id) => <CiteChip key={`${i}-${id}`} id={id} fact={facts.get(id)} />))}
    </>
  )
}

export function Basis({ insight }: { insight: AIInsight }) {
  return (
    <div className="mt-3 space-y-2 border-t border-[var(--line)] pt-3 text-xs text-[var(--ink-2)]">
      <table className="table w-full">
        <thead>
          <tr className="text-left text-[var(--ink-3)]">
            <th className="w-12 font-medium whitespace-nowrap">编号</th>
            <th className="font-medium">事实</th>
            <th className="text-right font-medium">原值</th>
            <th className="hidden font-medium sm:table-cell">日期 · 来源</th>
          </tr>
        </thead>
        <tbody>
          {insight.facts.map((f) => (
            <tr key={f.id} className={`border-t border-[var(--line)] ${insight.cites.includes(f.id) ? '' : 'text-[var(--ink-3)]'}`}>
              <td className="mono">{f.id}</td>
              <td>{f.label}</td>
              <td className="mono text-right whitespace-nowrap">{factValue(f)}</td>
              <td className="hidden text-[var(--ink-3)] sm:table-cell">{[f.asOf, f.source].filter(Boolean).join(' · ')}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {insight.notes.length > 0 && (
        <ul className="list-disc space-y-0.5 pl-4 text-[var(--ink-3)]">
          {insight.notes.map((n, i) => <li key={i}>{n}</li>)}
        </ul>
      )}
      {insight.external.length > 0 && (
        <div>
          <div className="text-[var(--ink-3)]">外部资讯（未经核实，只作参考）</div>
          <ul className="list-disc space-y-0.5 pl-4">{insight.external.map((n, i) => <li key={i}>{n}</li>)}</ul>
        </div>
      )}
      <p className="text-[var(--ink-3)]">
        {insight.mode === 'ai'
          ? `AI 解读里的每个数字都已和上表核对${insight.removed ? `，核对时删掉了 ${insight.removed} 句对不上的话` : ''}。不构成投资建议。`
          : '规则摘要由上表数字按固定模板生成。不构成投资建议。'}
      </p>
    </div>
  )
}

export type AIInsightViewProps = {
  title: string
  /** 没配模型（规则摘要）时的标题；标题里写了“AI”的卡片要给（复评 P2-11）。 */
  ruleTitle?: string
  insight: AIInsight | null
  error?: unknown
  busy?: boolean
  basisOpen?: boolean
  onToggleBasis?: () => void
  onRegenerate?: () => void
  onRetry?: () => void
  /** 外层样式；默认独立面板，嵌在其他面板里时传浅底卡片样式。 */
  className?: string
  now?: Date
}

/** 纯展示（单测直接渲染）。 */
export function AIInsightView({ title: aiTitle, ruleTitle, insight, error, busy = false, basisOpen = false, onToggleBasis, onRegenerate, onRetry, now, className = 'panel p-4' }: AIInsightViewProps) {
  const facts = factMap(insight?.facts ?? [])
  const note = insight ? fallbackNote(insight) : ''
  const title = insightTitle(aiTitle, ruleTitle, insight)
  return (
    <section className={className} data-ux-block="ai-insight" aria-busy={!insight && !error} aria-label={title}>
      <header className="mb-2 flex flex-wrap items-center gap-x-2 gap-y-1">
        <Sparkles className="h-4 w-4 shrink-0 text-[var(--accent)]" aria-hidden />
        <h3 className="text-[13px] font-semibold text-[var(--ink)]">{title}</h3>
        <HelpTip helpKey="ai-insight" label={title} />
        {insight && !insight.empty && (
          <span data-insight-mode={insight.mode}
            className={`rounded-full px-2 py-0.5 text-[11px] ${insight.mode === 'ai' ? 'bg-[var(--accent-soft)] text-[var(--accent)]' : 'bg-[var(--panel-2)] text-[var(--ink-3)]'}`}>
            {insightBadge(insight, now)}
          </span>
        )}
        {insight?.pending && <span className="text-[11px] text-[var(--ink-3)]" role="status">AI 解读生成中…</span>}
      </header>

      {error && !insight ? (
        <ErrorState error={error} title="解读加载失败" onRetry={onRetry} />
      ) : !insight ? (
        <div className="space-y-2" aria-hidden>
          <div className="h-4 w-4/5 animate-pulse rounded bg-[var(--panel-2)]" />
          <div className="h-3 w-3/5 animate-pulse rounded bg-[var(--panel-2)]" />
          <div className="h-3 w-2/3 animate-pulse rounded bg-[var(--panel-2)]" />
        </div>
      ) : insight.empty ? (
        <p className="text-[13px] text-[var(--ink-3)]" role="status">{insight.reason || '数据还在准备中'}</p>
      ) : (
        <>
          <p className="text-[14px] leading-relaxed font-medium text-[var(--ink)]"><CitedText text={insight.headline} facts={facts} /></p>
          {insight.points.length > 0 && (
            <ul className="mt-1.5 list-disc space-y-1 pl-5 text-[13px] leading-relaxed text-[var(--ink-2)]">
              {insight.points.map((p, i) => <li key={i}><CitedText text={p} facts={facts} /></li>)}
            </ul>
          )}
          {insight.factsChanged && (
            <p className="mt-1.5 text-[11px] text-[var(--ink-3)]">这段解读里的数字截至生成时，行情之后有变化；点“重新生成”可按最新数据再写一次。</p>
          )}
          <footer className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1.5 text-xs text-[var(--ink-3)]">
            {note && <span>{note}</span>}
            {error != null && <span className="text-[var(--bad)]" role="alert">重新生成失败：{error instanceof Error ? error.message : String(error)}</span>}
            {!insight.configured && (
              <a href="#/system/settings?tab=ai" className="text-[var(--accent)] underline-offset-2 hover:underline">配置 AI 后可得到更完整的解读 →</a>
            )}
            <span className="ml-auto flex items-center gap-1.5">
              <button type="button" className="btn btn-ghost h-7 gap-1 px-2 text-xs" aria-expanded={basisOpen} onClick={onToggleBasis}>
                依据<ChevronDown className={`h-3.5 w-3.5 transition-transform ${basisOpen ? 'rotate-180' : ''}`} aria-hidden />
              </button>
              {insight.configured && (
                <button type="button" className="btn btn-ghost h-7 gap-1 px-2 text-xs" disabled={busy || insight.pending} onClick={onRegenerate} title="重新生成会计入当日 AI 额度">
                  <RotateCw className={`h-3.5 w-3.5 ${busy ? 'animate-spin' : ''}`} aria-hidden />重新生成
                </button>
              )}
            </span>
          </footer>
          {basisOpen && <Basis insight={insight} />}
        </>
      )}
    </section>
  )
}

/** 带数据加载的解读卡：GET 读缓存（没有就先给规则摘要，后台生成时自动轮询）；“重新生成”走 POST。 */
export function AIInsightCard({ kind, subject, title, ruleTitle, className }: { kind: string; subject: string; title: string; ruleTitle?: string; className?: string }) {
  const [insight, setInsight] = useState<AIInsight | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [basisOpen, setBasisOpen] = useState(false)
  const [polls, setPolls] = useState(0)
  const seq = useRef(0)

  const load = useCallback(async () => {
    const my = ++seq.current
    try {
      const data = await api.aiInsight(kind, subject)
      if (my === seq.current) { setInsight(data); setError(null) }
    } catch (err) {
      if (my === seq.current) setError(err)
    }
  }, [kind, subject])

  useEffect(() => {
    setInsight(null)
    setPolls(0)
    void load()
  }, [load])

  useVisibilityPoll(() => {
    setPolls((n) => n + 1)
    return load()
  }, shouldPoll(insight, polls) ? 4000 : null)

  const regenerate = async () => {
    setBusy(true)
    const my = ++seq.current
    try {
      const data = await api.regenerateAIInsight(kind, subject)
      if (my === seq.current) { setInsight(data); setError(null) }
    } catch (err) {
      if (my === seq.current) setError(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <AIInsightView title={title} ruleTitle={ruleTitle} insight={insight} error={error} busy={busy} basisOpen={basisOpen} className={className}
      onToggleBasis={() => setBasisOpen((v) => !v)} onRegenerate={() => void regenerate()} onRetry={() => void load()} />
  )
}

export default AIInsightCard
