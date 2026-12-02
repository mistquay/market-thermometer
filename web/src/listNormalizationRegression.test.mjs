import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'

test('array GET endpoints use the null-to-empty-list adapter', async () => {
  const source = await readFile(new URL('./api/endpoints.ts', import.meta.url), 'utf8')
  assert.doesNotMatch(source, /request<[^>]*\[\]>\(/)
  assert.match(source, /async function requestList<[\s\S]*return data \?\? \[\]/)
})
