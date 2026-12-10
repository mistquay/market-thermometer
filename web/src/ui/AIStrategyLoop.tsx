import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type CustomBacktestResult, type CustomSpec, type StrategyDraft } from '../api'
import { describeRules } from '../CustomStrategyRules'
import { LOOP_REVIEW_PATH, LOOP_REVIEW_PROMPT, loopNoteMarkdown, loopNoteTarget, loopNoteTitle, loopReviewBody } from '../strategyLoop'
import { saveAINote } from './AIChatView'
import { StrategyLoopView, type LoopBacktestState, type LoopReviewState } from './AIStrategyLoopView'
import { useToast } from './Feedback'
import { useAIChat, type ChatMessage } from './useAIChat'

// WP-20：AI 策略一键闭环（由 StrategyDraft 按需懒加载）。
//   挂载即开始：预览回测（POST /api/backtest/custom，与「运行回测」同一接口，不保存策略）
//   → 成功后把回测摘要交给「过拟合挑刺」工作流（POST /api/ai/review/backtest，流式）。
// 任一步失败都可以只重试这一步；评审完成后可一键存成研究笔记。严格只读：不调用任何下单 / 提案 / 撤单接口。

function reviewState(started: boolean, notConfigured: string, answer: ChatMessage | undefined): LoopReviewState {
  if (notConfigured) return { status: 'not-configured', message: notConfigured }
  if (!answer) return started ? { status: 'running', content: '' } : { status: 'pending' }
  if (answer.streaming) return { status: 'running', content: answer.content }
  if (answer.error) return { status: 'error', error: answer.error, content: answer.content }
  if (answer.stopped) return { status: 'stopped', content: answer.content }
  if (!answer.content.trim()) return { status: 'error', error: 'AI 没有返回评审内容' }
  return { status: 'done', content: answer.content }
}

export default function AIStrategyLoop({ spec, draft, text }: { spec: CustomSpec; draft: StrategyDraft; text?: string }) {
  const toast = useToast()
  const chat = useAIChat()
  const { run, reset, stop } = chat
  const [backtest, setBacktest] = useState<LoopBacktestState>({ status: 'running' })
  const [reviewStarted, setReviewStarted] = useState(false)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState(false)
  const current = useRef<AbortController | null>(null)

  const startReview = useCallback((result: CustomBacktestResult) => {
    reset()
    setSaved(false)
    setReviewStarted(true)
    void run(LOOP_REVIEW_PATH, loopReviewBody(result), LOOP_REVIEW_PROMPT)
  }, [reset, run])

  const startBacktest = useCallback(() => {
    current.current?.abort()
    const ctl = new AbortController()
    current.current = ctl
    reset()
    setReviewStarted(false)
    setBacktest({ status: 'running' })
    api.runCustomBacktest(spec, ctl.signal).then(
      ({ result }) => {
        if (ctl.signal.aborted) return
        setBacktest({ status: 'done', result })
        startReview(result)
      },
      (error: unknown) => { if (!ctl.signal.aborted) setBacktest({ status: 'error', error }) },
    )
  }, [spec, reset, startReview])

  useEffect(() => {
    startBacktest()
    return () => current.current?.abort()
  }, [startBacktest])

  const answer = chat.messages.filter((m) => m.role === 'assistant').at(-1)
  const review = reviewState(reviewStarted, chat.notConfigured, answer)

  const save = async () => {
    if (backtest.status !== 'done' || review.status !== 'done') return
    const { result } = backtest
    setSaving(true)
    try {
      const rules = [
        `买入 ${describeRules(draft.buyRules, draft.buyLogic, 'buy') || '未设条件'}`,
        draft.sellRules.length ? `卖出 ${describeRules(draft.sellRules, draft.sellLogic, 'sell')}` : '',
      ]
      await saveAINote(loopNoteTitle(result), loopNoteMarkdown({ text, draft, rules, result, review: review.content }), loopNoteTarget(result.spec))
      setSaved(true)
      toast.success('已存入研究笔记')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <StrategyLoopView
      backtest={backtest}
      review={review}
      saving={saving}
      saved={saved}
      onRetryBacktest={startBacktest}
      onRetryReview={() => { if (backtest.status === 'done') startReview(backtest.result) }}
      onStopReview={stop}
      onSaveNote={() => void save()}
    />
  )
}
