import { useEffect, useRef, useState } from 'react'
import { api, type FreshnessReport } from '../api'
import { useVisibilityPoll } from '../hooks/useVisibilityPoll'
import { pageHref } from '../navigationModel'
import { dataDotLabel, dataDotStatus } from '../topBarModel'

const STATUS_TEXT = { missing: '缺失', lagging: '滞后', partial: '覆盖不全' } as const

/**
 * V7 顶栏数据状态点（过渡版）：绿 / 黄 / 红，点开列出有问题的数据域，并给出处理入口。
 * 数据来自 /api/data/freshness，每 5 分钟（标签页可见时）刷新一次。
 * V4 的 HealthDot（/api/data/health + 一键修复）合入后整体替换本组件，顶栏位置与 data-ux-block="health-dot" 标记保持不变。
 */
export function DataStatusDot() {
  const [domains, setDomains] = useState<FreshnessReport['domains'] | null>(null)
  const [failed, setFailed] = useState(false)
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)

  useVisibilityPoll(async ({ active }) => {
    try {
      const report = await api.dataFreshness()
      if (active()) { setDomains(report.domains); setFailed(false) }
    } catch {
      if (active()) setFailed(true)
    }
  }, 5 * 60_000, { immediate: true })

  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') setOpen(false) }
    const onPointer = (event: PointerEvent) => { if (!box.current?.contains(event.target as Node)) setOpen(false) }
    window.addEventListener('keydown', onKey)
    document.addEventListener('pointerdown', onPointer)
    return () => { window.removeEventListener('keydown', onKey); document.removeEventListener('pointerdown', onPointer) }
  }, [open])

  const { status, issues } = dataDotStatus(domains)
  const label = failed && !domains ? '数据状态：读取失败' : domains ? dataDotLabel(status, issues.length) : '数据状态：读取中'
  const tone = failed && !domains ? 'missing' : domains ? status : 'pending'
  return (
    <div ref={box} className="relative">
      <button type="button" className="topbar-btn" aria-label={label} title={label} aria-expanded={open} aria-haspopup="dialog"
        data-ux-block="health-dot" data-status={domains ? status : undefined} onClick={() => setOpen((value) => !value)}>
        <span className={`status-dot ${tone}`} aria-hidden />
        <span className="hidden xl:inline">数据</span>
      </button>
      {open && (
        <div role="dialog" aria-label="数据状态" className="topbar-pop right-0 w-[min(340px,calc(100vw-1.5rem))]">
          <div className="mb-2 flex items-center justify-between gap-3">
            <strong className="text-[13px]">数据状态</strong>
            <span className="text-[11px] text-[var(--ink-3)]">{domains ? (issues.length ? `${issues.length} 项需要处理` : '全部正常') : failed ? '读取失败' : '读取中…'}</span>
          </div>
          {domains && issues.length === 0 && <p className="m-0 text-xs text-[var(--ink-2)]">各数据域都在预期日期内。</p>}
          {issues.length > 0 && (
            <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
              {issues.slice(0, 8).map((domain) => (
                <li key={domain.key} className="flex items-start gap-2 text-xs">
                  <span className={`status-dot mt-1 ${domain.status === 'missing' ? 'missing' : 'stale'}`} aria-hidden />
                  <span className="min-w-0 flex-1">
                    <span className="font-medium text-[var(--ink)]">{domain.name}</span>
                    <span className="text-[var(--ink-3)]"> · {STATUS_TEXT[domain.status as keyof typeof STATUS_TEXT]}{domain.latest ? ` · 截至 ${domain.latest}` : ''}</span>
                    {domain.detail && <span className="block text-[11px] text-[var(--ink-3)]">{domain.detail}</span>}
                  </span>
                </li>
              ))}
            </ul>
          )}
          <a href={pageHref('data')} className="btn btn-ghost mt-3 h-7 w-full justify-center text-xs no-underline" onClick={() => setOpen(false)}>
            去数据同步页处理 →
          </a>
        </div>
      )}
    </div>
  )
}
