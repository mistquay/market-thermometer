// Q-LINK 纯逻辑：K 线可见日期区间 → 估值图 dataZoom 索引；十字光标日期 → 估值图索引。
// 日期数组按升序（YYYY-MM-DD 字符串可直接比较）。

// valuationZoomRange 返回估值图的 startValue/endValue（索引）。
// 区间超出估值图范围时裁剪到边界；完全不重叠（含落在交易日空隙）时返回 null，调用方保持原缩放。
export function valuationZoomRange(visible, dates) {
  if (!visible || !Array.isArray(dates) || dates.length === 0) return null
  const { from, to } = visible
  if (typeof from !== 'string' || typeof to !== 'string' || from > to) return null
  // 第一个 >= from 的索引
  let lo = 0
  let hi = dates.length
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (dates[mid] < from) lo = mid + 1
    else hi = mid
  }
  const start = lo
  // 最后一个 <= to 的索引
  lo = 0
  hi = dates.length
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (dates[mid] <= to) lo = mid + 1
    else hi = mid
  }
  const end = lo - 1
  if (start > end) return null
  return { startValue: start, endValue: end }
}

// valuationCrosshairIndex 精确匹配日期索引；不存在（含早于/晚于估值图范围）返回 null，调用方隐藏提示。
export function valuationCrosshairIndex(date, dates) {
  if (!date || !Array.isArray(dates)) return null
  let lo = 0
  let hi = dates.length - 1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if (dates[mid] === date) return mid
    if (dates[mid] < date) lo = mid + 1
    else hi = mid - 1
  }
  return null
}
