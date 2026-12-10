import type { Conclusion } from '../backtestConclusion'

/** 回测结果第一行的白话结论（data-ux-block="conclusion"）。跑输对照时用 --warn 色直接说。 */
export function BacktestConclusion({ conclusion }: { conclusion: Conclusion | null }) {
  if (!conclusion) return null
  const { text, tone } = conclusion
  const cls = tone === 'lag' ? 'border-[var(--warn)] text-[var(--warn)]' : 'border-[var(--line-strong)] text-[var(--ink)]'
  return (
    <p data-ux-block="conclusion" data-tone={tone} role="status" className={`m-0 rounded-md border px-3 py-2 text-sm font-medium ${cls}`}>
      {text}
    </p>
  )
}
