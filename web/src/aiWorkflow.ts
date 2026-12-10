// P10-C2：AI 场景工作流的前端纯逻辑（可被 node --test 直接导入）。
import type { ResearchDocument } from './ResearchReport'

export type ScreenLevel = { label: string; dot: string; className: string }

const CODE = /^\d{6}$/

/** 从调仓委托中取待买入的 6 位代码（去重、保序）。 */
export function buyCodes(orders: { code: string; side: string }[] | null | undefined): string[] {
  const out: string[] = []
  for (const order of orders ?? []) {
    const code = String(order?.code ?? '').replace(/^(sh|sz|bj)/i, '')
    if (order?.side === 'buy' && CODE.test(code) && !out.includes(code)) out.push(code)
  }
  return out.slice(0, 50)
}

/** 把研究报告文档（标题/元信息/表格/要点）压成纯文本摘要，供回测挑刺评审。 */
export function documentText(doc: ResearchDocument | null | undefined, max = 3800): string {
  if (!doc) return ''
  const lines = [doc.title, ...(doc.meta ?? [])]
  for (const section of doc.sections ?? []) {
    lines.push(`【${section.title}】`)
    for (const p of section.paragraphs ?? []) lines.push(p)
    for (const b of section.bullets ?? []) lines.push(`- ${b}`)
    if (section.table) {
      lines.push(section.table.columns.join(' | '))
      for (const row of section.table.rows.slice(0, 40)) lines.push(row.join(' | '))
    }
  }
  const text = lines.filter(Boolean).join('\n')
  return text.length > max ? `${text.slice(0, max)}…` : text
}

export const SCREEN_LEVELS: Record<'red' | 'yellow' | 'green', ScreenLevel> = {
  red: { label: '高风险', dot: '🔴', className: 'text-[var(--bad)] border-[var(--bad)]' },
  yellow: { label: '需关注', dot: '🟡', className: 'text-[var(--warn)] border-[var(--warn)]' },
  green: { label: '未见规则风险', dot: '🟢', className: 'text-[var(--ok)] border-[var(--ok)]' },
}

export function screenLevel(level: string): ScreenLevel {
  return SCREEN_LEVELS[level as keyof typeof SCREEN_LEVELS] ?? SCREEN_LEVELS.green
}

export const SCREEN_REASON_KINDS: Record<string, string> = {
  st: '风险警示',
  news: '负面新闻',
  announcement: '公告',
  lockup: '限售解禁',
  holder_trade: '股东减持',
  earnings_forecast: '业绩预告',
}

export function reasonKindLabel(kind: string): string {
  return SCREEN_REASON_KINDS[kind] ?? kind
}

/** 把指标对象裁剪为可提交的数值字段（丢弃数组与超长内容）。 */
export function compactMetrics(value: unknown, depth = 0): unknown {
  if (value === null || value === undefined) return null
  if (typeof value === 'number') return Number.isFinite(value) ? Math.round(value * 1e6) / 1e6 : null
  if (typeof value === 'string') return value.length > 200 ? value.slice(0, 200) : value
  if (typeof value === 'boolean') return value
  if (Array.isArray(value) || typeof value !== 'object' || depth > 2) return undefined
  const out: Record<string, unknown> = {}
  for (const [key, v] of Object.entries(value)) {
    const next = compactMetrics(v, depth + 1)
    if (next !== undefined && next !== null) out[key] = next
  }
  return out
}
