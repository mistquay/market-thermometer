import test from 'node:test'
import assert from 'node:assert/strict'
import { missingSummary, splitByData } from './insufficientCopy.ts'

test('splitByData keeps order and separates rows without data', () => {
  const rows = [{ code: '510300', date: '2026-12-09' }, { code: '515080', date: '' }, { code: '588000', date: '2026-12-09' }]
  const { ready, missing } = splitByData(rows, (r) => Boolean(r.date))
  assert.deepEqual(ready.map((r) => r.code), ['510300', '588000'])
  assert.deepEqual(missing.map((r) => r.code), ['515080'])
})

test('missingSummary collapses dash rows into one plain sentence', () => {
  assert.equal(missingSummary([]), '')
  assert.equal(missingSummary(['中证红利', '半导体']), '另有 2 只暂无本地数据：中证红利、半导体')
  assert.equal(missingSummary(['a', 'b', 'c', 'd', 'e'], '个', 3), '另有 5 个暂无本地数据：a、b、c 等')
})
