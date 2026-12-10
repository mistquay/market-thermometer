// 信号战绩总览（V14，“策略与战绩”第一屏）的文案逻辑：纯函数，可在 Node 里直接测试。
// 规则（方案第 4、10 节）：回测与上线分开写；跑输基线直接说；样本不足写“已累计 N 次”，不用 0 或“—”冒充比率。
import type { TrackOverview, TrackOverviewRow, TrackTier } from '../../api/types'

export const TIER_META: Record<TrackTier, { label: string; tone: 'ok' | 'warn' | 'muted'; hint: string }> = {
  trust: { label: '值得信', tone: 'ok', hint: '回测（如有）和上线以来的真实跟踪都跑赢，且上线样本已经够多' },
  watch: { label: '待观察', tone: 'muted', hint: '没有跑输的证据，但上线样本还不够，先别重仓依赖' },
  avoid: { label: '不建议参考', tone: 'warn', hint: '回测或上线战绩跑输基线，照着做大概率不如简单办法' },
}

export const TIER_ORDER: TrackTier[] = ['trust', 'watch', 'avoid']

function pct(value: number, digits = 1, signed = true): string {
  const v = value * 100
  const s = Math.abs(v).toFixed(digits)
  if (Number(s) === 0) return `${(0).toFixed(digits)}%`
  return `${signed ? (v > 0 ? '+' : '−') : v < 0 ? '−' : ''}${s}%`
}

function group(n: number): string {
  return n.toLocaleString('zh-CN')
}

export type OverviewCell = { text: string; sub?: string; tone?: 'up' | 'down' | 'warn' | 'muted' }

function unavailable(side: 'backtest' | 'live', liveCount: number): OverviewCell {
  if (side === 'backtest') return { text: '无回测', tone: 'muted' }
  return { text: liveCount === 0 ? '未开始' : '样本不足', tone: 'muted' }
}

/** 样本数格子：回测写区间单位，上线写已到期 / 已累计。 */
export function samplesCell(row: TrackOverviewRow, side: 'backtest' | 'live', minSamples = 30): OverviewCell {
  const stats = row[side]
  if (side === 'live') {
    if (row.liveCount === 0) return { text: '未开始', sub: '收盘后开始自动记录', tone: 'muted' }
    return { text: `已累计 ${group(row.liveCount)} 次`, sub: stats.available ? `${group(stats.samples)} 次已到期` : `满 ${minSamples} 次到期后给出比率` }
  }
  if (!stats.available) return { text: '无回测', sub: stats.note, tone: 'muted' }
  const span = stats.from && stats.to ? `${stats.from.slice(0, 4)}–${stats.to.slice(0, 4)}` : ''
  return { text: `${group(stats.samples)} ${stats.sampleOf}`, sub: span }
}

export function hitCell(row: TrackOverviewRow, side: 'backtest' | 'live'): OverviewCell {
  const stats = row[side]
  if (!stats.available) return unavailable(side, row.liveCount)
  if (stats.hitRate == null) return { text: '不适用', sub: '这类信号没有方向', tone: 'muted' }
  return { text: pct(stats.hitRate, 0, false), tone: stats.hitRate < 0.5 ? 'warn' : undefined }
}

export function excessCell(row: TrackOverviewRow, side: 'backtest' | 'live'): OverviewCell {
  const stats = row[side]
  if (!stats.available) return unavailable(side, row.liveCount)
  if (stats.excess == null) return { text: '算不出', sub: stats.excessOf, tone: 'muted' }
  return { text: pct(stats.excess), sub: stats.excessOf, tone: stats.excess < 0 ? 'down' : 'up' }
}

export function maxDDCell(row: TrackOverviewRow, side: 'backtest' | 'live'): OverviewCell {
  const stats = row[side]
  if (!stats.available) return unavailable(side, row.liveCount)
  if (stats.maxDD == null) return { text: '算不出', sub: stats.maxDDOf, tone: 'muted' }
  return { text: pct(stats.maxDD), sub: stats.maxDDOf }
}

/** 回测和上线都还没有数据时，整行合成一句话说明（不重复四列“无回测 / 未开始”）。不是这种情况返回空串。 */
export function emptyRowText(row: TrackOverviewRow): string {
  if (row.backtest.available || row.live.available) return ''
  const live = row.liveCount === 0 ? '收盘后开始自动记录' : `已累计 ${row.liveCount} 次，样本不足`
  return `回测：${row.backtest.note ?? '暂无'}。上线：${live}。`
}

/** 页首一句话结论：先说分档分布，再点名最要紧的一条（首页仓位建议跑输基线时直接说）。 */
export function overviewHeadline(data: TrackOverview): string {
  const total = data.rows.length
  if (total === 0) return '还没有可统计的信号'
  const parts = TIER_ORDER.filter((tier) => data.counts[tier] > 0).map((tier) => `${data.counts[tier]} 类${TIER_META[tier].label}`)
  return `${total} 类信号里：${parts.join('、')}（看 ${data.horizon} 个交易日后的表现）`
}

/** 仓位建议这一行的白话结论（首页的仓位建议能不能信）。 */
export function positionVerdictText(data: TrackOverview): string {
  const row = data.rows.find((item) => item.kind === 'position')
  if (!row) return ''
  const bt = row.backtest
  if (!bt.available || bt.excess == null) return `首页仓位建议：${bt.note ?? '暂时没有回测'}`
  const base = bt.excessOf.replace(/^年化，对/, '')
  const span = bt.from && bt.to ? `${bt.from.slice(0, 4)}–${bt.to.slice(0, 4)} ` : ''
  const points = `${Math.abs(bt.excess * 100).toFixed(1)} 个百分点`
  return bt.excess < 0
    ? `首页仓位建议的规则 ${span}回测年化跑输「${base}」${points}，不建议照着加减仓`
    : `首页仓位建议的规则 ${span}回测年化跑赢「${base}」${points}`
}

/** 选股方案的行按分档再按回测超额排序；其他组保持后端顺序（仓位、择时在最前）。 */
export function sortRows(rows: TrackOverviewRow[]): TrackOverviewRow[] {
  const rank = (row: TrackOverviewRow) => TIER_ORDER.indexOf(row.tier)
  const groups: TrackOverviewRow['group'][] = ['market', 'screener', 'event']
  return groups.flatMap((key) => {
    const items = rows.filter((row) => row.group === key)
    if (key !== 'screener') return items
    return [...items].sort((a, b) => rank(a) - rank(b) || (b.backtest.excess ?? -Infinity) - (a.backtest.excess ?? -Infinity))
  })
}

export const GROUP_LABEL: Record<TrackOverviewRow['group'], string> = { market: '大盘', screener: '选股方案', event: '个股事件' }

/** 正式信号为 0 时的白话原因。 */
export function zeroSignalReason(degradedDays: number): string {
  if (degradedDays > 0) {
    return `一次正式信号都没有，主要因为有 ${degradedDays.toLocaleString('zh-CN')} 个交易日缺数据（例如市场广度未回填）：缺数据的日子状态机不武装、不触发。补齐数据后会自动重算。`
  }
  return '历史上还没有触发过正式信号：这套规则设计上每年只有 1–3 次，冷清的年份可能一次都没有。'
}

