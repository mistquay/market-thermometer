import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import { BOOTSTRAP_COVERED, PRIME_TTL_MS, PRIME_WAIT_MS, bellSince, bootstrapPrimer, canonicalPath, createBootstrapPrimer } from './bootstrap.ts'
import { api } from './endpoints.ts'
import { newsQuery } from '../newsLogic.ts'

function fakeEnv() {
  let now = 1_000_000
  const timers = new Map()
  let nextId = 1
  return {
    env: {
      now: () => now,
      setTimeout: (fn, ms) => { const id = nextId++; timers.set(id, { fn, at: now + ms }); return id },
      clearTimeout: (id) => { timers.delete(id) },
    },
    advance(ms) {
      now += ms
      for (const [id, timer] of [...timers]) if (timer.at <= now) { timers.delete(id); timer.fn() }
    },
  }
}

const payload = (items, extra = {}) => ({ at: '2026-12-11T01:00:00Z', since: 5, auth: { initialized: true, authenticated: true }, items, ...extra })

test('canonicalPath sorts query parameters so equivalent GETs share one key', () => {
  assert.equal(canonicalPath('/api/news?limit=20&category=mine&unread=1'), '/api/news?category=mine&limit=20&unread=1')
  assert.equal(canonicalPath('/api/modules'), '/api/modules')
  assert.equal(canonicalPath('/api/x?'), '/api/x')
})

test('the notification queries built by newsQuery match the paths bootstrap covers', () => {
  // 与 NotificationCenter 打开页面时恢复通知的两次查询、后端 bootstrapNotifyMine / bootstrapNotifyImportant 一致。
  const mine = canonicalPath(`/api/news?${newsQuery({ category: 'mine', unread: true, minImportance: 1, collapse: 'cluster', limit: 20 })}`)
  const important = canonicalPath(`/api/news?${newsQuery({ category: 'all', unread: true, minImportance: 2, collapse: 'cluster', limit: 50 })}`)
  assert.ok(BOOTSTRAP_COVERED.includes(mine), mine)
  assert.ok(BOOTSTRAP_COVERED.includes(important), important)
  for (const path of BOOTSTRAP_COVERED) assert.equal(canonicalPath(path), path, 'covered paths are stored canonically')
})

test('primed items are served by path; failed items and unknown paths fall through', async () => {
  const { env } = fakeEnv()
  const primer = createBootstrapPrimer(env)
  await primer.adopt(Promise.resolve(payload({
    modules: { path: '/api/modules', data: { crypto: true } },
    health: { path: '/api/data/health', error: '读取超时', status: 504 },
    job: { path: '/api/jobs/current', data: null },
    config: { data: { news: { sources: ['cls_telegraph'] } } },
  })))
  assert.deepEqual(primer.take('/api/modules'), { data: { crypto: true } })
  assert.deepEqual(primer.take('/api/jobs/current'), { data: null }, 'a null payload (no running job) is still a hit')
  assert.deepEqual(primer.take('/api/auth/status'), { data: { initialized: true, authenticated: true } })
  assert.equal(primer.take('/api/data/health'), undefined, 'failed items are requested separately')
  assert.equal(primer.take('/api/overview'), undefined)
  // 每次取到的是副本：调用方改它不影响下一个调用方。
  const first = primer.take('/api/modules')
  first.data.crypto = false
  assert.deepEqual(primer.take('/api/modules'), { data: { crypto: true } })
})

test('primed data expires after PRIME_TTL_MS and is dropped by clear()', async () => {
  const fake = fakeEnv()
  const primer = createBootstrapPrimer(fake.env)
  await primer.adopt(Promise.resolve(payload({ modules: { path: '/api/modules', data: {} } })))
  fake.advance(PRIME_TTL_MS - 1)
  assert.ok(primer.take('/api/modules'))
  fake.advance(2)
  assert.equal(primer.take('/api/modules'), undefined)

  await primer.adopt(Promise.resolve(payload({ modules: { path: '/api/modules', data: {} } })))
  primer.clear()
  assert.equal(primer.take('/api/modules'), undefined)
})

