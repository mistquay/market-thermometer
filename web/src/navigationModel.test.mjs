import assert from 'node:assert/strict'
import test from 'node:test'
import { visibleWorkspaceNavigation } from './navigationModel.ts'

const workspace = [
  { path: 'overview' },
  { path: 'quote' },
  { path: 'screener' },
  { path: 'backtest', moduleKey: 'backtest' },
  { path: 'portfolio', moduleKey: 'portfolio' },
  { path: 'global', moduleKey: 'global' },
  { path: 'data' },
]

test('default workspace renders all seven enabled entries', () => {
  assert.equal(visibleWorkspaceNavigation(workspace, {
    backtest: true,
    portfolio: true,
    crypto: true,
    predict: false,
  }).length, 7)
})

test('global workspace stays visible when only Polymarket is enabled', () => {
  const visible = visibleWorkspaceNavigation(workspace, {
    backtest: true,
    portfolio: true,
    crypto: false,
    predict: true,
  })
  assert.ok(visible.some((item) => item.path === 'global'))
})
