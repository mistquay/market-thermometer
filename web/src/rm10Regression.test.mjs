import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'

test('composite alert editor and list label close-only conditions', async () => {
  const source = await readFile(new URL('./PriceAlerts.tsx', import.meta.url), 'utf8')
  assert.match(source, /收盘评估：均线、RSI、估值、温度计档位、因子排名/)
  assert.match(source, /closeCompositeMetrics\.has\(condition\.metric\).*收盘评估/s)
})
