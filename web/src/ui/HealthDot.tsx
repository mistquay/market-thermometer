import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, type DataHealth, type DataHealthDomain } from '../api'
import { useVisibilityPoll } from '../hooks/useVisibilityPoll'
import { pageHref } from '../navigationModel'
import { HEALTH_STATUS_TEXT, domainReason, groupDomains, healthDot, healthSummary } from '../dataHealthModel'
import { useToast } from './Feedback'

/** 数据健康有变化（例如在数据健康页点了修复）时广播，顶栏状态点立即刷新。 */
export const DATA_HEALTH_EVENT = 'mt:data-health-changed'

export function notifyDataHealthChanged() {
  window.dispatchEvent(new Event(DATA_HEALTH_EVENT))
}

const NORMAL_POLL = 60_000
const FAST_POLL = 5_000
const FAST_WINDOW = 3 * 60_000

/** 发起一键修复，返回给用户看的结果文字；失败时抛出带白话说明的错误。 */
export async function startHealthFix(domain: DataHealthDomain): Promise<string> {
  try {
    const res = await api.fixDataHealth(domain.domain)
    notifyDataHealthChanged()
    return res.message
  } catch (e) {
    throw new Error(e instanceof ApiError ? e.message : `${domain.fix?.label ?? '修复'}没有启动，请稍后再试`)
  }
}

/**
 * V4 顶栏数据状态点（方案 11.3）：绿 / 黄 / 红（仓位建议依赖的数据缺失）/ 蓝（首次初始化中）。
 * 点开列出有问题的数据域、白话原因与影响，每项一个一键修复按钮（≤2 次点击完成修复）。
 * 数据来自 /api/data/health（后端缓存 60 秒），标签页可见时每分钟刷新；修复后 3 分钟内每 5 秒刷新。
 */
export function HealthDot() {
  const [health, setHealth] = useState<DataHealth | null>(null)
  const [failed, setFailed] = useState(false)
  const [open, setOpen] = useState(false)
  const [fixing, setFixing] = useState('')
  const [notes, setNotes] = useState<Record<string, { ok: boolean; text: string }>>({})
  const [fastUntil, setFastUntil] = useState(0)
  const box = useRef<HTMLDivElement>(null)
  const toast = useToast()

  const load = useCallback(async (active: () => boolean = () => true) => {
    try {
      const next = await api.dataHealth()
      if (active()) { setHealth(next); setFailed(false) }
    } catch {
      if (active()) setFailed(true)
    }
  }, [])

  const fast = fastUntil > 0
  useVisibilityPoll(({ active }) => {
    if (fastUntil && Date.now() > fastUntil) setFastUntil(0)
    return load(active)
  }, fast ? FAST_POLL : NORMAL_POLL, { immediate: true, key: fast ? 'fast' : 'normal' })

  useEffect(() => {
    const onChange = () => { setFastUntil(Date.now() + FAST_WINDOW); void load() }
    window.addEventListener(DATA_HEALTH_EVENT, onChange)
    return () => window.removeEventListener(DATA_HEALTH_EVENT, onChange)
  }, [load])

  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') setOpen(false) }
    const onPointer = (event: PointerEvent) => { if (!box.current?.contains(event.target as Node)) setOpen(false) }
    window.addEventListener('keydown', onKey)
    document.addEventListener('pointerdown', onPointer)
    return () => { window.removeEventListener('keydown', onKey); document.removeEventListener('pointerdown', onPointer) }
  }, [open])

  const fix = async (domain: DataHealthDomain) => {
    setFixing(domain.domain)
    try {
      const text = await startHealthFix(domain)
      setNotes((current) => ({ ...current, [domain.domain]: { ok: true, text } }))
      toast.success(text)
    } catch (e) {
      const text = (e as Error).message
      setNotes((current) => ({ ...current, [domain.domain]: { ok: false, text } }))
      toast.warn(text)
    } finally {
      setFixing('')
    }
  }

  const dot = healthDot(health, failed)
  const { problems, syncing } = groupDomains(health?.domains)
  return (
    <div ref={box} className="relative">
      <button type="button" className="topbar-btn" aria-label={dot.label} title={dot.label} aria-expanded={open} aria-haspopup="dialog"
        data-ux-block="health-dot" data-status={dot.status} onClick={() => setOpen((value) => !value)}>
        <span className={`status-dot ${dot.tone}`} aria-hidden />
        <span className="hidden xl:inline">数据</span>
      </button>
      {open && (
        <div role="dialog" aria-label="数据状态" className="topbar-pop right-0 w-[min(380px,calc(100vw-1.5rem))]">
          <div className="mb-2 flex items-center justify-between gap-3">
            <strong className="text-[13px]">数据状态</strong>
            <span className="text-[11px] text-[var(--ink-3)]">
              {health ? (problems.length ? `${problems.length} 项需要处理` : health.initializing ? '首次初始化中' : '全部正常') : failed ? '读取失败' : '读取中…'}
            </span>
          </div>
          {health && problems.length === 0 && <p className="m-0 text-xs text-[var(--ink-2)]">{healthSummary(health)}</p>}
          {failed && !health && <p className="m-0 text-xs text-[var(--ink-2)]">暂时读不到数据状态，稍后会自动重试。</p>}
          {problems.length > 0 && (
            <ul className="m-0 flex max-h-[60vh] list-none flex-col gap-2.5 overflow-y-auto p-0">
              {problems.slice(0, 6).map((domain) => {
                const note = notes[domain.domain]
                const reason = domainReason(domain)
                return (
                  <li key={domain.domain} className="flex items-start gap-2 text-xs">
                    <span className={`status-dot mt-1 ${domain.status}`} aria-hidden />
                    <span className="min-w-0 flex-1">
                      <span className="font-medium text-[var(--ink)]">{domain.label}</span>
                      <span className="text-[var(--ink-3)]"> · {HEALTH_STATUS_TEXT[domain.status]}{domain.latest ? ` · 截至 ${domain.latest}` : ''}</span>
                      {reason && <span className="block text-[11px] text-[var(--ink-2)]">{reason}</span>}
                      {domain.affects.length > 0 && <span className="block text-[11px] text-[var(--ink-3)]">影响：{domain.affects.join('、')}</span>}
                      {note && <span className={`block text-[11px] ${note.ok ? 'text-[var(--ok)]' : 'text-[var(--warn)]'}`} role="status">{note.text}</span>}
                    </span>
                    {domain.fix && (
                      <button type="button" className="btn btn-primary h-7 shrink-0 px-2.5 text-xs" data-ux-block="health-fix"
                        disabled={!!fixing} title={domain.fix.estimate ? `预计${domain.fix.estimate}` : undefined} onClick={() => void fix(domain)}>
                        {fixing === domain.domain ? '启动中…' : domain.fix.label}
                      </button>
                    )}
                  </li>
                )
              })}
            </ul>
          )}
          {problems.length > 6 && <p className="m-0 mt-2 text-[11px] text-[var(--ink-3)]">另有 {problems.length - 6} 项，见数据健康页</p>}
          {syncing.length > 0 && (
            <p className="m-0 mt-2 text-[11px] text-[var(--ink-3)]">正在后台补齐：{syncing.map((domain) => domain.label).join('、')}</p>
          )}
          <a href={pageHref('data')} className="btn btn-ghost mt-3 h-7 w-full justify-center text-xs no-underline" onClick={() => setOpen(false)}>
            打开数据健康页 →
          </a>
        </div>
      )}
    </div>
  )
}
