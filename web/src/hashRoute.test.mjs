import assert from 'node:assert/strict'
import test from 'node:test'
import { hashPage, patchHashQuery, replaceHashQuery } from './hashRoute.ts'

test('hashPage normalizes empty hashes and legacy aliases', () => {
  assert.equal(hashPage(''), 'overview')
  assert.equal(hashPage('#/'), 'overview')
  assert.equal(hashPage('#/market?tab=trend'), 'overview')
  assert.equal(hashPage('#/backtest?workbench=custom'), 'backtest')
  assert.equal(hashPage('#/quote/stock/600519'), 'quote')
})

test('patchHashQuery sets, overrides and deletes params while keeping the rest', () => {
  assert.equal(patchHashQuery('#/overview', 'overview', { tab: 'trend' }), '#/overview?tab=trend')
  assert.equal(patchHashQuery('', 'overview', { tab: 'brief' }), '#/overview?tab=brief')
  assert.equal(patchHashQuery('#/overview?date=2026-01-02&tab=brief', 'overview', { tab: 'model' }), '#/overview?date=2026-01-02&tab=model')
  assert.equal(patchHashQuery('#/overview?tab=brief&sync=12', 'overview', { tab: null, sync: null }), '#/overview')
  assert.equal(patchHashQuery('#/market?tab=brief', 'overview', { tab: 'trend' }), '#/overview?tab=trend')
})

test('backtest workbench switch drops launch-only params', () => {
  const launch = '#/backtest?workbench=custom&strategy=7'
  assert.equal(patchHashQuery(launch, 'backtest', { workbench: 'rotation', strategy: null, universe: null, mf: null, screen: null }), '#/backtest?workbench=rotation')
  assert.equal(patchHashQuery('#/backtest?workbench=multifactor&mf=%7B%7D&screen=%5B%5D', 'backtest', { workbench: null, strategy: null, universe: null, mf: null, screen: null }), '#/backtest')
})

test('patching a hash of another page starts from an empty query', () => {
  assert.equal(patchHashQuery('#/screener?x=1', 'portfolio', { id: '3' }), '#/portfolio?id=3')
  assert.equal(patchHashQuery('#/portfolio?id=2', 'portfolio', { id: '5' }), '#/portfolio?id=5')
})

test('replaceHashQuery only rewrites the current page and never adds history entries', () => {
  const calls = []
  globalThis.location = { hash: '#/overview?tab=trend' }
  globalThis.history = { state: { k: 1 }, replaceState: (state, _title, url) => { calls.push([state, url]); globalThis.location.hash = url } }
  try {
    replaceHashQuery('overview', { tab: 'brief' })
    assert.deepEqual(calls, [[{ k: 1 }, '#/overview?tab=brief']])
    replaceHashQuery('overview', { tab: 'brief' })
    assert.equal(calls.length, 1, 'unchanged hash is not rewritten')
    replaceHashQuery('portfolio', { id: '3' })
    assert.equal(calls.length, 1, 'another page is never rewritten')
  } finally {
    delete globalThis.location
    delete globalThis.history
  }
})
