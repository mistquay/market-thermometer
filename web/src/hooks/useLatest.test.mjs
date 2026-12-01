import assert from 'node:assert/strict'
import test from 'node:test'
import { latestRequest } from './useLatest.ts'

test('a newer request invalidates older responses and cancellation invalidates the current request', () => {
  const request = latestRequest()
  const first = request.start()
  const second = request.start()
  assert.equal(first.signal.aborted, true)
  assert.equal(first.current(), false)
  assert.equal(second.current(), true)
  request.cancel()
  assert.equal(second.signal.aborted, true)
  assert.equal(second.current(), false)
})
