// V8 行业热力的布局（方案 7.3）：squarified treemap（Bruls、Huizing、van Wijk 2000）的纯函数实现，
// 只算矩形，渲染交给 CSS 绝对定位，不注册 ECharts Treemap（保持 ECharts 单分块体积不增长）。

export type SquarifyItem<T> = { weight: number; item: T }
export type SquarifyRect<T> = { x: number; y: number; w: number; h: number; item: T }

/** 一行（或一列）里最差的长宽比：越接近 1 越方。 */
function worst(row: number[], side: number): number {
  if (row.length === 0 || side <= 0) return Infinity
  let sum = 0
  let max = -Infinity
  let min = Infinity
  for (const a of row) {
    sum += a
    if (a > max) max = a
    if (a < min) min = a
  }
  const s2 = side * side
  const sum2 = sum * sum
  return Math.max((s2 * max) / sum2, sum2 / (s2 * min))
}

/**
 * 把一组权重铺进 width × height 的矩形。权重 ≤0 或非有限的项被忽略；结果按输入的权重从大到小排列。
 * 所有矩形面积与权重成正比，且恰好铺满（浮点误差内）。
 */
export function squarify<T>(items: SquarifyItem<T>[], width: number, height: number): SquarifyRect<T>[] {
  const valid = items.filter((it) => Number.isFinite(it.weight) && it.weight > 0).sort((a, b) => b.weight - a.weight)
  if (valid.length === 0 || !(width > 0) || !(height > 0)) return []
  const total = valid.reduce((s, it) => s + it.weight, 0)
  const scale = (width * height) / total
  const areas = valid.map((it) => it.weight * scale)
  const out: SquarifyRect<T>[] = []
  let x = 0
  let y = 0
  let w = width
  let h = height
  let i = 0
  while (i < areas.length) {
    const side = Math.min(w, h)
    const row: number[] = [areas[i]]
    let j = i + 1
    while (j < areas.length && worst([...row, areas[j]], side) <= worst(row, side)) {
      row.push(areas[j])
      j++
    }
    const rowSum = row.reduce((s, a) => s + a, 0)
    if (w >= h) {
      // 竖着放一列：列宽 = 面积和 ÷ 高。
      const colW = rowSum / h
      let cy = y
      for (let k = 0; k < row.length; k++) {
        const rh = row[k] / colW
        out.push({ x, y: cy, w: colW, h: rh, item: valid[i + k].item })
        cy += rh
      }
      x += colW
      w -= colW
    } else {
      const rowH = rowSum / w
      let cx = x
      for (let k = 0; k < row.length; k++) {
        const rw = row[k] / rowH
        out.push({ x: cx, y, w: rw, h: rowH, item: valid[i + k].item })
        cx += rw
      }
      y += rowH
      h -= rowH
    }
    i = j
  }
  return out
}
