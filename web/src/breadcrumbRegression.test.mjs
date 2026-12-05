import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import { breadcrumbGroup } from './navigationModel.ts'

test('header breadcrumbs follow the workspace navigation groups', async () => {
  const source = await readFile(new URL('./App.tsx', import.meta.url), 'utf8')
  assert.match(source, /const BREADCRUMB_GROUP/)
  // 面包屑分组由 navigationModel 推导，不再手写映射表（P9-B2）。
  assert.match(source, /BREADCRUMB_GROUP: Record<string, string> = Object\.fromEntries\(PAGE_META\.map\(\(meta\) => \[meta\.path, breadcrumbGroup\(meta\.path\)\]\)\)/)
  assert.equal(breadcrumbGroup('quote'), '看盘')
  assert.match(source, /BREADCRUMB_LABEL\[page\.path\] \?\? page\.label/)
  assert.doesNotMatch(source, /<span className="hidden text-\[var\(--ink-3\)\] sm:inline">\{page\.group\}<\/span>/)
  assert.doesNotMatch(source, /const WORKSPACE_NAV|activeNavPath|parentPath/)
  assert.match(source, /<WorkspaceSubnav path=\{page\.path\} modules=\{modules\}/)
})
