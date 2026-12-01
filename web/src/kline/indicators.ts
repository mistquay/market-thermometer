export type IndicatorValue = number | null

export function sma(values: IndicatorValue[], period: number): IndicatorValue[] {
  let total = 0
  let missing = 0
  const valid = (x: IndicatorValue): x is number => x !== null && Number.isFinite(x)
  return values.map((value, i) => {
    if (valid(value)) total += value
    else missing++
    if (i >= period) {
      const old = values[i - period]
      if (valid(old)) total -= old
      else missing--
    }
    return i >= period - 1 && missing === 0 ? total / period : null
  })
}

function ema(values: IndicatorValue[], period: number): IndicatorValue[] {
  const alpha = 2 / (period + 1)
  let previous: IndicatorValue = null
  return values.map((value) => {
    if (value === null || !Number.isFinite(value)) return null
    previous = previous === null ? value : alpha * value + (1 - alpha) * previous
    return previous
  })
}

export function macd(closes: number[]) {
  const fast = ema(closes, 12)
  const slow = ema(closes, 26)
  const dif = fast.map((value, i) => value === null ? null : value - slow[i]!)
  const dea = ema(dif, 9)
  const bars = dif.map((value, i) => value === null ? null : 2 * (value - dea[i]!))
  return { dif, dea, bars }
}

export function rsi(closes: number[], period: number): IndicatorValue[] {
  let previous: IndicatorValue = null
  let gain = 0, loss = 0, count = 0
  return closes.map((value) => {
    if (!Number.isFinite(value)) {
      previous = null
      gain = 0
      loss = 0
      count = 0
      return null
    }
    if (previous === null) { previous = value; return null }
    const change = value - previous
    previous = value
    count++
    const up = Math.max(change, 0), down = Math.max(-change, 0)
    gain = count <= period ? gain + up / period : (gain * (period - 1) + up) / period
    loss = count <= period ? loss + down / period : (loss * (period - 1) + down) / period
    if (count < period) return null
    return loss === 0 ? (gain === 0 ? 50 : 100) : 100 - 100 / (1 + gain / loss)
  })
}

export function kdj(closes: number[], highs: IndicatorValue[] | null, lows: IndicatorValue[] | null, period = 9) {
  const k: IndicatorValue[] = [], d: IndicatorValue[] = [], j: IndicatorValue[] = []
  let pk = 50, pd = 50
  for (let i = 0; i < closes.length; i++) {
    let high = -Infinity, low = Infinity
    if (i >= period - 1) {
      for (let p = i + 1 - period; p <= i; p++) {
        const close = closes[p], h = highs?.[p], l = lows?.[p]
        high = Math.max(high, h != null && Number.isFinite(h) && h > 0 ? h : close)
        low = Math.min(low, l != null && Number.isFinite(l) && l > 0 ? l : close)
        if (!Number.isFinite(close)) { high = NaN; break }
      }
    }
    if (!Number.isFinite(high) || !Number.isFinite(low)) { k.push(null); d.push(null); j.push(null); continue }
    const rsv = high > low ? (closes[i] - low) / (high - low) * 100 : 50
    pk = 2 / 3 * pk + rsv / 3
    pd = 2 / 3 * pd + pk / 3
    k.push(pk); d.push(pd); j.push(3 * pk - 2 * pd)
  }
  return { k, d, j }
}

export function boll(closes: number[], period = 20) {
  const mid = sma(closes, period)
  const upper: IndicatorValue[] = [], lower: IndicatorValue[] = []
  mid.forEach((mean, i) => {
    if (mean === null) { upper.push(null); lower.push(null); return }
    let sum = 0
    for (let p = i + 1 - period; p <= i; p++) sum += (closes[p] - mean) ** 2
    const width = 2 * Math.sqrt(sum / period)
    upper.push(mean + width); lower.push(mean - width)
  })
  return { mid, upper, lower }
}

/** Rebase the benchmark to the target price at the first shared date. */
export function compareCloses(dates: string[], closes: number[], benchmark: Record<string, number>): IndicatorValue[] {
  let scale: number | null = null
  return dates.map((date, i) => {
    const price = benchmark[date]
    if (!Number.isFinite(price) || price <= 0 || !Number.isFinite(closes[i]) || closes[i] <= 0) return null
    scale ??= closes[i] / price
    return price * scale
  })
}
