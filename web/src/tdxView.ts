// T2/T1：通达信资金流 / 盘中异动 / 涨跌排行 / 板块标签展示的纯函数。
// 无 DOM / 网络依赖，node --test 行为测试见 tdxView.test.mjs。

// 金额缩写（单位元）：≥1e8 → 亿、≥1e4 → 万（1 位小数），其余整数元；保留符号，无效值 → '—'。
export function flowAmount(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return '—'
  const abs = Math.abs(value)
  if (abs >= 1e8) return `${(value / 1e8).toFixed(1)} 亿`
  if (abs >= 1e4) return `${(value / 1e4).toFixed(1)} 万`
  return String(Math.round(value))
}

// 正负着色沿用项目涨跌配色（up/down 类，CSS 变量 --cn-up/--cn-down）；0 与无效值不着色。
export function flowSignClass(value: number | null | undefined): '' | 'up' | 'down' {
  if (value == null || !Number.isFinite(value) || value === 0) return ''
  return value > 0 ? 'up' : 'down'
}

// asOf（Unix 毫秒）→ 北京时间 HH:mm:ss；无效或非正数 → '—'。
export function beijingTimeLabel(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return '—'
  return new Date(ms + 8 * 3600 * 1000).toISOString().slice(11, 19)
}

// A 股交易时段（北京时间工作日 09:30–11:30、13:00–15:00，含起点不含终点）。
// 前端无交易日历，节假日按工作日保守判断；后端非交易时段缓存 30 分钟，轮询只命中缓存。
export function inCnTradingSession(nowMs: number | null | undefined): boolean {
  if (nowMs == null || !Number.isFinite(nowMs)) return false
  const d = new Date(nowMs + 8 * 3600 * 1000)
  const day = d.getUTCDay()
  if (day === 0 || day === 6) return false
  const minutes = d.getUTCHours() * 60 + d.getUTCMinutes()
  return (minutes >= 570 && minutes < 690) || (minutes >= 780 && minutes < 900)
}

// 只在交易时段且页面可见时自动刷新。
export function shouldAutoRefresh(nowMs: number | null | undefined, hidden: boolean): boolean {
  return !hidden && inCnTradingSession(nowMs)
}

// 涨跌排行数值：量比为比值（2 位小数），其余榜单为百分比（2 位小数 + %）。
export function topBoardValueText(type: string, value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return '—'
  return type === 'volumeRatio' ? value.toFixed(2) : `${value.toFixed(2)}%`
}

// 概念标签「+N」截断：最多显示 max 个，超出部分汇总为 +N（悬停列出全部）。
export function splitBoardTags(names: string[], max = 5): { visible: string[]; extraCount: number; extraLabel: string; extraTitle: string } {
  const list: string[] = Array.isArray(names) ? names : []
  const visible = list.slice(0, max)
  const extra = list.slice(max)
  return { visible, extraCount: extra.length, extraLabel: extra.length > 0 ? `+${extra.length}` : '', extraTitle: extra.join('、') }
}

// 行业来源中文映射（holdings[].industrySource）。
export function industrySourceLabel(source: string | undefined): string {
  const labels: Record<string, string> = { tdx: '通达信', etf: '行业 ETF', none: '未映射' }
  return labels[source as string] ?? '—'
}

// 基准收益来源中文映射（items[].benchmarkReturnSource）。
export function benchmarkSourceLabel(source: string | undefined): string {
  const labels: Record<string, string> = { etf: '行业 ETF', tdx_members: '成分等权', benchmark: '整体基准' }
  return labels[source as string] ?? '—'
}