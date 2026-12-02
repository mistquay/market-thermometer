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

test('screener DataTable keeps ranking, valuation, backtest and server sort columns', async () => {
  const source = await readFile(new URL('./Screener.tsx', import.meta.url), 'utf8')
  assert.match(source, /key: 'compositeScore'/)
  assert.match(source, /key: 'pePct'/)
  assert.match(source, /key: 'pbPct'/)
  assert.match(source, /key: 'ret20Fwd'/)
  assert.match(source, /key: 'ret60Fwd'/)
  assert.match(source, /key: 'ret120Fwd'/)
  assert.match(source, /sortKey=\{isRanked \? 'compositeScore' : f\.sort\}/)
  assert.match(source, /onSortChange=\{toggleSort\}/)
})

test('forward return columns are display-only because the server cannot sort them', async () => {
  const source = await readFile(new URL('./Screener.tsx', import.meta.url), 'utf8')
  for (const key of ['ret20Fwd', 'ret60Fwd', 'ret120Fwd']) {
    const line = source.split('\n').find((item) => item.includes(`key: '${key}'`))
    assert.ok(line?.includes('sortable: false'), `${key} should be display-only`)
  }
})
