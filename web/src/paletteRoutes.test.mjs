import assert from 'node:assert/strict'
import test from 'node:test'
import { readPaletteVisits, rememberPaletteVisit } from './paletteRoutes.ts'

function storage() {
  const values = new Map()
  return { getItem: (key) => values.get(key) ?? null, setItem: (key, value) => values.set(key, value) }
}

test('palette history ignores malformed localStorage records', () => {
  globalThis.localStorage = storage()
  localStorage.setItem('mt-recent-routes', '{bad')
  assert.deepEqual(readPaletteVisits(), [])
  rememberPaletteVisit({ href: '#/overview', title: '市场', detail: '工作区' })
  assert.equal(readPaletteVisits()[0].href, '#/overview')
})

test('palette links use the V7 canonical routes', async () => {
  const { cryptoHash, strategyHash } = await import('./paletteRoutes.ts')
  const { quoteHash } = await import('./quoteTargets.ts')
  assert.equal(cryptoHash('BTCUSDT'), '#/research/crypto?symbol=BTCUSDT')
  assert.equal(strategyHash(7, false), '#/strategy/backtest?workbench=custom&strategy=7')
  assert.equal(strategyHash(8, true), '#/strategy/backtest?workbench=rotation&strategy=8')
  assert.equal(quoteHash({ kind: 'stock', code: '600519' }), '#/watch?kind=stock&code=600519')
})
