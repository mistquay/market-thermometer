// T2/T1：通达信资金流 / 盘中异动 / 涨跌排行 / 板块标签展示的纯函数。
// 无 DOM / 网络依赖，node --test 行为测试见 tdxView.test.mjs。

// 金额缩写（单位元）：≥1e8 → 亿、≥1e4 → 万（1 位小数），其余整数元；保留符号，无效值 → '—'。
export function flowAmount(value) {
  if (value == null || !Number.isFinite(value)) return '—'
  const abs = Math.abs(value)
  if (abs >= 1e8) return `${(value / 1e8).toFixed(1)} 亿`
  if (abs >= 1e4) return `${(value / 1e4).toFixed(1)} 万`
  return String(Math.round(value))
}

// 正负着色沿用项目涨跌配色（up/down 类，CSS 变量 --cn-up/--cn-down）；0 与无效值不着色。
export function flowSignClass(value) {
  if (value == null || !Number.isFinite(value) || value === 0) return ''
  return value > 0 ? 'up' : 'down'
}

// asOf（Unix 毫秒）→ 北京时间 HH:mm:ss；无效或非正数 → '—'。
export function beijingTimeLabel(ms) {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return '—'
  return new Date(ms + 8 * 3600 * 1000).toISOString().slice(11, 19)
}

// A 股交易时段（北京时间工作日 09:30–11:30、13:00–15:00，含起点不含终点）。
// 前端无交易日历，节假日按工作日保守判断；后端非交易时段缓存 30 分钟，轮询只命中缓存。
export function inCnTradingSession(nowMs) {
  if (nowMs == null || !Number.isFinite(nowMs)) return false
  const d = new Date(nowMs + 8 * 3600 * 1000)
  const day = d.getUTCDay()
  if (day === 0 || day === 6) return false
  const minutes = d.getUTCHours() * 60 + d.getUTCMinutes()
  return (minutes >= 570 && minutes < 690) || (minutes >= 780 && minutes < 900)
}

// 只在交易时段且页面可见时自动刷新。
export function shouldAutoRefresh(nowMs, hidden) {
  return !hidden && inCnTradingSession(nowMs)
}

// 涨跌排行数值：量比为比值（2 位小数），其余榜单为百分比（2 位小数 + %）。
export function topBoardValueText(type, value) {
  if (value == null || !Number.isFinite(value)) return '—'
  return type === 'volumeRatio' ? value.toFixed(2) : `${value.toFixed(2)}%`
}