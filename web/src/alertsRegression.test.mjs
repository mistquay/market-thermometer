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
  assert.match(source, /<ErrorBoundary resetKey="composite-alerts">\s*<CompositeAlertPanel \/>/s)
  assert.match(source, /<ErrorBoundary resetKey="alert-dialog">\s*<AlertDialog/s)
})
