// 共享状态组件（StateViews / Panel / KpiStrip）的纯逻辑，可在 Node 里直接测试。

/** 拼接 class，忽略空值。 */
export function cx(...parts: Array<string | false | null | undefined>): string {
  return parts.filter(Boolean).join(' ')
}

/** 站内 hash 路由，例如 "#/data"。 */
export type HashHref = `#/${string}`

/** 把任意错误值转成一行可读的摘要。 */
export function errorMessage(error: unknown): string {
  if (error instanceof Error) return error.message || error.name
  if (typeof error === 'string') return error
  if (error == null) return ''
  try {
    return String(error)
  } catch {
    return '未知错误'
  }
}

/** 是否真的有错误需要展示：空串、null、undefined、false 都视为无错误。 */
export function hasError(error: unknown): boolean {
  return error !== undefined && error !== null && error !== false && error !== ''
}

/**
 * 空状态 / 面板操作里的链接只允许站内 hash 路由；类型上已限定为 `#/…`，
 * 这里再做一次运行时兜底，防止外部数据拼出 javascript: 等链接。
 * 已登记为 local/safe-external-link 规则的站内链接函数。
 */
export function hashHref(href: string): HashHref {
  return href.startsWith('#/') ? (href as HashHref) : '#/'
}

export type PanelStatus = 'error' | 'loading' | 'empty' | 'ready'

/** 面板显示哪一种状态：错误优先，其次加载中，再次空数据。 */
export function panelStatus({ loading, error, empty }: { loading?: boolean; error?: unknown; empty?: unknown }): PanelStatus {
  if (hasError(error)) return 'error'
  if (loading) return 'loading'
  if (empty) return 'empty'
  return 'ready'
}

/** KPI 数值配色：A 股红涨绿跌（up/down）、美股绿涨红跌（us-up/us-down），以及通用语义色。 */
export type KpiTone = 'up' | 'down' | 'us-up' | 'us-down' | 'ok' | 'warn' | 'bad' | 'muted' | ''

const TONE_CLASS: Record<KpiTone, string> = {
  up: 'up',
  down: 'down',
  'us-up': 'us-up',
  'us-down': 'us-down',
  ok: 'text-[var(--ok)]',
  warn: 'text-[var(--warn)]',
  bad: 'text-[var(--bad)]',
  muted: 'text-[var(--ink-2)]',
  '': '',
}

export function kpiToneClass(tone: KpiTone | undefined): string {
  return tone ? TONE_CLASS[tone] : ''
}

/** 按数值正负给出 A 股涨跌色；|x| < eps 视为持平。 */
export function toneOf(value: number | null | undefined, eps = 0.0005): KpiTone {
  if (value == null || !Number.isFinite(value) || Math.abs(value) < eps) return ''
  return value > 0 ? 'up' : 'down'
}
