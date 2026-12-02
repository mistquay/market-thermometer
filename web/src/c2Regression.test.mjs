import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('echarts stays in one registered core module to prevent constructor-order regressions', async () => {
  const config = await readFile(new URL('../vite.config.ts', import.meta.url), 'utf8')
  const chart = await readFile(new URL('./EChart.tsx', import.meta.url), 'utf8')
  const registry = await readFile(new URL('./echarts.ts', import.meta.url), 'utf8')
  assert.match(config, /chunkSizeWarningLimit:\s*700/)
  assert.doesNotMatch(config, /codeSplitting/)
  assert.doesNotMatch(chart, /from 'echarts\/(core|charts|components|renderers)'/)
  assert.match(chart, /from '\.\/echarts'/)
  assert.match(registry, /from 'echarts\/core'/)
  assert.match(registry, /CanvasRenderer/)
  assert.match(registry, /echarts\.use\(\[/)
  assert.doesNotMatch(registry, /LegendScrollComponent/)
  assert.doesNotMatch(registry, /AxisPointerComponent/)
})
