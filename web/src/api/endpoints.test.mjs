import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import { ApiError, api } from './endpoints.ts'
import { DEFAULT_TIMEOUT_MS } from './timeouts.ts'

const realFetch = globalThis.fetch
afterEach(() => { globalThis.fetch = realFetch })

const respond = (body, status = 200) => {
  const calls = []
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init })
    return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  }
  return calls
}

test('list endpoints turn a null JSON body into an empty list', async () => {
  respond(null)
  assert.deepEqual(await api.priceAlerts(), [])
  assert.deepEqual(await api.priceAlertLogs(), [])
  assert.deepEqual(await api.compositeAlerts(), [])
})

test('list endpoints pass arrays through and keep their query parameters', async () => {
  const calls = respond([{ id: 3 }])
  assert.deepEqual(await api.priceAlertLogs(10), [{ id: 3 }])
  assert.equal(calls[0].url, '/api/alerts/logs?limit=10')
  assert.equal(calls[0].init.method, 'GET')
})

test('HTTP errors surface as ApiError with the server message', async () => {
  respond({ error: 'boom' }, 500)
  await assert.rejects(api.priceAlerts(), (err) => err instanceof ApiError && err.status === 500 && err.message === 'boom')
})

test('a request that outlives its default timeout fails with ApiError 408', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  globalThis.fetch = (_url, init) => new Promise((_resolve, reject) => {
    init.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
  })
  const pending = api.priceAlerts()
  t.mock.timers.tick(DEFAULT_TIMEOUT_MS)
  await assert.rejects(pending, (err) => err instanceof ApiError && err.status === 408)
})
