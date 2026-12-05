import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'

test('alert list responses are normalized and isolated by error boundaries', async () => {
  const endpoints = await readFile(new URL('./api/endpoints.ts', import.meta.url), 'utf8')
  const source = await readFile(new URL('./PriceAlerts.tsx', import.meta.url), 'utf8')
  assert.match(endpoints, /async function requestList<[\s\S]*return data \?\? \[\]/)
  assert.match(endpoints, /priceAlerts: \(\) => requestList<PriceAlert>\('/)
  assert.match(endpoints, /priceAlertLogs: \(limit = 50\) => requestList<PriceAlertLog>\(/)
  assert.match(endpoints, /compositeAlerts: \(\) => requestList<CompositeAlert>\(/)
  assert.match(source, /<ErrorBoundary resetKey="composite-alerts"[^>]*>\s*<CompositeAlertPanel( preset=\{composite\})? \/>/s)
  assert.match(source, /<ErrorBoundary resetKey="alert-dialog"[^>]*>[\s\S]*<AlertDialog/s)
})

test('alert error fallback can close its owning dialog', async () => {
  const boundary = await readFile(new URL('./ui/ErrorBoundary.tsx', import.meta.url), 'utf8')
  const source = await readFile(new URL('./PriceAlerts.tsx', import.meta.url), 'utf8')
  assert.match(boundary, /onClose\?: \(\) => void/)
  assert.match(boundary, /this\.props\.onClose/)
  assert.match(boundary, /关闭/)
  assert.match(source, /ErrorBoundary[^>]*onClose=\{\(\) => setOpen\(false\)\}/)
})

test('alert watch snapshot merges without overriding newer SSE events', async () => {
  const source = await readFile(new URL('./PriceAlerts.tsx', import.meta.url), 'utf8')
  assert.match(source, /const watchStatusEvents = useRef\(new Set<string>\(\)\)/)
  assert.match(source, /watchStatusEvents\.current\.has\(item\.topic\)/)
  assert.match(source, /setWatchStatuses\(\(current\) => \(\{\s*\.\.\.snapshot,\s*\.\.\.current\s*\}\)\)/)
  assert.match(source, /watchStatusEvents\.current\.add\(status\.topic\)/)
})

test('alert stream refills missed triggers and watch statuses after a reconnect', async () => {
  const source = await readFile(new URL('./PriceAlerts.tsx', import.meta.url), 'utf8')
  assert.match(source, /onReconnect: \(\{ first \}\) => refillAlerts\(first\)/)
  assert.match(source, /item\.id > baseline && item\.id > lastLogId\.current/)
  assert.match(source, /lastLogId\.current = Math\.max\(lastLogId\.current, entry\.id\)/)
})
