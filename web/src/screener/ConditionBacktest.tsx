import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { History, RotateCw } from 'lucide-react'
import { api, ApiError, type ScreenerBacktestJob } from '../api'
import { pct, signedPct } from '../fmt'
import { multiFactorHref, replayPrefill } from '../multiFactor'
import type { ScreenerFilter } from '../screenerFilters'
import { HelpTip } from '../ui/HelpTip'
import { Term } from '../ui/Term'
import { backtestKey, backtestProgressText, backtestRequest } from './nlModel'

// v4 P11：选股结果表上方“这组条件过去 3 年回测”（方案 7.5）。条件停下来几秒后在后台排队跑多因子截面回测，
// 结果出来前写“正在回测（约 2 分钟）”与排队位置 / 已用时间；改条件时撤掉被取代的排队任务；同一组条件复用结果。

/** 条件停下来多久再发起（避免边打字边排队）。 */
const SETTLE_MS = 4000
const POLL_MS = 3000

type Props = {
  filter: ScreenerFilter
  /** 当前结果已按这组条件筛完（没有在加载）。 */
  ready: boolean
  /** 不回测的原因（场内基金、历史截面等）；为空时正常回测。 */
  disabledReason?: string
}

export default function ConditionBacktest({ filter, ready, disabledReason }: Props) {
  const req = useMemo(() => backtestRequest(filter), [filter])
  const key = useMemo(() => backtestKey(req), [req])
  const [job, setJob] = useState<ScreenerBacktestJob | null>(null)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const lastId = useRef('')
  // 已经拿到结果的条件：列表刷新（同步完成、换页）或改回之前的条件时直接显示，不再排队。
  const doneJobs = useRef(new Map<string, ScreenerBacktestJob>())

  useEffect(() => {
    if (disabledReason || !ready) return
    const cached = doneJobs.current.get(key)
    if (cached) { setError(''); setJob(cached); return }
    let stopped = false
    let timer = 0
    setError('')
    setJob(null)
    const poll = (id: string) => {
      timer = window.setTimeout(() => {
        api.screenerBacktest(id).then((j) => {
          if (stopped) return
          setJob(j)
          if (j.state === 'queued' || j.state === 'running') poll(id)
          else doneJobs.current.set(key, j)
        }, (e: Error) => { if (!stopped) setError(e.message) })
      }, POLL_MS)
    }
    timer = window.setTimeout(() => {
      api.startScreenerBacktest({ ...req, replaces: lastId.current || undefined }).then((j) => {
        lastId.current = j.id
        if (stopped) return
        setJob(j)
        if (j.state === 'queued' || j.state === 'running') poll(j.id)
        else doneJobs.current.set(key, j)
      }, (e: unknown) => { if (!stopped) setError(e instanceof ApiError || e instanceof Error ? e.message : String(e)) })
    }, SETTLE_MS)
    return () => { stopped = true; window.clearTimeout(timer) }
    // key 已包含 req 的全部内容
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, ready, disabledReason, retry])

  const r = job?.state === 'done' ? job.result : undefined
  const replay = r ? replayPrefill(r.spec) : undefined
  let body: ReactNode
  if (disabledReason) {
    body = <span className="text-[var(--ink-3)]">{disabledReason}</span>
  } else if (error) {
    body = <><span className="text-[var(--ink-2)]">{error}</span><button type="button" className="btn btn-ghost h-6 px-1.5 text-xs" onClick={() => { doneJobs.current.delete(key); setRetry((n) => n + 1) }}><RotateCw className="h-3 w-3" />重试</button></>
  } else if (!job) {
    body = <span className="text-[var(--ink-3)]">正在回测（约 3–4 分钟）· 条件停下来几秒后自动开始</span>
  } else if (job.state === 'queued' || job.state === 'running') {
    body = <span className="text-[var(--ink-2)]" role="status">{backtestProgressText(job.state, job.position, job.elapsedMs, job.estimateSec)}</span>
  } else if (job.state === 'failed') {
    body = <><span className="text-[var(--ink-2)]">{job.error}</span><button type="button" className="btn btn-ghost h-6 px-1.5 text-xs" onClick={() => { doneJobs.current.delete(key); setRetry((n) => n + 1) }}><RotateCw className="h-3 w-3" />重试</button></>
  } else if (r && !r.usable) {
    body = <span className="text-[var(--ink-2)]">样本不够，不给年化：{r.reason}</span>
  } else if (r) {
    body = (
      <>
        <span className="text-[var(--ink)]">
          <Term k="cagr">年化</Term> <b className={`mono ${r.cagr >= 0 ? 'up' : 'down'}`}>{signedPct(r.cagr, 1)}</b>
          ，沪深300 <span className="mono">{signedPct(r.benchCAGR, 1)}</span>
          ，<Term k="excess">超额</Term> <b className={`mono ${r.excessCAGR >= 0 ? 'up' : 'down'}`}>{signedPct(r.excessCAGR, 1)}</b>
          ，<Term k="maxDD">最大回撤</Term> <span className="mono">{pct(r.maxDD, 1)}</span>
        </span>
        <span className="text-[var(--ink-3)]">{r.from} ~ {r.to} · {r.ranking}挑前 10 只、每月调仓</span>
      </>
    )
  }
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1 border-b border-[var(--line)] bg-[var(--bg-subtle)] px-4 py-2 text-xs"
      data-ux-block="condition-backtest" data-help-key="condition-backtest" title={r?.note}>
      <History className="h-3.5 w-3.5 text-[var(--accent)]" aria-hidden="true" />
      <strong className="text-[var(--ink)]">这组条件过去 3 年回测</strong>
      <HelpTip helpKey="condition-backtest" label="这组条件过去 3 年回测" />
      {body}
      {replay && <a className="ml-auto text-[var(--accent)] no-underline hover:underline" href={multiFactorHref(replay)} title="在多因子回测里用同一方案复算，看净值曲线与每次调仓">复算 →</a>}
    </div>
  )
}
