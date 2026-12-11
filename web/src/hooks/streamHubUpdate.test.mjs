import assert from 'node:assert/strict'
import test from 'node:test'
import { HELLO_WAIT_MS, createStreamHub } from './streamHubCore.ts'

// v4 P1：连接内改订阅（POST /api/stream/topics），订阅变化不再断开重连。
function fakeEnv(updateTopics) {
  let now = 0
  let seq = 0
  const timers = new Map()
  const sources = []
  const env = {
    debounceMs: 80,
    setTimeout: (fn, ms) => { const id = ++seq; timers.set(id, { at: now + ms, fn }); return id },
    clearTimeout: id => { timers.delete(id) },
    isHidden: () => false,
    updateTopics,
    createEventSource: url => {
      const listeners = new Map()
      const source = {
        url, closed: false, onopen: null, onerror: null,
        addEventListener(type, fn) { listeners.set(type, [...(listeners.get(type) ?? []), fn]) },
        close() { this.closed = true },
        emit(type, topic, data) { for (const fn of listeners.get(type) ?? []) fn({ data: JSON.stringify({ topic, data }) }) },
      }
      sources.push(source)
      return source
    },
  }
  const advance = ms => {
    const until = now + ms
    for (;;) {
      const due = [...timers.entries()].filter(([, t]) => t.at <= until).sort((a, b) => a[1].at - b[1].at)[0]
      if (!due) break
      timers.delete(due[0])
      now = due[1].at
      due[1].fn()
    }
    now = until
  }
  return { env, advance, sources }
}

const flush = () => new Promise(resolve => setImmediate(resolve))

function connect(hub, fake, topics, id = 'conn-1') {
  const offs = topics.map(topic => hub.subscribe({ topics: topic, handlers: { news: () => {} } }))
  fake.advance(80)
  const source = fake.sources.at(-1)
  source.onopen()
  if (id) source.emit('hello', '', { id })
  return { source, offs }
}

test('topic changes on a connected stream update in place instead of reconnecting', async () => {
  const calls = []
  const fake = fakeEnv(async (id, topics) => { calls.push({ id, topics }); return true })
  const hub = createStreamHub(fake.env)
  const { source } = connect(hub, fake, ['news', 'alerts'])
  assert.equal(fake.sources.length, 1)

  const reconnects = []
  const quotes = []
  hub.subscribe({ topics: 'quote:stock:600519', handlers: { quote: data => quotes.push(data) }, onReconnect: info => reconnects.push(info) })
  hub.subscribe({ topics: 'minute:stock:600519', handlers: {} })
  fake.advance(80)
  await flush()
  assert.equal(fake.sources.length, 1, 'no second /api/stream')
  assert.equal(source.closed, false)
  assert.deepEqual(calls, [{ id: 'conn-1', topics: ['alerts', 'minute:stock:600519', 'news', 'quote:stock:600519'] }])
  assert.deepEqual(reconnects, [{ first: true }], 'the new subscriber learns it is live')
  assert.deepEqual(hub.debug().topics, ['alerts', 'minute:stock:600519', 'news', 'quote:stock:600519'])
  assert.equal(hub.debug().updates, 1)
  source.emit('quote', 'quote:stock:600519', { price: 1 })
  assert.deepEqual(quotes, [{ price: 1 }], 'events for added topics reach the new subscriber on the same connection')
})

test('a failed in-place update falls back to reconnecting', async () => {
  const fake = fakeEnv(async () => false)
  const hub = createStreamHub(fake.env)
  const { source } = connect(hub, fake, ['news'])
  hub.subscribe({ topics: 'alerts', handlers: {} })
  fake.advance(80)
  await flush()
  assert.equal(source.closed, true)
  assert.equal(fake.sources.length, 2)
  assert.match(fake.sources[1].url, /topics=alerts%2Cnews/)
})

test('without a hello frame (older server) topic changes reconnect as before', async () => {
  let called = false
  const fake = fakeEnv(async () => { called = true; return true })
  const hub = createStreamHub(fake.env)
  connect(hub, fake, ['news'], '')
  hub.subscribe({ topics: 'alerts', handlers: {} })
  fake.advance(80)
  assert.equal(fake.sources.length, 1, 'waits up to HELLO_WAIT_MS for a hello first')
  fake.advance(HELLO_WAIT_MS)
  fake.advance(80)
  await flush()
  assert.equal(called, false)
  assert.equal(fake.sources.length, 2)
})

test('changes made while an update is in flight are applied once it finishes', async () => {
  const calls = []
  let release
  const fake = fakeEnv((id, topics) => { calls.push(topics); return new Promise(resolve => { release = resolve }) })
  const hub = createStreamHub(fake.env)
  connect(hub, fake, ['news'])
  hub.subscribe({ topics: 'alerts', handlers: {} })
  fake.advance(80)
  assert.equal(calls.length, 1)
  const offHome = hub.subscribe({ topics: 'home', handlers: {} })
  fake.advance(80)
  assert.equal(calls.length, 1, 'no overlapping updates')
  release(true)
  await flush()
  fake.advance(80)
  assert.equal(calls.length, 2)
  assert.deepEqual(calls[1], ['alerts', 'home', 'news'])
  release(true)
  await flush()
  offHome()
  fake.advance(80)
  await flush()
  assert.deepEqual(calls[2], ['alerts', 'news'], 'removals are also applied in place')
  release(true)
  await flush()
  assert.equal(fake.sources.length, 1)
})

test('dropping every topic still closes the connection', async () => {
  const fake = fakeEnv(async () => true)
  const hub = createStreamHub(fake.env)
  const { source, offs } = connect(hub, fake, ['news'])
  offs.forEach(off => off())
  fake.advance(80)
  await flush()
  assert.equal(source.closed, true)
  assert.equal(hub.getStatus(), 'idle')
})

test('topics added while the first connection is still connecting are applied in place once it opens', async () => {
  const calls = []
  const fake = fakeEnv(async (id, topics) => { calls.push({ id, topics }); return true })
  const hub = createStreamHub(fake.env)
  hub.subscribe({ topics: 'news', handlers: {} })
  fake.advance(80)
  const source = fake.sources[0]
  // 还没连上（HTTP/1.1 下排队）：页面的主题到了，不重连
  hub.subscribe({ topics: 'quote:stock:600519', handlers: {} })
  fake.advance(80)
  assert.equal(fake.sources.length, 1)
  source.onopen()
  fake.advance(80)
  assert.equal(fake.sources.length, 1, 'connected but no hello yet: still waiting')
  source.emit('hello', '', { id: 'late' })
  fake.advance(80)
  await flush()
  assert.equal(fake.sources.length, 1)
  assert.deepEqual(calls, [{ id: 'late', topics: ['news', 'quote:stock:600519'] }])
})
