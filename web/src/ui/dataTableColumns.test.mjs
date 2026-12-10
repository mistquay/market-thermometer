import assert from 'node:assert/strict'
import test from 'node:test'
import { displayColumns, hiddenColumnsKey, legacyColumnsKey, readHiddenColumns, readLegacyVisibleColumns, withLegacyHidden } from './dataTableColumns.ts'

const storage = (entries) => (key) => entries[key] ?? null
const cols = (...keys) => keys.map((key) => ({ key }))

test('hidden columns are stored under :hidden and legacy visible columns under :columns', () => {
  assert.equal(hiddenColumnsKey('screener'), 'screener:hidden')
  assert.equal(legacyColumnsKey('screener'), 'screener:columns')
  assert.deepEqual([...readHiddenColumns('screener', storage({ 'screener:hidden': '["pe","pb"]' }))], ['pe', 'pb'])
  assert.deepEqual([...readHiddenColumns('screener', storage({}))], [])
  assert.deepEqual([...readHiddenColumns('screener', storage({ 'screener:hidden': '{broken' }))], [])
  assert.deepEqual([...readHiddenColumns('screener', storage({ 'screener:hidden': '{"pe":true}' }))], [])
  assert.deepEqual(readLegacyVisibleColumns('screener', storage({ 'screener:columns': '["code","pe"]' })), ['code', 'pe'])
  assert.equal(readLegacyVisibleColumns('screener', storage({ 'screener:columns': 'oops' })), undefined)
})

test('storage failures fall back to no preference', () => {
  const throwing = () => { throw new Error('SecurityError') }
  assert.deepEqual([...readHiddenColumns('x', throwing)], [])
  assert.equal(readLegacyVisibleColumns('x', throwing), undefined)
})

test('columns added after a preference was saved stay visible', () => {
  const hidden = new Set(['pe'])
  assert.deepEqual(displayColumns(cols('code', 'pe', 'newColumn'), hidden).map((c) => c.key), ['code', 'newColumn'])
})

test('legacy visible-column preferences migrate to hidden columns', () => {
  const migrated = withLegacyHidden(new Set(['x']), ['code', 'pe', 'pb'], ['code', 'pb'])
  assert.deepEqual([...migrated].sort(), ['pe', 'x'])
})

test('one fallback column remains when every column is hidden', () => {
  const columns = cols('code', 'pe')
  assert.deepEqual(displayColumns(columns, new Set(['code', 'pe'])).map((c) => c.key), ['code'])
  assert.deepEqual(displayColumns([], new Set(['code'])), [])
})
