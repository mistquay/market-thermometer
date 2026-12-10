// 内置选股方案（V13）：白话名字、一句说明与筛选条件。纯数据与纯函数，可在 Node 里直接测试。
// id 与后端 internal/screen/presets.go 一致（信号战绩按 id 记账，卡片按 id 取战绩），由 presets_test.go 锁定。
import type { ScreenerFilter } from './screenerFilters.ts'

export type ScreenerPresetDef = {
  id: string
  /** 白话名字（卡片标题），与后端 screen.Presets[].Label 一致。 */
  name: string
  /** 一句说明：选什么、怎么排、适合谁。 */
  desc: string
  /** 多因子截面回测不支持（ETF），没有回测战绩。 */
  noBacktest?: boolean
  patch: Partial<ScreenerFilter>
}

export const PRESETS: ScreenerPresetDef[] = [
  { id: 'dividend-low-vol', name: '高股息、走势稳', desc: '股息率 ≥3%、近 20 日波动不大，按股息率从高到低，适合想稳稳收分红的人', patch: { divYieldMin: '3', vol20Max: '25', sort: 'divYieldTtm', desc: '1' } },
  { id: 'garp', name: '赚钱多、增长快、还不贵', desc: 'ROE ≥10%、净利润增长 ≥10%、市盈率 25 倍以内、负债率 ≤65%，按利润增速排序', patch: { roeMin: '10', profitYoYMin: '10', peMin: '0', peMax: '25', debtRatioMax: '65', sort: 'profitYoY', desc: '1' } },
  { id: 'big-value', name: '便宜的大公司', desc: '市值 200 亿以上、盈利且市盈率 ≤15 倍，按市盈率从低到高', patch: { kind: 'stock', mvMin: '200', peMin: '0', peMax: '15', pePctMax: '', pbMax: '', aboveMa200: '', sort: 'pe', desc: '0' } },
  { id: 'low-pct', name: '估值在自己 5 年低位', desc: '市值 100 亿以上、市盈率低于自己过去 5 年 80% 的时间，按估值分位从低到高', patch: { kind: 'stock', mvMin: '100', peMin: '0', peMax: '', pePctMax: '20', pbMax: '', aboveMa200: '', sort: 'pePct', desc: '0' } },
  { id: 'ma200-up', name: '大盘股走强', desc: '市值 100 亿以上、股价站上 200 日均线，按近 20 日涨幅从高到低，跟随趋势', patch: { kind: 'stock', mvMin: '100', peMin: '', peMax: '', pePctMax: '', pbMax: '', aboveMa200: '1', sort: 'ret20', desc: '1' } },
  { id: 'deep-pb', name: '股价低于净资产', desc: '市净率 ≤0.8 且盈利、市值 50 亿以上，按市净率从低到高（常见于银行、地产等）', patch: { kind: 'stock', mvMin: '50', peMin: '0', peMax: '', pePctMax: '', pbMin: '0', pbMax: '0.8', aboveMa200: '', sort: 'pb', desc: '0' } },
  { id: 'etf-mom', name: '近期最强的 ETF', desc: '场内 ETF 按近 20 日涨幅从高到低，看资金在追哪些方向', noBacktest: true, patch: { kind: 'fund', mvMin: '', peMin: '', peMax: '', pePctMax: '', pbMin: '', pbMax: '', aboveMa200: '', sort: 'ret20', desc: '1' } },
]

export function findPreset(id: string): ScreenerPresetDef | undefined {
  return PRESETS.find((p) => p.id === id)
}

/** 财报覆盖情况（选股接口的 fundamentalCoverage）。 */
export type FundamentalCoverage = { covered: number; total: number }

export type FundamentalScope =
  /** 不依赖财报，或财报基本覆盖全市场。 */
  | { kind: 'full' }
  /** 一只都没有：结果必然为空，要说清是缺财报而不是条件太严。 */
  | { kind: 'missing' }
  /** 只覆盖一部分：结果只在这些股票里筛。 */
  | { kind: 'partial'; covered: number; total: number }

/** 覆盖率达到这个比例就不再提示范围。 */
const FULL_COVERAGE = 0.9

/**
 * 条件里是否用到了财报字段（ROE、净利润同比、负债率）。
 * 股息率不算：没有财报时由日线除权数据推算现金分红，全市场都有。
 */
export function usesFundamentals(f: Pick<ScreenerFilter, 'roeMin' | 'profitYoYMin' | 'debtRatioMax'>): boolean {
  return Boolean(f.roeMin || f.profitYoYMin || f.debtRatioMax)
}

/**
 * 依赖财报的条件下，结果覆盖的范围。财报默认只同步市值前 300 只与自选、持仓（后台每周一次），
 * 所以“赚钱多、增长快、还不贵”这类方案只在这些股票里筛，要直接写出来。
 */
export function fundamentalScope(f: Parameters<typeof usesFundamentals>[0], coverage: FundamentalCoverage | undefined): FundamentalScope {
  if (!usesFundamentals(f) || !coverage || coverage.total <= 0) return { kind: 'full' }
  if (coverage.covered <= 0) return { kind: 'missing' }
  if (coverage.covered >= coverage.total * FULL_COVERAGE) return { kind: 'full' }
  return { kind: 'partial', covered: coverage.covered, total: coverage.total }
}

/** 财报同步（“数据不足”里的怎么补 · 预计多久）：后台任务只补市值前 300 只与自选、持仓。 */
export const FUNDAMENTALS_SYNC = {
  remedy: '同步财报与分红（后台运行，覆盖市值前 300 只与自选、持仓；之后每周自动更新）',
  eta: '通常几分钟；本地有导入的财报时更快',
} as const
