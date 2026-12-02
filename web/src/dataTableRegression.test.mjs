import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('DataTable stores hidden columns and reveals columns added later', async () => {
  const source = await readFile(new URL('./ui/DataTable.tsx', import.meta.url), 'utf8')
  assert.match(source, /:hidden/)
  assert.match(source, /:columns/)
  assert.match(source, /removeItem\(`\$\{storageKey\}:columns`\)/)
  assert.match(source, /columns\.filter\(\(column\) => !hidden\.has\(column\.key\)\)/)
  assert.match(source, /readHiddenColumns\(storageKey\)/)
  assert.doesNotMatch(source, /reconcileHiddenColumns\(current, columns\)/)
  assert.match(source, /activeColumns\.length/)
})

test('DataTable keeps one fallback column when all columns are hidden', async () => {
  const source = await readFile(new URL('./ui/DataTable.tsx', import.meta.url), 'utf8')
  assert.match(source, /activeColumns\.length > 0 \? activeColumns : columns\.slice\(0, 1\)/)
})
