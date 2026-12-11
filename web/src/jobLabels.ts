import type { JobStatus } from './api'

export const JOB_TEXT: Record<string, string> = {
  'sync-core': '极速同步今日核心指标', 'sync-fast': '同步今日数据',
  'daily-maintenance': '证券名称与基金净值维护', sync: '增量同步核心与全市场', backfill: '全量历史回填',
  breadth: '更新市场广度', 'breadth-backfill': '回填全市场日线与广度', funds: '场外基金净值同步',
  crosscheck: '多源交叉核对', gapfill: '补齐个股日线缺口', names: '更新股票与基金名称',
  'ext-backfill': '回填 K 线与估值指标', valuation: '补齐个股估值', fundamentals: '同步财报与现金分红',
  'cn-index-warmup': '补齐境内宽基与估值雷达', 'global-index-warmup': '补齐海外与宏观指数', derived: '本地重算派生指标',
  'init-core': '初始化：核心指标', 'init-names': '初始化：证券清单与名称', 'init-watchlist': '初始化：自选与持仓',
  'init-stocks': '初始化：全市场日线', 'init-valuation': '初始化：个股估值', 'init-fundamentals': '初始化：财报与分红', 'init-derived': '初始化：广度与因子快照',
}

export function jobPhaseLabel(job: JobStatus) {
  switch (job.phase) {
    case 'core': return job.current === 'score' ? '重算市场温度' : '同步核心指标'
    case 'watchlist': return '同步自选与持仓'
    case 'stocks': return '后台个股同步'
    case 'valuation': return '计算个股估值'
    case 'fundamentals': return '同步财报与分红'
    case 'derived': return job.current === 'score' ? '重算市场温度' : '计算本地派生指标'
    default: return JOB_TEXT[job.kind] ?? job.kind
  }
}

export function jobETA(job: JobStatus) {
  const seconds = job.etaSec ?? 0
  if (seconds <= 0 || job.cancelRequested || job.state !== 'running') return ''
  if (seconds >= 3600) return `约 ${Math.floor(seconds / 3600)} 小时 ${Math.floor((seconds % 3600) / 60)} 分`
  if (seconds >= 60) return `约 ${Math.floor(seconds / 60)} 分 ${seconds % 60} 秒`
  return `约 ${seconds} 秒`
}
