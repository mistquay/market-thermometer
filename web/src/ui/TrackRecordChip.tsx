import { useEffect, useState } from 'react'
import { api } from '../api'
import type { TrackRecord, TrackRecordKind } from '../api/types'
import { trackRecordView } from './trackRecordModel'
import { multiFactorHref } from '../multiFactor'

type Props = {
  kind: TrackRecordKind
  /** 标的：仓位与择时省略即为沪深300（CN）；选股方案为方案 id；个股为六位代码 */
  subject?: string
  /** 前瞻期（交易日），默认 20 */
  horizon?: 1 | 5 | 20 | 60
  className?: string
}

const TONE_CLASS = {
  warn: 'border-[var(--warn)] text-[var(--warn)]',
  ok: 'border-[var(--line-strong)] text-[var(--ink-2)]',
  muted: 'border-[var(--line)] text-[var(--ink-3)]',
} as const

/** 战绩条的纯展示部分（便于在 Node 里渲染测试）。 */
export function TrackRecordChipView({ data, now = new Date(), className = '' }: { data: TrackRecord; now?: Date; className?: string }) {
  const view = trackRecordView(data, now)
  return (
    <div
      data-ux-block="track-record"
      data-verdict={data.verdict}
      role="note"
      aria-label="信号战绩"
      title={view.title || undefined}
      className={`inline-flex max-w-full flex-wrap items-center gap-x-2 gap-y-0.5 rounded-md border px-2 py-1 text-xs tabular-nums ${TONE_CLASS[view.tone]} ${className}`}
    >
      <span className={view.tone === 'warn' ? 'font-medium' : ''}>{view.backtest}</span>
      <span aria-hidden="true" className="text-[var(--ink-3)]">｜</span>
      <span className={view.tone === 'warn' ? 'text-[var(--ink-2)]' : ''}>{view.live}</span>
      {view.replay && (
        <a href={multiFactorHref(view.replay)} className="text-[var(--accent)] hover:underline" onClick={(e) => e.stopPropagation()}
          title="用同一方案（区间、因子、筛选条件、成本）在多因子回测里重算一遍，可逐期查看选出的股票">复算 ›</a>
      )}
    </div>
  )
}

/** 信号战绩条：回测战绩 ｜ 上线后真实跟踪。跑输基线用 --warn 色直接写出来。 */
export function TrackRecordChip({ kind, subject = '', horizon = 20, className = '' }: Props) {
  const [data, setData] = useState<TrackRecord>()
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    let alive = true
    setFailed(false)
    api.trackRecord(kind, subject, horizon).then(
      (d) => { if (alive) setData(d) },
      () => { if (alive) setFailed(true) },
    )
    return () => { alive = false }
  }, [kind, subject, horizon])
  if (!data) {
    return (
      <div data-ux-block="track-record" aria-label="信号战绩" className={`text-xs text-[var(--ink-3)] ${className}`}>
        {failed ? '战绩暂时读不到，稍后刷新再看' : '正在读取历史战绩…'}
      </div>
    )
  }
  return <TrackRecordChipView data={data} className={className} />
}
