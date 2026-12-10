import assert from 'node:assert/strict'
import test from 'node:test'
import config from '../vite.config.ts'

// ECharts 需保持单一分块：历史上的内部 code splitting 会打乱 echarts 模块的构造顺序（见 AGENTS.md 完整门禁）。
test('build keeps ECharts in one chunk: no manual chunking or code splitting is configured', () => {
  const build = config.build ?? {}
  assert.equal(build.outDir, '../internal/webui/dist')
  assert.ok(build.chunkSizeWarningLimit >= 700, 'the single ECharts chunk (~655 kB) must not trigger a build warning')
  for (const key of ['rollupOptions', 'rolldownOptions']) {
    const output = build[key]?.output
    for (const out of [output].flat().filter(Boolean)) {
      assert.equal(out.manualChunks, undefined, `${key}.output.manualChunks`)
      assert.equal(out.advancedChunks, undefined, `${key}.output.advancedChunks`)
      assert.equal(out.codeSplitting, undefined, `${key}.output.codeSplitting`)
    }
  }
})
