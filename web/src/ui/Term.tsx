import type { ReactNode } from 'react'
import { glossary, LABEL_TERMS, type GlossaryKey } from '../glossary'

/** 带白话解释的术语：虚线下划线，悬停（或键盘聚焦）显示解释。 */
export function Term({ k, children }: { k: GlossaryKey; children: ReactNode }) {
  const text = glossary(k)
  return (
    <span title={text} aria-label={`${typeof children === 'string' ? children : ''}：${text}`} tabIndex={0}
      className="cursor-help underline decoration-dotted decoration-[var(--ink-3)] underline-offset-2">
      {children}
    </span>
  )
}

/** 已有的指标标签：有对应术语时带解释，否则原样输出。 */
export function TermLabel({ label }: { label: string }) {
  const k = LABEL_TERMS[label]
  return k ? <Term k={k}>{label}</Term> : <>{label}</>
}
