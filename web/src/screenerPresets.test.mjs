import test from 'node:test'
import assert from 'node:assert/strict'
import { PRESETS, findPreset, fundamentalScope, usesFundamentals } from './screenerPresets.ts'
import { SCREENER_INIT } from './screenerFilters.ts'

test('every built-in preset has a plain name and a one-line description', () => {
  assert.equal(new Set(PRESETS.map((p) => p.id)).size, PRESETS.length)
  for (const p of PRESETS) {
    assert.ok(p.name.length >= 4 && p.name.length <= 14, `${p.id} 名字长度`)
    assert.doesNotMatch(p.name, /GARP|MA200|PE|PB|\(/, `${p.id} 名字不用术语`)
    assert.ok(p.desc.length >= 12, `${p.id} 说明`)
  }
  assert.equal(findPreset('etf-mom').noBacktest, true)
  assert.equal(findPreset('nope'), undefined)
})

test('fundamental scope: dividend yield alone does not need reports; ROE and growth do', () => {
  const dividend = { ...SCREENER_INIT, ...findPreset('dividend-low-vol').patch }
  const garp = { ...SCREENER_INIT, ...findPreset('garp').patch }
  assert.equal(usesFundamentals(dividend), false)
  assert.equal(usesFundamentals(garp), true)
  assert.deepEqual(fundamentalScope(dividend, { covered: 0, total: 5200 }), { kind: 'full' })
  assert.deepEqual(fundamentalScope(garp, { covered: 0, total: 5200 }), { kind: 'missing' })
  assert.deepEqual(fundamentalScope(garp, { covered: 310, total: 5200 }), { kind: 'partial', covered: 310, total: 5200 })
  assert.deepEqual(fundamentalScope(garp, { covered: 5000, total: 5200 }), { kind: 'full' })
  assert.deepEqual(fundamentalScope(garp, undefined), { kind: 'full' })
  assert.deepEqual(fundamentalScope(garp, { covered: 0, total: 0 }), { kind: 'full' })
})
