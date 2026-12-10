// “数据不足”状态（方案 11.4）里各面板共用的白话文案与纯函数，可在 Node 里直接测试。
// 规范：缺什么用后端返回的 reason；这里只写“影响什么 · 怎么补 · 预计多久”。

/** 全市场个股日线回填：因子研究、市场广度、选股样本池都依赖它。 */
export const FULL_MARKET_BACKFILL = {
  remedy: '回填全市场个股日线（后台运行，可以离开本页；完成后回到这里自动用新数据计算）',
  eta: '首次回填约 4–6 小时（全市场约 5000 只个股逐只拉取），之后每天收盘后增量更新几分钟',
} as const

/**
 * 核心主题 ETF 的日线由“同步今日数据”顺带更新（只给几秒预算，首次常常补不全），
 * 全市场日线回填会一并拉取场内 ETF，所以一键操作仍是回填。
 */
export const THEME_ETF_REMEDY = '回填全市场日线时会一并补齐这些 ETF；「同步今日数据」也会顺带更新，但每次只有几秒，首次常常补不全'

export const FACTOR_RESEARCH_IMPACT = '看不到哪个因子在 A 股真正有效（Rank IC、五分位收益与有效期都需要足够多的股票和月份）'
export const BREADTH_IMPACT = '涨跌家数、站上均线比例只反映少数几只股票，不能代表全市场；温度计的“广度”维度也会缺失'

/**
 * 把列表拆成“有数据”与“没数据”两组：没数据的行不再逐行显示“—”，而是合并成一句“另有 N 只暂无数据”。
 * 保持原有顺序。
 */
export function splitByData<T>(rows: readonly T[], hasData: (row: T) => boolean): { ready: T[]; missing: T[] } {
  const ready: T[] = []
  const missing: T[] = []
  for (const row of rows) (hasData(row) ? ready : missing).push(row)
  return { ready, missing }
}

/** “另有 N 只暂无数据：A、B、C 等”这样的一行汇总；最多列出 limit 个名称。 */
export function missingSummary(names: readonly string[], unit = '只', limit = 4): string {
  if (names.length === 0) return ''
  const shown = names.slice(0, limit).join('、')
  return `另有 ${names.length} ${unit}暂无本地数据：${shown}${names.length > limit ? ' 等' : ''}`
}
