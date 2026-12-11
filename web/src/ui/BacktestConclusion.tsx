import type { ReactNode } from 'react'
import type { Conclusion } from '../backtestConclusion'

/**
 * 回测结果第一行的白话结论（data-ux-block="conclusion"）。跑输对照时用 --warn 色直接说。
 * v4 P12：actions 放在卡片右上角（“AI 挑刺评审”、ⓘ 等小入口）；没有结论（样本不足）时 actions 单独一行靠右，入口不丢。
 */
export function BacktestConclusion({ conclusion, actions }: { conclusion: Conclusion | null; actions?: ReactNode }) {
  if (!conclusion) return actions ? <div className="flex flex-wrap items-center justify-end gap-1">{actions}</div> : null
  const { text, tone } = conclusion
  const cls = tone === 'lag' ? 'border-[var(--warn)] text-[var(--warn)]' : 'border-[var(--line-strong)] text-[var(--ink)]'
  return (
    <div className={`flex flex-wrap items-start gap-x-2 gap-y-1 rounded-md border px-3 py-2 ${cls}`}>
      <p data-ux-block="conclusion" data-tone={tone} role="status" className="m-0 min-w-0 flex-1 text-sm font-medium">
        {text}
      </p>
      {actions && <div className="-my-1 ml-auto flex shrink-0 items-center gap-1 text-[var(--ink-2)]">{actions}</div>}
    </div>
  )
}
