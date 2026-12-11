// v4 P9：看盘头部指标网格下方的“今天发生了什么”（方案 7.3）。
// 一行：把与今天涨跌同时发生的事实并列（所属行业、与大盘比、异动、公告新闻、主力资金），不写因果；点“展开”看要点与依据。
// 规则摘要为主，配置 AI 后多一句归纳（同样不下因果结论）。交易时段每 5 分钟刷新一次（后端同一只股票 5 分钟内复用同一份事实包）；
// 切股票时等 0.6 秒再请求，↑↓ 快速翻列表不会每只都生成一次。
import { useCallback, useEffect, useRef, useState } from 'react'
import { ChevronDown, Sparkles } from 'lucide-react'
import { api } from '../../api'
import type { AIInsight } from '../../api/types'
import { useNow } from '../../hooks/quoteStore'
import { useVisibilityPoll } from '../../hooks/useVisibilityPoll'
import { AIInsightView, CitedText } from '../../ui/AIInsight'
import { factMap, insightBadge } from '../../ui/aiInsightModel'
import { todayRefreshMs } from './stockAIModel'

const DEBOUNCE_MS = 600

export function StockToday({ code }: { code: string }) {
  const [subject, setSubject] = useState('')
  const [insight, setInsight] = useState<AIInsight | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [open, setOpen] = useState(false)
  const [basisOpen, setBasisOpen] = useState(false)
  const [polls, setPolls] = useState(0)
  const seq = useRef(0)
  const now = useNow(60_000)

  useEffect(() => {
    setInsight(null)
    setError(null)
    setPolls(0)
    const t = window.setTimeout(() => setSubject(code), DEBOUNCE_MS)
    return () => window.clearTimeout(t)
  }, [code])

  const load = useCallback(async () => {
    if (!subject) return
    const my = ++seq.current
    try {
      const data = await api.aiInsight('stock_today', subject)
      if (my === seq.current) { setInsight(data); setError(null) }
    } catch (err) {
      if (my === seq.current) setError(err)
    }
  }, [subject])

  useEffect(() => { void load() }, [load])

  useVisibilityPoll(() => {
    setPolls((n) => (insight?.pending ? n + 1 : 0))
    return load()
  }, subject === code ? todayRefreshMs(insight, polls, now) : null)

  const regenerate = async () => {
    setBusy(true)
    const my = ++seq.current
    try {
      const data = await api.regenerateAIInsight('stock_today', code)
      if (my === seq.current) { setInsight(data); setError(null) }
    } catch (err) {
      if (my === seq.current) setError(err)
    } finally {
      setBusy(false)
    }
  }

  const ready = insight && insight.subject === code ? insight : null
  const facts = factMap(ready?.facts ?? [])
  return (
    <div className="qtoday" data-ux-block="stock-today">
      <div className="qtoday-line">
        <Sparkles className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" aria-hidden />
        <strong className="shrink-0">今天发生了什么</strong>
        {ready && !ready.empty && (
          <span className={`qtoday-badge ${ready.mode === 'ai' ? 'ai' : ''}`} data-insight-mode={ready.mode}>{insightBadge(ready)}</span>
        )}
        <span className="qtoday-text" role="status" aria-live="polite">
          {error && !ready ? <span className="text-[var(--ink-3)]">暂时读不到，稍后自动重试</span>
            : !ready ? <span className="text-[var(--ink-3)]">正在汇总今天的行业、异动、公告与资金…</span>
              : ready.empty ? <span className="text-[var(--ink-3)]">{ready.reason || '数据还在准备中'}</span>
                : <CitedText text={ready.headline} facts={facts} />}
        </span>
        {ready && !ready.empty && (
          <button type="button" className="qtoday-more" aria-expanded={open} onClick={() => setOpen((v) => !v)}>
            {open ? '收起' : '展开'}<ChevronDown className={`h-3.5 w-3.5 transition-transform ${open ? 'rotate-180' : ''}`} aria-hidden />
          </button>
        )}
      </div>
      {open && ready && !ready.empty && (
        <AIInsightView title="今天发生了什么" insight={ready} error={error} busy={busy} basisOpen={basisOpen} className="qtoday-card"
          onToggleBasis={() => setBasisOpen((v) => !v)} onRegenerate={() => void regenerate()} onRetry={() => void load()} />
      )}
    </div>
  )
}
