import test from 'node:test'
import assert from 'node:assert/strict'
import { PREFETCH_TTL_MS, PREFETCH_WAIT_MS, createPrefetchStore } from './prefetch.ts'

function env() {
  let clock = 1_000_000
  const calls = []
  const pending = []
  return {
    calls,
    tick: (ms) => { clock += ms },
    resolveAll: (value) => { for (const r of pending.splice(0)) r(value) },
    env: { now: () => clock, fetch: (path) => { calls.push(path); return new Promise((resolve) => pending.push(resolve)) } },
  }
}

test('预取去重：同一地址（参数顺序不同也算同一个）在有效期内只发一次', async () => {
  const e = env()
  const store = createPrefetchStore(e.env)
  assert.equal(store.prefetch('/api/market/cloud?scope=all&size=mv'), true)
  assert.equal(store.prefetch('/api/market/cloud?size=mv&scope=all'), false)
  assert.deepEqual(e.calls, ['/api/market/cloud?scope=all&size=mv'])
  e.tick(PREFETCH_TTL_MS + 1)
  assert.equal(store.prefetch('/api/market/cloud?scope=all&size=mv'), true, '过期后可以再预取')
})

test('页面取用：在途时等它，结果只用一次', async () => {
  const e = env()
  const store = createPrefetchStore(e.env)
  store.prefetch('/api/sim/accounts')
  const waiting = store.take('/api/sim/accounts')
  assert.ok(waiting instanceof Promise)
  e.resolveAll({ accounts: [1] })
  assert.deepEqual(await waiting, { data: { accounts: [1] } })
  assert.equal(store.take('/api/sim/accounts'), undefined, '取走即删')
  assert.equal(store.take('/api/never'), undefined)
})

test('过期、失败与清空都退回页面自己请求', async () => {
  const e = env()
  const store = createPrefetchStore(e.env)
  store.prefetch('/api/a')
  e.tick(PREFETCH_TTL_MS + 1)
  assert.equal(store.take('/api/a'), undefined, '过期')

  store.prefetch('/api/b')
  const b = store.take('/api/b')
  e.resolveAll(undefined) // 401、5xx、网络错误
  assert.equal(await b, undefined)

  store.prefetch('/api/c')
  const c = store.take('/api/c')
  store.clear() // 写操作或退出
  e.resolveAll({ stale: true })
  assert.equal(await c, undefined, '写操作之后不能拿到写之前的数据')
  assert.equal(store.size(), 0)

  const throwing = createPrefetchStore({ now: () => 0, fetch: () => { throw new Error('boom') } })
  throwing.prefetch('/api/d')
  assert.equal(await throwing.take('/api/d'), undefined)
})

test('预取卡住时页面最多等 PREFETCH_WAIT_MS，之后照常自己请求', async () => {
  const timers = []
  const store = createPrefetchStore({ now: () => 0, fetch: () => new Promise(() => {}), setTimeout: (fn, ms) => { timers.push({ fn, ms }) } })
  store.prefetch('/api/slow')
  const waiting = store.take('/api/slow')
  assert.deepEqual(timers.map((t) => t.ms), [PREFETCH_WAIT_MS])
  timers[0].fn()
  assert.equal(await waiting, undefined)
})
