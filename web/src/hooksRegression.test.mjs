import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'

test('PMSim account columns are declared before the loading return', async () => {
  const source = await readFile(new URL('./PMSim.tsx', import.meta.url), 'utf8')
  const loadingReturn = source.indexOf("if (!v || !p) {")
  const orderColumns = source.indexOf('const PM_ORDER_COLUMNS')
  assert.ok(orderColumns >= 0 && orderColumns < loadingReturn, 'orderColumns must be declared before the early return')
})

test('frontend lint configuration enables both React Hooks rules', async () => {
  const config = await readFile(new URL('../eslint.config.js', import.meta.url), 'utf8')
  assert.match(config, /react-hooks\/rules-of-hooks['"]\s*:\s*['"]error['"]?/)
  assert.match(config, /react-hooks\/exhaustive-deps['"]\s*:\s*['"]warn['"]?/)
})
