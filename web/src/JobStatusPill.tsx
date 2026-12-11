import { useEffect, useRef, useState } from 'react'
import { LoaderCircle } from 'lucide-react'
import { api, type JobStatus } from './api'
import { JOB_TEXT, jobETA, jobLogView, jobPhaseLabel } from './jobLabels'
import { JOB_FINISHED_EVENT, jobFinishedDetail, jobFinishQuiet, jobFinishToast, jobFinishTransition } from './jobEvents'
import { useToast } from './ui/Feedback'
import { ErrorState } from './ui/StateViews'

export default function JobStatusPill() {
  const [job, setJob] = useState<JobStatus | null>(null)
  const [expanded, setExpanded] = useState<number | null>(null)
  const [canceling, setCanceling] = useState(false)
  const [error, setError] = useState('')
  const box = useRef<HTMLDivElement>(null)
  const toast = useToast()
  const open = job?.state === 'running' && expanded === job.id

  useEffect(() => {
    let disposed = false
    let inFlight = false
    let timer: number | undefined
    // undefined = 尚未完成首次轮询；首次看到的已结束任务属于历史任务，不提示。
    let previous: JobStatus | null | undefined
    const schedule = (delay: number) => {
      window.clearTimeout(timer)
      if (!disposed && document.visibilityState !== 'hidden') {
        timer = window.setTimeout(() => { void poll() }, delay)
      }
    }
    const poll = async () => {
      if (disposed || inFlight || document.visibilityState === 'hidden') return
      inFlight = true
      let next: JobStatus | null = null
      try {
        next = await api.currentJob()
        if (!disposed) {
          setJob(next)
          // WP-5 U3：任务从运行变为结束时提示，并广播 mt-job-finished 让各页面重新加载。
          const finished = jobFinishTransition(previous, next)
          previous = next
          const detail = finished && jobFinishedDetail(finished)
          if (finished && detail) {
            if (!jobFinishQuiet(finished)) {
              const notice = jobFinishToast(finished, JOB_TEXT[finished.kind] ?? '后台任务')
              toast[notice.kind](notice.message)
            }
            window.dispatchEvent(new CustomEvent(JOB_FINISHED_EVENT, { detail }))
          }
        }
      } catch { /* retry on the next interval */ }
      finally {
        inFlight = false
      }
      schedule(next?.state === 'running' ? 1000 : 8000)
    }
    const onVisibility = () => {
      if (document.visibilityState === 'hidden') {
        window.clearTimeout(timer)
        timer = undefined
      } else {
        void poll()
      }
    }
    document.addEventListener('visibilitychange', onVisibility)
    void poll()
    return () => {
      disposed = true
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [toast])

  useEffect(() => {
    if (!open) return
    const pointer = (event: PointerEvent) => { if (!box.current?.contains(event.target as Node)) setExpanded(null) }
    const keyboard = (event: KeyboardEvent) => { if (event.key === 'Escape') setExpanded(null) }
    document.addEventListener('pointerdown', pointer)
    document.addEventListener('keydown', keyboard)
    return () => { document.removeEventListener('pointerdown', pointer); document.removeEventListener('keydown', keyboard) }
  }, [open])

  if (job?.state !== 'running') return null
  const phase = jobPhaseLabel(job)
  const eta = jobETA(job)
  const progress = job.total > 0 ? `${job.done}/${job.total}` : ''
  const cancel = async () => {
    setCanceling(true)
    setError('')
    try {
      await api.cancelJob(job.id)
      setJob(current => current?.id === job.id && current.state === 'running' ? { ...current, cancelRequested: true, cancelable: false } : current)
    }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setCanceling(false) }
  }

  return <div className="relative shrink-0" ref={box}>
    <button type="button" aria-label={`后台任务：${phase}${progress ? ` ${progress}` : ''}`} title={`后台任务：${phase}${progress ? ` ${progress}` : ''}${eta ? `，${eta}` : ''}`} aria-expanded={open} aria-controls="global-job-details"
      onClick={() => { setExpanded(open ? null : job.id); setError('') }}
      className="flex h-8 items-center gap-1.5 rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] px-2 text-xs font-medium text-[var(--ink-2)] hover:text-[var(--ink)]">
      <LoaderCircle size={13} className="animate-spin text-[var(--accent)] motion-reduce:animate-none" aria-hidden />
      <span className="hidden max-w-40 truncate min-[1600px]:inline">{job.cancelRequested ? '正在取消' : phase}</span>
      {progress && <span className="tabular-nums">{progress}</span>}
      {eta && <span className="hidden min-[1760px]:inline tabular-nums">{eta}</span>}
    </button>
    {open && <section id="global-job-details" aria-label="同步任务进度" className="fixed top-12 right-3 z-50 mt-2 w-[min(22rem,calc(100vw-1.5rem))] rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] p-3 shadow-[var(--shadow-md)] sm:absolute sm:top-full sm:right-0">
      <div className="flex flex-wrap items-baseline justify-between gap-2 text-xs"><strong>{JOB_TEXT[job.kind] ?? phase}</strong><span className="muted tabular-nums">{phase} {progress}</span></div>
      {(eta || job.cancelRequested) && <p className="muted mb-0 text-xs" role="status">{job.cancelRequested ? '正在取消，等待当前操作退出…' : `本阶段剩余 ${eta}`}</p>}
      {job.total > 0 && <progress aria-label={phase} className="mt-2 block h-1.5 w-full accent-[var(--accent)]" max={job.total} value={Math.min(job.total, job.done)} />}
      {job.current && job.current !== 'stocks' && <p className="muted mb-0 text-xs">{job.current === 'score' ? '重算市场温度与信号' : job.current}</p>}
      {job.log?.length ? <pre className="mt-2 max-h-44 overflow-auto rounded-lg bg-[var(--bg-subtle)] p-2 text-xs whitespace-pre-wrap" aria-label="同步日志">{jobLogView(job.log.slice(-18)).lines.join('\n')}</pre> : <p className="muted mt-2 mb-0 text-xs">等待任务日志…</p>}
      {error && <ErrorState error={error} className="mt-2" />}
      <div className="mt-2 flex justify-end gap-2">
        <a className="btn btn-ghost" href="#/data" onClick={() => setExpanded(null)}>数据同步</a>
        {job.cancelable && <button type="button" className="btn" disabled={canceling} onClick={cancel}>{canceling ? '正在取消…' : '取消任务'}</button>}
      </div>
    </section>}
  </div>
}
