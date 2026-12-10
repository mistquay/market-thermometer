import test from 'node:test'
import assert from 'node:assert/strict'
import { createFreshnessCache, latestOf } from './freshnessCache.ts'

const report = (latest) => ({ settings: {}, domains: [{ key: 'core', latest }, { key: 'stocks', latest: '' }] })

test('freshness cache shares one request within the TTL and refetches after it', async () => {
  let calls = 0
  let clock = 0
  const cache = createFreshnessCache(async () => report(`d${++calls}`), 1000, () => clock)
  const [a, b] = await Promise.all([cache.get(), cache.get()])
  assert.equal(calls, 1)
  assert.equal(a, b)
  clock = 999
  await cache.get()
  assert.equal(calls, 1)
  clock = 1000
  assert.equal(latestOf(await cache.get(), 'core'), 'd2')
  cache.invalidate()
  assert.equal(latestOf(await cache.get(), 'core'), 'd3')
})

test('failed freshness requests are not cached', async () => {
  let calls = 0
  const cache = createFreshnessCache(async () => { calls++; if (calls === 1) throw new Error('down'); return report('2026-12-08') }, 60_000, () => 0)
  await assert.rejects(cache.get(), /down/)
  assert.equal(latestOf(await cache.get(), 'core'), '2026-12-08')
  assert.equal(calls, 2)
})

test('latestOf returns an empty string for missing or empty domains', () => {
  assert.equal(latestOf(report('2026-12-08'), 'core'), '2026-12-08')
  assert.equal(latestOf(report('2026-12-08'), 'stocks'), '')
  assert.equal(latestOf(report('2026-12-08'), 'crypto'), '')
})