test('covered GETs wait for an in-flight bootstrap; others do not', async () => {
  const fake = fakeEnv()
  const primer = createBootstrapPrimer(fake.env)
  let resolve
  primer.adopt(new Promise((r) => { resolve = r }))
  assert.equal(primer.take('/api/overview'), undefined, 'uncovered paths never wait')
  const waiting = primer.take('/api/news/counts?since=42')
  assert.ok(waiting instanceof Promise, 'news/counts with any since waits')
  const modules = primer.take('/api/modules')
  resolve(payload({ counts: { path: '/api/news/counts?since=42', data: { all: { unread: 3 } } }, modules: { path: '/api/modules', error: 'x', status: 500 } }))
  assert.deepEqual(await waiting, { data: { all: { unread: 3 } } })
  assert.equal(await modules, undefined, 'a covered path whose item failed falls back to its own request')
})

test('a slow bootstrap stops blocking after PRIME_WAIT_MS', async () => {
  const fake = fakeEnv()
  const primer = createBootstrapPrimer(fake.env)
  primer.adopt(new Promise(() => {}))
  const waiting = primer.take('/api/modules')
  fake.advance(PRIME_WAIT_MS)
  assert.equal(await waiting, undefined)
})

test('a failed or unauthenticated-shape bootstrap primes nothing', async () => {
  const { env } = fakeEnv()
  const primer = createBootstrapPrimer(env)
  assert.equal(await primer.adopt(Promise.reject(new Error('offline'))), null)
  assert.equal(await primer.adopt(Promise.resolve({ error: 'not found' })), null)
  assert.equal(primer.take('/api/modules'), undefined)
  // 未登录：只有 auth，登录状态照样预置（App 据此直接进登录页）。
  await primer.adopt(Promise.resolve(payload({}, { auth: { initialized: true, authenticated: false } })))
  assert.deepEqual(primer.take('/api/auth/status'), { data: { initialized: true, authenticated: false } })
})

test('a bootstrap cleared while in flight does not prime stale data', async () => {
  const { env } = fakeEnv()
  const primer = createBootstrapPrimer(env)
  let resolve
  const pending = primer.adopt(new Promise((r) => { resolve = r }))
  primer.clear() // 例如 bootstrap 回来之前用户已提交了一次写操作
  resolve(payload({ modules: { path: '/api/modules', data: { old: true } } }))
  await pending
  assert.equal(primer.take('/api/modules'), undefined)
})

test('bellSince uses the stored bell time or the last two hours', () => {
  assert.equal(bellSince('1700000000000', 1800000000000), 1700000000000)
  assert.equal(bellSince(null, 1800000000000), 1800000000000 - 2 * 3600_000)
  assert.equal(bellSince('bogus', 1800000000000), 1800000000000 - 2 * 3600_000)
  // v4 P16：默认值向下取整到分钟（服务端资讯计数缓存按 since 命中）。
  assert.equal(bellSince(null, 1800000012345), 1800000000000 - 2 * 3600_000)
  assert.equal(bellSince('1700000012345', 1800000012345), 1700000012345)
})

const realFetch = globalThis.fetch
afterEach(() => { globalThis.fetch = realFetch; bootstrapPrimer.clear() })

test('api GETs are served from bootstrap and writes invalidate it', async () => {
  const calls = []
  globalThis.fetch = async (url, init) => {
    calls.push({ url, method: init.method })
    return new Response(JSON.stringify({ ok: true, from: 'network' }), { status: 200, headers: { 'Content-Type': 'application/json' } })
  }
  await bootstrapPrimer.adopt(Promise.resolve(payload({
    modules: { path: '/api/modules', data: { crypto: false } },
    logs: { path: '/api/alerts/logs?limit=1', data: [{ id: 9 }] },
  })))
  assert.deepEqual(await api.uiModules(), { crypto: false })
  assert.deepEqual(await api.priceAlertLogs(1), [{ id: 9 }])
  assert.equal(calls.length, 0, 'no network request for primed GETs')
  await api.priceAlertLogs(10)
  assert.equal(calls.length, 1, 'a different query is not primed')
  await api.saveUIModules({ crypto: true })
  assert.equal(calls.at(-1).method, 'PUT')
  assert.deepEqual(await api.uiModules(), { ok: true, from: 'network' }, 'after a write the primed data is gone')
})
