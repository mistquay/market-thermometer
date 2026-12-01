import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('echarts build uses the default warning threshold and bounded code-splitting', async () => {
  const config = await readFile(new URL('../vite.config.ts', import.meta.url), 'utf8')
  const chart = await readFile(new URL('./EChart.tsx', import.meta.url), 'utf8')
  assert.doesNotMatch(config, /chunkSizeWarningLimit/)
  assert.match(config, /codeSplitting/)
  assert.match(config, /maxSize: 400_000/)
  assert.match(chart, /from 'echarts\/core'/)
  assert.match(chart, /CanvasRenderer/)
})
