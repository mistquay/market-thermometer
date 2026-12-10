import { CheckCircle2, Circle, Loader2, NotebookPen, Square, XCircle } from 'lucide-react'
import type { CustomBacktestResult } from '../api'
import { signedPct } from '../fmt'
import { loopSteps, targetLabel, type LoopStepStatus } from '../strategyLoop'
import { KpiStrip } from './KpiStrip'
import { SafeMarkdown } from './SafeMarkdown'
import { EmptyState, ErrorState, LoadingState } from './StateViews'
import { toneOf } from './stateViewsModel'

// WP-20：AI 策略一键闭环的展示部分（无副作用，便于渲染测试）。状态与请求在 AIStrategyLoop.tsx。
// AI 回复一律经 SafeMarkdown 渲染；本界面严格只读（文件名匹配 ESLint 的 ui/AI* 只读守卫）。

export type LoopBacktestState =
  | { status: 'running' }
  | { status: 'error'; error: unknown }
  | { status: 'done'; result: CustomBacktestResult }

export type LoopReviewState =
  | { status: 'pending' }
  | { status: 'running'; content: string }
  | { status: 'not-configured'; message: string }
  | { status: 'error'; error: unknown; content?: string }
  | { status: 'stopped'; content: string }
  | { status: 'done'; content: string }

export type StrategyLoopViewProps = {
  backtest: LoopBacktestState
  review: LoopReviewState
  saving?: boolean
  saved?: boolean
  onRetryBacktest: () => void
  onRetryReview: () => void
  onStopReview: () => void
  onSaveNote: () => void
}

const STEP_ICON: Record<LoopStepStatus, { icon: typeof Circle; className: string; text: string }> = {
  done: { icon: CheckCircle2, className: 'text-[var(--ok)]', text: '已完成' },
  running: { icon: Loader2, className: 'animate-spin text-[var(--accent)] motion-reduce:animate-none', text: '进行中' },
  error: { icon: XCircle, className: 'text-[var(--bad)]', text: '失败' },
  pending: { icon: Circle, className: 'text-[var(--ink-3)]', text: '等待' },
}

function reviewStepStatus(review: LoopReviewState): 'pending' | 'running' | 'error' | 'done' {
  if (review.status === 'not-configured' || review.status === 'stopped') return 'error'
  return review.status
}

function BacktestKpis({ result }: { result: CustomBacktestResult }) {
  const { summary, outSample } = result
  return (
    <KpiStrip
      card={false}
      size="sm"
      className="grid-cols-2 gap-3 rounded-lg border border-[var(--line)] p-3 sm:grid-cols-4"
      aria-label="回测预览关键指标"
      items={[
        { key: 'ret', label: '累计收益', value: signedPct(summary.totalRet, 2), tone: toneOf(summary.totalRet), sub: `基准 ${signedPct(summary.benchRet, 2)}` },
        { key: 'cagr', label: '年化收益', value: signedPct(summary.cagr, 2), tone: toneOf(summary.cagr) },
        { key: 'dd', label: '最大回撤', value: signedPct(summary.maxDD, 2), tone: 'down' },
        { key: 'sharpe', label: '夏普 · 交易', value: Number.isFinite(summary.sharpe) ? summary.sharpe.toFixed(2) : '—', sub: `${summary.trades} 笔`, title: outSample ? `样本外累计 ${signedPct(outSample.totalRet, 2)}` : undefined },
      ]}
    />
  )
}

export function StrategyLoopView({ backtest, review, saving = false, saved = false, onRetryBacktest, onRetryReview, onStopReview, onSaveNote }: StrategyLoopViewProps) {
  const steps = loopSteps({ backtest: backtest.status, review: reviewStepStatus(review) })
  const reviewText = 'content' in review ? review.content ?? '' : ''
  return (
    <div className="grid gap-3 rounded-lg border border-[var(--line)] bg-[var(--bg-subtle)] p-3" aria-label="AI 策略一键闭环">
      <ol className="m-0 flex list-none flex-wrap items-center gap-x-4 gap-y-1 p-0">
        {steps.map((step, index) => {
          const meta = STEP_ICON[step.status]
          const Icon = meta.icon
          return (
            <li key={step.key} className="flex items-center gap-1.5" data-step={step.key} data-status={step.status}>
              <Icon className={`h-3.5 w-3.5 ${meta.className}`} aria-hidden />
              <span className="font-medium">{index + 1}. {step.label}</span>
              <span className="text-[var(--ink-3)]">{meta.text}</span>
            </li>
          )
        })}
      </ol>

      {backtest.status === 'running' && <LoadingState inline label="正在用当前设置回测草稿…" />}
      {backtest.status === 'error' && <ErrorState title="预览回测失败" error={backtest.error} onRetry={onRetryBacktest} retryLabel="重试回测" />}
      {backtest.status === 'done' && (
        <div className="grid gap-2">
          <span className="text-[var(--ink-2)]">
            {targetLabel(backtest.result.spec)} · {backtest.result.from} ~ {backtest.result.to}（{backtest.result.days} 个交易日）· {backtest.result.spec.execLag === 0 ? '信号日' : '下一交易日'}收盘成交
          </span>
          <BacktestKpis result={backtest.result} />
        </div>
      )}

      {backtest.status === 'done' && (
        <div className="grid gap-2">
          <strong>AI 过拟合挑刺</strong>
          {review.status === 'pending' && <LoadingState inline label="等待提交评审…" />}
          {review.status === 'running' && !reviewText && <LoadingState inline label="AI 正在评审回测结果…" />}
          {review.status === 'not-configured' && (
            <EmptyState title="尚未配置 AI 模型" hint={review.message || '请先在「系统设置 → AI 投研配置」中填写模型地址和模型名。'} action={{ label: '前往 AI 投研配置', href: '#/system/settings?tab=ai' }} secondary={{ label: '已配置，重试', onClick: onRetryReview }} />
          )}
          {review.status === 'error' && <ErrorState title="AI 挑刺失败" error={review.error} onRetry={onRetryReview} retryLabel="重试挑刺（再计 1 次配额）" />}
          {review.status === 'stopped' && <ErrorState title="AI 挑刺已停止" error="评审未完成" onRetry={onRetryReview} retryLabel="重新挑刺（再计 1 次配额）" />}
          {reviewText && (
            <div className="max-h-96 overflow-auto rounded-lg border border-[var(--line)] bg-[var(--panel)] p-3 text-[13px]" aria-live="polite">
              <SafeMarkdown text={reviewText} />
            </div>
          )}
          <div className="flex flex-wrap items-center gap-2">
            {review.status === 'running' && (
              <button type="button" className="btn h-8 gap-1 px-3 text-xs" onClick={onStopReview}><Square className="h-3.5 w-3.5" aria-hidden />停止</button>
            )}
            {review.status === 'done' && (
              <button type="button" className="btn btn-primary h-8 gap-1 px-3 text-xs" disabled={saving || saved} onClick={onSaveNote}>
                <NotebookPen className="h-3.5 w-3.5" aria-hidden />{saved ? '已存入研究笔记' : saving ? '保存中…' : '一键存成研究笔记'}
              </button>
            )}
            <span className="text-[11px] text-[var(--ink-3)]">基于本地只读数据生成，不构成投资建议。</span>
          </div>
        </div>
      )}
    </div>
  )
}
