import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

test('job completion publication is outside the setState updater', async () => {
  const source = await readFile(new URL('./JobStatusPill.tsx', import.meta.url), 'utf8')
  assert.match(source, /latestJob\.current = next/)
  assert.match(source, /setJob\(next\)/)
  assert.doesNotMatch(source, /setJob\(\(previous\).*publishJobCompletion/s)
})
