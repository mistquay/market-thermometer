import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

test('header breadcrumbs follow the workspace navigation groups', async () => {
  const source = await readFile(new URL('./App.tsx', import.meta.url), 'utf8')
  assert.match(source, /const BREADCRUMB_GROUP/)
  assert.match(source, /quote: '看盘'/)
  assert.match(source, /BREADCRUMB_LABEL\[page\.path\] \?\? page\.label/)
  assert.doesNotMatch(source, /<span className="hidden text-\[var\(--ink-3\)\] sm:inline">\{page\.group\}<\/span>/)
})
