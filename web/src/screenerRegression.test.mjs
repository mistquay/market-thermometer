import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('screener shows covered fundamental columns and uses buttons for saved presets', async () => {
  const source = await readFile(new URL('./Screener.tsx', import.meta.url), 'utf8')
  assert.match(source, /const showFundamentalColumns = !!coverage\?\.covered/)
  assert.doesNotMatch(source, /coverage\.covered \/ coverage\.total >= 0\.2/)
  assert.match(source, /aria-pressed=\{on\}/)
  assert.match(source, /JSON\.parse\(cp\.filtersJson\)/)
})
