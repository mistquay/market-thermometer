import test from 'node:test'
import assert from 'node:assert/strict'
import { SCREENER_MIN_POOL, screenerPoolTooThin } from './screenerPool.ts'

test('a pool of a few watched stocks is too thin; empty and full pools are handled elsewhere', () => {
  assert.equal(screenerPoolTooThin(4, false), true)
  assert.equal(screenerPoolTooThin(SCREENER_MIN_POOL - 1, false), true)
  assert.equal(screenerPoolTooThin(SCREENER_MIN_POOL, false), false)
  assert.equal(screenerPoolTooThin(5200, false), false)
  // 0 是“还没有行情”，单独处理。
  assert.equal(screenerPoolTooThin(0, false), false)
  // 只看场内基金时样本本来就少。
  assert.equal(screenerPoolTooThin(300, true), false)
})
