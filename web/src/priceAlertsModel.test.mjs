import assert from 'node:assert/strict'
import test from 'node:test'
import { mergeWatchSnapshot, missedAlertLogs, watchSnapshot } from './priceAlertsModel.ts'

const status = (topic, message = topic) => ({ topic, message })
const log = (id) => ({ id, alertId: 1, kind: 'stock', code: '600519', metric: 'price', value: 1, message: `#${id}`, triggeredAt: id })

test('watch snapshot skips topics already updated by SSE events', () => {
  const seen = new Set(['b'])
  const snapshot = watchSnapshot([status('a', 'old a'), status('b', 'old b')], seen)
  assert.deepEqual(Object.keys(snapshot), ['a'])
  assert.deepEqual(watchSnapshot([], seen), {})
})

test('a late snapshot never overrides newer SSE statuses', () => {
  const current = { b: status('b', 'paused by SSE'), c: status('c', 'paused by SSE') }
  const merged = mergeWatchSnapshot({ a: status('a', 'snapshot'), c: status('c', 'stale snapshot') }, current)
  assert.deepEqual(merged, { a: status('a', 'snapshot'), b: status('b', 'paused by SSE'), c: status('c', 'paused by SSE') })
})

test('reconnect refill keeps only logs newer than both the baseline and the last seen id, oldest first', () => {
  const items = [log(9), log(12), log(7), log(11), log(10)]
  assert.deepEqual(missedAlertLogs(items, 8, 10).map((item) => item.id), [11, 12])
  // SSE 在补拉期间已推送到 12：不重复提示。
  assert.deepEqual(missedAlertLogs(items, 8, 12), [])
  assert.deepEqual(missedAlertLogs([], 0, 0), [])
})
