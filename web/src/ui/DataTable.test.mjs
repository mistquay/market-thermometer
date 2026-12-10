import '../test/registerTsx.mjs'
import test from 'node:test'
import assert from 'node:assert/strict'
import React from 'react'
import ReactDOMServer from 'react-dom/server'

const { default: DataTable, headerAriaSort, isRowActivation } = await import('./DataTable.tsx')
const h = React.createElement
const html = (element) => ReactDOMServer.renderToStaticMarkup(element)

const rows = [{ code: '600519', name: '贵州茅台' }, { code: '000001', name: '平安银行' }]
const columns = [
  { key: 'code', label: '代码', render: (r) => r.code, sortValue: (r) => r.code },
  { key: 'name', label: '名称', render: (r) => r.name, sortable: false },
]
const table = (props = {}) => html(h(DataTable, { rows, columns, rowKey: (r) => r.code, storageKey: 'test-table', ...props }))

test('aria-sort lives on the column header, not on the sort button', () => {
  const markup = table({ sortKey: 'code', sortDir: 'desc', onSortChange() {} })
  assert.match(markup, /<th[^>]*aria-sort="descending"[^>]*><button type="button" class="btn btn-ghost">代码<\/button><\/th>/)
  assert.doesNotMatch(markup, /<button[^>]*aria-sort/)
  // 不可排序的列既不带 aria-sort，也没有排序按钮。
  assert.match(markup, /<th(?![^>]*aria-sort)[^>]*><span>名称<\/span><\/th>/)
})

test('headerAriaSort reports none / ascending / descending only for sortable columns', () => {
  assert.equal(headerAriaSort(false, { key: 'a', direction: 'asc' }, 'a'), undefined)
  assert.equal(headerAriaSort(true, undefined, 'a'), 'none')
  assert.equal(headerAriaSort(true, { key: 'b', direction: 'asc' }, 'a'), 'none')
  assert.equal(headerAriaSort(true, { key: 'a', direction: 'asc' }, 'a'), 'ascending')
  assert.equal(headerAriaSort(true, { key: 'a', direction: 'desc' }, 'a'), 'descending')
})

test('clickable rows are keyboard reachable; plain rows stay out of the tab order', () => {
  const clickable = table({ onRowClick() {} })
  assert.equal(clickable.match(/<tr[^>]*tabindex="0"/g)?.length, rows.length)
  const plain = table()
  assert.doesNotMatch(plain, /tabindex/)
})

test('Enter or Space on the focused row activates it, but keys inside row controls do not', () => {
  const row = {}
  assert.equal(isRowActivation({ key: 'Enter', target: row, currentTarget: row }), true)
  assert.equal(isRowActivation({ key: ' ', target: row, currentTarget: row }), true)
  assert.equal(isRowActivation({ key: 'a', target: row, currentTarget: row }), false)
  // 例如选股表里的自选星标按钮：Enter 只切换自选，不应同时跳转到 K 线页。
  assert.equal(isRowActivation({ key: 'Enter', target: {}, currentTarget: row }), false)
})
