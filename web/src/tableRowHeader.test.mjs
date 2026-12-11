import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import test from 'node:test'

// V12（方案 12.3）：表格行表头 <th scope="row"> 属于数据行，用面板底色，不用表头底色。
// WP-9 遗留的 13 个表格曾经因为 `.table th` 的表头背景，让每行第一格变成一块灰底。
const styles = readFileSync(new URL('./styles.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')

/** 取选择器（逗号分隔中的任一项）恰好等于 selector 的规则块的声明。 */
function declarations(selector) {
  const out = {}
  for (const [, sel, body] of styles.matchAll(/([^{}]*)\{([^{}]*)\}/g)) {
    if (!sel.split(',').some((part) => part.trim() === selector)) continue
    for (const [, name, value] of body.matchAll(/([\w-]+):\s*([^;]+);/g)) out[name] = value.trim()
  }
  return out
}

test('row headers inside tbody use the panel background, not the table-header background', () => {
  const head = declarations('.table th')
  const row = declarations('.table tbody th')
  assert.ok(head.background, '.table th keeps a header background')
  assert.ok(row.background, '.table tbody th overrides the background')
  assert.notEqual(row.background, head.background)
  assert.match(row.background, /^(transparent|var\(--panel\))$/)
  // 行表头和数据单元格同字号、同内边距，只靠字重 / 主文字色区分。
  assert.equal(row['font-size'], 'inherit')
  assert.equal(row.padding, declarations('.table td').padding)
  assert.equal(row.color, 'var(--ink)')
})

test('row headers do not need per-table background workarounds', () => {
  const root = new URL('./', import.meta.url)
  const files = readdirSync(root, { recursive: true }).filter((f) => String(f).endsWith('.tsx'))
  const offenders = []
  let rowHeaders = 0
  for (const file of files) {
    const src = readFileSync(new URL(String(file).replaceAll('\\', '/'), root), 'utf8')
    for (const [tag] of src.matchAll(/<th\b[^>]*scope="row"[^>]*>/g)) {
      rowHeaders++
      if (/\bbg-/.test(tag)) offenders.push(`${file}: ${tag}`)
    }
  }
  assert.ok(rowHeaders >= 13, `expected the 13+ row-header tables to still use <th scope="row">, found ${rowHeaders}`)
  assert.deepEqual(offenders, [])
})
