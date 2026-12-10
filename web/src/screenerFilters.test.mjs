import assert from 'node:assert/strict'
import test from 'node:test'
import {
  SCREENER_DEFAULT_TOP_N, SCREENER_INIT, SCREENER_SESSION_KEY, clampTopN, cleanScreenerFilter, clearScreenerSession,
  customConditionCount, isDefaultScreenerFilter, readScreenerSession, writeScreenerSession,
} from './screenerFilters.ts'

function memoryStorage() {
  const map = new Map()
  return {
    map,
    getItem: (key) => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => { map.set(key, String(value)) },
    removeItem: (key) => { map.delete(key) },
  }
}

test('an empty or broken session falls back to the defaults', () => {
  const s = memoryStorage()
  assert.deepEqual(readScreenerSession(s), { filter: SCREENER_INIT, preset: '', topN: SCREENER_DEFAULT_TOP_N })
  s.setItem(SCREENER_SESSION_KEY, '{broken')
  assert.deepEqual(readScreenerSession(s), { filter: SCREENER_INIT, preset: '', topN: SCREENER_DEFAULT_TOP_N })
  const throwing = { getItem: () => { throw new Error('denied') }, setItem: () => { throw new Error('denied') }, removeItem: () => {} }
  assert.deepEqual(readScreenerSession(throwing).filter, SCREENER_INIT)
  assert.doesNotThrow(() => writeScreenerSession({ filter: SCREENER_INIT, preset: '', topN: 5 }, throwing))
})

test('filters, preset and TopN round-trip through the session', () => {
  const s = memoryStorage()
  const filter = { ...SCREENER_INIT, pePctMax: '20', industry: '880301', watched: true, sort: 'pe', desc: '0', factorWeights: { value: 40, quality: 30, dividend: 0, growth: 0, momentum: 30, lowVol: 0 } }
  writeScreenerSession({ filter, preset: 'low-pct', topN: 35 }, s)
  assert.deepEqual(readScreenerSession(s), { filter, preset: 'low-pct', topN: 35 })
  assert.equal(isDefaultScreenerFilter(filter), false)
  clearScreenerSession(s)
  assert.equal(s.map.size, 0)
})

test('unknown keys, wrong types and out-of-range enums are dropped', () => {
  const cleaned = cleanScreenerFilter({ kind: 'crypto', aboveMa200: 'yes', desc: 1, limit: 99999, peMax: 15, q: 'bank', evil: '<x>', watched: 'true',
    factorWeights: { value: 500, quality: 'x', momentum: -3, other: 9 } })
  assert.equal(cleaned.kind, 'stock')
  assert.equal(cleaned.aboveMa200, '')
  assert.equal(cleaned.desc, '1')
  assert.equal(cleaned.limit, 200)
  assert.equal(cleaned.peMax, '', 'numbers are not accepted where strings are expected')
  assert.equal(cleaned.q, 'bank')
  assert.equal(cleaned.watched, false)
  assert.equal('evil' in cleaned, false)
  assert.deepEqual(cleaned.factorWeights, { value: 100, quality: 0, dividend: 0, growth: 0, momentum: 0, lowVol: 0 })
  assert.equal(isDefaultScreenerFilter(cleanScreenerFilter(null)), true)
})

test('clampTopN keeps the 1–100 range of the TopN input', () => {
  assert.equal(clampTopN(0), SCREENER_DEFAULT_TOP_N)
  assert.equal(clampTopN('abc'), SCREENER_DEFAULT_TOP_N)
  assert.equal(clampTopN(7.9), 7)
  assert.equal(clampTopN(1000), 100)
})

test('customConditionCount counts conditions that differ from the defaults, not sorting', () => {
  assert.equal(customConditionCount(SCREENER_INIT), 0)
  assert.equal(customConditionCount({ ...SCREENER_INIT, sort: 'pe', desc: '0', limit: 100 }), 0)
  assert.equal(customConditionCount({ ...SCREENER_INIT, peMax: '15', mvMin: '200', asOf: '2024-09-18' }), 3)
  assert.equal(customConditionCount({ ...SCREENER_INIT, mvMin: '', watched: true }), 2)
  assert.equal(customConditionCount({ ...SCREENER_INIT, factorWeights: { value: 1, quality: 0, dividend: 0, growth: 0, momentum: 0, lowVol: 0 } }), 1)
})
