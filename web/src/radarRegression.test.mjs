import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

test('total-return radar entries keep labels without overlapping bubbles', async () => {
  const source = await readFile(new URL('./Overview.tsx', import.meta.url), 'utf8')
  assert.match(source, /symbolSize: x\.isTR \? 0 :/)
  assert.match(source, /labelLayout: \{ hideOverlap: true/)
})
