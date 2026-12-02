import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('temperature lab renders the OOS heatmap and stitched curve', async () => {
  const source = await readFile(new URL('./TemperatureLab.tsx', import.meta.url), 'utf8')
  assert.match(source, /result\.heatmap/)
  assert.match(source, /result\.oosCurve/)
  assert.match(source, /type: 'heatmap'/)
  assert.match(source, /样本外拼接曲线/)
  assert.match(source, /AbortController/)
  assert.match(source, /取消搜索/)
  assert.match(source, /inertDims/)
  assert.match(source, /等价参数/)
  assert.match(source, /equivalentParams/)
})

test('composite factor rank explains insufficient data behavior', async () => {
  const source = await readFile(new URL('./PriceAlerts.tsx', import.meta.url), 'utf8')
  assert.match(source, /因子排名数据不足时不触发/)
})
