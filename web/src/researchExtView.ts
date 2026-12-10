// P10-A3：看盘页「筹码 / 研报 / 互动 / 龙虎榜 / 公告」展示用纯函数（无 DOM / 网络依赖），测试见 researchExtView.test.mjs。
import type { CYQData, ResearchConsensus, ResearchPart } from './api'

export const RESEARCH_TABS: { key: 'cyq' | 'reports' | 'qa' | 'lhb' | 'announcements'; label: string }[] = [
  { key: 'cyq', label: '筹码' },
  { key: 'reports', label: '研报' },
  { key: 'qa', label: '互动' },
  { key: 'lhb', label: '龙虎榜' },
  { key: 'announcements', label: '公告' },
]

// 外链只放行 http/https 绝对地址；其余（javascript:、data:、相对地址）返回空串，不渲染链接。
export function safeHref(raw: string | null | undefined): string {
  if (typeof raw !== 'string' || !raw) return ''
  try {
    const u = new URL(raw)
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.href : ''
  } catch {
    return ''
  }
}

export function pct(value: number | null | undefined, digits = 1): string {
  if (value == null || !Number.isFinite(value)) return '—'
  return `${(value * 100).toFixed(digits)}%`
}

export function price(value: number | null | undefined, digits = 2): string {
  if (value == null || !Number.isFinite(value)) return '—'
  return value.toFixed(digits)
}

// 金额（元）→ 万 / 亿缩写，保留符号。
export function yuan(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return '—'
  const abs = Math.abs(value)
  if (abs >= 1e8) return `${(value / 1e8).toFixed(2)} 亿`
  if (abs >= 1e4) return `${(value / 1e4).toFixed(1)} 万`
  return String(Math.round(value))
}

// 筹码关键指标行（标签, 值）。
export function cyqRows(cyq: CYQData | null | undefined): [string, string][] {
  if (!cyq) return []
  return [
    ['获利比例', pct(cyq.profitRatio)],
    ['平均成本', price(cyq.avgCost)],
    ['现价（前复权）', price(cyq.price)],
    ['70% 成本区间', `${price(cyq.cost70Low)}–${price(cyq.cost70High)}`],
    ['70% 集中度', pct(cyq.concentration70, 2)],
    ['90% 成本区间', `${price(cyq.cost90Low)}–${price(cyq.cost90High)}`],
    ['90% 集中度', pct(cyq.concentration90, 2)],
    ['筹码峰', price(cyq.peakPrice)],
  ]
}

// 分布桶 → 横向条形宽度百分比（相对最大桶），价格从高到低排列，最多 maxRows 行。
export function cyqBars(cyq: CYQData | null | undefined, maxRows = 24): { price: number; weight: number; width: number; profit: boolean }[] {
  const buckets = cyq?.buckets ?? []
  if (!buckets.length) return []
  const step = Math.max(1, Math.ceil(buckets.length / maxRows))
  const merged: { price: number; weight: number }[] = []
  for (let i = 0; i < buckets.length; i += step) {
    const group = buckets.slice(i, i + step)
    const weight = group.reduce((s, b) => s + b.weight, 0)
    const center = weight > 0 ? group.reduce((s, b) => s + b.price * b.weight, 0) / weight : group[0].price
    merged.push({ price: center, weight })
  }
  const top = Math.max(...merged.map((b) => b.weight)) || 1
  return merged.reverse().map((b) => ({ price: b.price, weight: b.weight, width: Math.round((b.weight / top) * 100), profit: cyq!.price != null && b.price <= cyq!.price }))
}

export function consensusText(consensus: ResearchConsensus | null | undefined): string {
  if (!consensus?.years?.length) return ''
  const parts = consensus.years.slice(0, 3).map((y) => `${y.year} EPS ${y.eps.toFixed(2)}（${y.orgs} 家）`)
  return `近 ${consensus.windowDays} 天 ${consensus.orgs} 家机构一致预期：${parts.join('；')}${consensus.caution ? '（覆盖机构少于 3 家，谨慎参考）' : ''}`
}

export function partError(part: ResearchPart | null | undefined): string {
  if (!part) return '未请求'
  if (part.available) return ''
  return part.error || '数据不可用'
}
