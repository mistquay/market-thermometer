import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('temperature lab renders the OOS heatmap and stitched curve', async () => {
  const source = await readFile(new URL('./TemperatureLab.tsx', import.meta.url), 'utf8')
  assert.match(source, /result\?\.heatmap/)
  assert.match(source, /result\?\.oosCurve/)
  assert.match(source, /type: 'heatmap'/)
  assert.match(source, /样本外拼接曲线/)
  assert.match(source, /最后一个完整测试窗截至/)
  assert.match(source, /legend: \{ top: 0/)
  assert.match(source, /grid: \{ top: 52/)
  assert.match(source, /visualMap: \{[^}]*precision: 2/)
  assert.match(source, /样本外拼接曲线[\s\S]*最后一个完整测试窗截至/)
  assert.match(source, /result\?\.lastCompleteTestTo/)
  assert.match(source, /AbortController/)
  assert.match(source, /取消搜索/)
  assert.match(source, /inertDims/)
  assert.match(source, /等价参数/)
  assert.match(source, /equivalentParams/)
  assert.match(source, /values\.cheapBelow/)
  assert.match(source, /values\.expensiveAbove/)
  assert.match(source, /values\.emaSpan/)
})

test('composite factor rank explains insufficient data behavior', async () => {
  const source = await readFile(new URL('./PriceAlerts.tsx', import.meta.url), 'utf8')
  assert.match(source, /无当日截面排名时不触发/)
  // 指标选项改由 compositeConditions.mjs 的 metricOptions 按标的类别过滤，并标注不适用的旧指标
  const row = await readFile(new URL('./CompositeConditionRow.tsx', import.meta.url), 'utf8')
  assert.match(row, /metricOptions\(condition\)/)
  const meta = await readFile(new URL('./compositeConditions.mjs', import.meta.url), 'utf8')
  assert.match(meta, /不适用于此标的/)
  assert.match(source, /综合因子排名条件不适用于此标的/)
})
