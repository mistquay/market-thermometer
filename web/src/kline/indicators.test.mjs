import test from 'node:test'
import assert from 'node:assert/strict'
import { boll, compareCloses, kdj, macd, rsi, sma } from './indicators.ts'

test('empty and incomplete indicator windows', () => {
  assert.deepEqual(boll([]), { mid: [], upper: [], lower: [] })
  assert.deepEqual(macd([]), { dif: [], dea: [], bars: [] })
  assert.deepEqual(rsi([], 14), [])
  assert.deepEqual(kdj([], null, null), { k: [], d: [], j: [] })
  assert.deepEqual(boll([1, 2]).mid, [null, null])
  assert.deepEqual(rsi([1, 2, 3], 6), [null, null, null])
  assert.deepEqual(kdj([1, 2, 3], null, null).j, [null, null, null])
})

test('formula seeds, population deviation and Wilder smoothing', () => {
  assert.deepEqual(boll([1, 2, 3], 3), {
    mid: [null, null, 2], upper: [null, null, 2 + 2 * Math.sqrt(2 / 3)], lower: [null, null, 2 - 2 * Math.sqrt(2 / 3)],
  })
  const result = macd([10, 11])
  assert.equal(result.dif[0], 0)
  assert.ok(Math.abs(result.dif[1] - (2 / 13 - 2 / 27)) < 1e-12)
  assert.ok(Math.abs(result.bars[1] - 1.6 * result.dif[1]) < 1e-12)
  assert.deepEqual(rsi([10, 11, 10, 12], 2), [null, null, 50, 100 - 100 / 6])
  const flat = kdj(Array(9).fill(10), null, null)
  assert.ok(Math.abs(flat.j[8] - 50) < 1e-12)
})

test('non-finite inputs leave gaps and recover as soon as the indicator can resume', () => {
  assert.deepEqual(sma([1, NaN, 3, 4, Infinity, 6, 7], 2), [null, null, null, 3.5, null, null, 6.5])
  assert.equal(macd([1, NaN, 2]).dif[1], null)
  assert.ok(Number.isFinite(macd([1, NaN, 2]).dea[2]))
  assert.deepEqual(rsi([1, NaN, 3, 4, 5], 2), [null, null, null, null, 100])
  assert.equal(kdj([1, NaN, 2, 3, 4], null, null, 3).k[3], null)
  assert.ok(Number.isFinite(kdj([1, NaN, 2, 3, 4], null, null, 3).k[4]))
  assert.deepEqual(compareCloses(['a', 'b', 'c'], [10, 11, 12], { b: 110, c: 120 }), [null, 11, 12])
})
