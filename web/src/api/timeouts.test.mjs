import assert from 'node:assert/strict'
import test from 'node:test'
import { DEFAULT_TIMEOUT_MS, LONG_TIMEOUT_MS, requestTimeoutMs, withTimeout } from './timeouts.mjs'

test('long-running endpoints get a relaxed timeout, everything else 30s', () => {
  for (const path of ['/api/backtest', '/api/backtest/temperature-lab', '/api/backtest/custom/scan', '/api/jobs/sync', '/api/screener?refresh=1', '/api/screener/factor-research?from=2020', '/api/ai/research-brief', '/api/storage/compact']) {
    assert.equal(requestTimeoutMs(path), LONG_TIMEOUT_MS, path)
  }
  for (const path of ['/api/overview', '/api/jobs', '/api/news?limit=50', '/api/config', '/api/backtesting-not-a-thing'.replace('backtesting-not-a-thing', 'auth/me')]) {
    assert.equal(requestTimeoutMs(path), DEFAULT_TIMEOUT_MS, path)
  }
  assert.equal(DEFAULT_TIMEOUT_MS, 30_000)
  assert.equal(LONG_TIMEOUT_MS, 180_000)
})

function fakeTimers() {
  const timers = new Map()
  let seq = 0
  return {
    env: { setTimeout: (fn, ms) => { const id = ++seq; timers.set(id, { fn, ms }); return id }, clearTimeout: id => { timers.delete(id) } },
    fire: () => { for (const [id, t] of [...timers]) { timers.delete(id); t.fn() } },
    size: () => timers.size,
  }
}

test('withTimeout aborts and flags timeouts, propagates caller aborts and cleans up', () => {
  const t1 = fakeTimers()
  const g1 = withTimeout(undefined, 1000, t1.env)
  assert.equal(g1.signal.aborted, false)
  t1.fire()
  assert.equal(g1.signal.aborted, true)
  assert.equal(g1.timedOut(), true)

  const t2 = fakeTimers()
  const caller = new AbortController()
  const g2 = withTimeout(caller.signal, 1000, t2.env)
  caller.abort()
  assert.equal(g2.signal.aborted, true)
  assert.equal(g2.timedOut(), false, 'caller cancellation is not a timeout')
  g2.dispose()
  assert.equal(t2.size(), 0)

  const t3 = fakeTimers()
  const pre = new AbortController()
  pre.abort()
  assert.equal(withTimeout(pre.signal, 1000, t3.env).signal.aborted, true)
})
