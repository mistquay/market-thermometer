import { lazy, Suspense, useState } from 'react'
import { Sparkles } from 'lucide-react'
import { api, type CustomSpec, type StrategyDraft as Draft } from './api'
import { LOOP_AI_CALLS, loopConfirmMessage, previewSpec } from './strategyLoop'
import { useConfirm } from './ui/Feedback'
import { ErrorState, LoadingState } from './ui/StateViews'

// WP-20：草稿结果上的「预览回测并请 AI 挑刺」闭环面板，确认后才按需加载。
const AIStrategyLoop = lazy(() => import('./ui/AIStrategyLoop'))

type LoopRun = { id: number; spec: CustomSpec; draft: Draft; text: string }

export default function StrategyDraft({ onApply, base }: {
  onApply: (draft: Draft) => void
  /** 当前规则编辑器的设置（标的、区间、成本等）；提供时才显示「预览回测并请 AI 挑刺」。 */
  base?: CustomSpec
}) {
  const confirm = useConfirm()
  const [text, setText] = useState('')
  const [model, setModel] = useState(false)
  const [draft, setDraft] = useState<Draft | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [loop, setLoop] = useState<LoopRun | null>(null)

  const clearDraft = () => { setDraft(null); setLoop(null) }
  const generate = async () => {
    clearDraft()
    setError('')
    setBusy(true)
    try { setDraft(await api.draftStrategy(text, model)) }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  const startLoop = async () => {
    if (!draft || !base) return
    const spec = previewSpec(base, draft)
    const ok = await confirm({ title: `预览回测并请 AI 挑刺（预计 AI 调用 ${LOOP_AI_CALLS} 次）`, message: loopConfirmMessage(spec), confirmText: '开始' })
    if (ok) setLoop((prev) => ({ id: (prev?.id ?? 0) + 1, spec, draft, text }))
  }
  return <details className="panel p-4">
    <summary className="cursor-pointer text-sm font-semibold">用自然语言创建策略草稿</summary>
    <div className="mt-3 grid gap-3 text-xs">
      <label className="grid gap-1.5">买卖条件<textarea className="w-full" rows={3} maxLength={500} value={text} onChange={(e) => { setText(e.target.value); clearDraft() }} placeholder="MA20 上穿 MA60 买入，RSI14 高于 70 卖出，止损 8%" /></label>
      <div className="flex flex-wrap items-center gap-3">
        <label className="flex items-center gap-2"><input type="checkbox" checked={model} disabled={busy} onChange={(e) => { setModel(e.target.checked); clearDraft() }} />使用已配置模型</label>
        <button className="btn" type="button" disabled={busy || !text.trim()} onClick={generate}>{busy ? '生成中…' : '生成草稿'}</button>
      </div>
      {error && <ErrorState title="生成草稿失败" error={error} onRetry={busy || !text.trim() ? undefined : () => void generate()} retryLabel="重新生成" />}
      {draft && <div className="grid gap-2">
        <strong>规则草稿</strong>
        <pre className="max-h-64 overflow-auto rounded-md bg-[var(--bg-subtle)] p-3 mono">{JSON.stringify(draft, null, 2)}</pre>
        <div className="flex flex-wrap items-center gap-2">
          <button className="btn btn-primary" type="button" onClick={() => { onApply(draft); clearDraft() }}>载入规则编辑器</button>
          {base && <button className="btn inline-flex items-center gap-1" type="button" title={`用当前标的与区间回测这份草稿，再请 AI 做过拟合挑刺；预计 AI 调用 ${LOOP_AI_CALLS} 次`} onClick={() => void startLoop()}>
            <Sparkles className="h-3.5 w-3.5" aria-hidden />{loop ? '重新预览并挑刺' : '预览回测并请 AI 挑刺'}
          </button>}
        </div>
        {loop && <Suspense fallback={<LoadingState inline label="正在加载…" />}>
          <AIStrategyLoop key={loop.id} spec={loop.spec} draft={loop.draft} text={loop.text} />
        </Suspense>}
      </div>}
    </div>
  </details>
}
