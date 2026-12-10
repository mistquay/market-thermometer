import assert from 'node:assert/strict'
import test from 'node:test'
import { QUOTE_INTERVAL_KEY, initialQuoteInterval, isWatchedTarget, parseQuoteInterval, readQuoteInterval, writeQuoteInterval } from './quotePrefs.ts'

function memoryStorage() {
  const map = new Map()
  return { map, getItem: (k) => (map.has(k) ? map.get(k) : null), setItem: (k, v) => { map.set(k, String(v)) }, removeItem: (k) => { map.delete(k) } }
}

test('the remembered K-line interval round-trips and rejects unknown values', () => {
  const s = memoryStorage()
  assert.equal(readQuoteInterval(s), '1d')
  writeQuoteInterval('15m', s)
  assert.equal(s.map.get(QUOTE_INTERVAL_KEY), '15m')
  assert.equal(readQuoteInterval(s), '15m')
  s.setItem(QUOTE_INTERVAL_KEY, '2h')
  assert.equal(readQuoteInterval(s), '1d')
  assert.equal(parseQuoteInterval(null), '1d')
  const throwing = { getItem: () => { throw new Error('denied') }, setItem: () => { throw new Error('denied') }, removeItem: () => {} }
  assert.equal(readQuoteInterval(throwing), '1d')
  assert.doesNotThrow(() => writeQuoteInterval('5m', throwing))
})

test('daily-only targets force 1d without touching the remembered interval', () => {
  assert.equal(initialQuoteInterval(true, '5m'), '1d')
  assert.equal(initialQuoteInterval(false, '5m'), '5m')
})

test('watch state is unknown until the list loads, then reflects membership', () => {
  const target = { kind: 'stock', code: '600519' }
  assert.equal(isWatchedTarget(null, target), null)
  assert.equal(isWatchedTarget([], null), null)
  assert.equal(isWatchedTarget([], target), false)
  assert.equal(isWatchedTarget([{ kind: 'fund', code: '600519' }], target), false)
  assert.equal(isWatchedTarget([{ kind: 'stock', code: '600519', name: '贵州茅台' }], target), true)
})
