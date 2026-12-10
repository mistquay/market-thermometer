import assert from 'node:assert/strict'
import test from 'node:test'
import {
  PAGE_META, WORKSPACES, activeWorkspaceKey, breadcrumbGroup, breadcrumbLabel, canonicalPath, clicksToReach,
  disabledModuleOf, fallbackPath, visibleSubpages, visibleWorkspaceNavigation, visibleWorkspaces,
} from './navigationModel.ts'
import { MODULE_DEFS, defaultModules, minimalModules, withModuleDefaults } from './moduleCatalog.ts'

const allOn = { backtest: true, portfolio: true, sim: true, notes: true, crypto: true, predict: true }
const allOff = { backtest: false, portfolio: false, sim: false, notes: false, crypto: false, predict: false }

const workspace = [
  { path: 'overview' },
  { path: 'quote' },
  { path: 'screener' },
  { path: 'backtest', moduleKey: 'backtest' },
  { path: 'portfolio', moduleKey: 'portfolio' },
  { path: 'global', moduleKey: 'global' },
  { path: 'data' },
]

test('legacy helper: default workspace renders all seven enabled entries', () => {
  assert.equal(visibleWorkspaceNavigation(workspace, { backtest: true, portfolio: true, crypto: true, predict: false }).length, 7)
})

test('global workspace stays visible when only Polymarket is enabled', () => {
  const legacy = visibleWorkspaceNavigation(workspace, { backtest: true, portfolio: true, crypto: false, predict: true })
  assert.ok(legacy.some((item) => item.path === 'global'))
  const visible = visibleWorkspaces({ ...allOn, crypto: false })
  const global = visible.find((item) => item.key === 'global')
  assert.equal(global?.entry, 'predict', 'sidebar entry points at the first enabled sub page')
})

test('every page belongs to exactly one workspace and all 19 routes are declared once', () => {
  assert.equal(PAGE_META.length, 19)
  const declared = WORKSPACES.flatMap((ws) => ws.pages)
  assert.equal(new Set(declared).size, declared.length, 'no page listed twice')
  assert.deepEqual([...declared].sort(), PAGE_META.map((page) => page.path).sort())
  for (const page of PAGE_META) {
    const owner = WORKSPACES.find((ws) => ws.pages.includes(page.path))
    assert.equal(owner?.key, page.workspace, `${page.path} workspace mismatch`)
  }
  assert.equal(WORKSPACES.length, 7)
})

test('breadcrumbs, sidebar highlight and subnav share one source (former orphan pages)', () => {
  const cases = {
    portfolio: ['组合与模拟盘', 'portfolio'],
    sim: ['组合与模拟盘', 'portfolio'],
    calendar: ['组合与模拟盘', 'portfolio'],
    'temperature-lab': ['策略工作台', 'strategy'],
    notes: ['策略工作台', 'strategy'],
    ai: ['策略工作台', 'strategy'],
    funds: ['看盘', 'watch'],
    quote: ['看盘', 'watch'],
    predict: ['全球市场', 'global'],
    quality: ['系统', 'system'],
    plugins: ['系统', 'system'],
    settings: ['系统', 'system'],
  }
  for (const [path, [group, key]] of Object.entries(cases)) {
    assert.equal(breadcrumbGroup(path), group, `${path} breadcrumb`)
    assert.equal(activeWorkspaceKey(path), key, `${path} sidebar highlight`)
    assert.ok(visibleSubpages(key, allOn).some((page) => page.path === path), `${path} reachable from subnav`)
  }
  assert.equal(breadcrumbLabel('quote'), 'K 线')
})

test('workspace subnav lists match the phase-9 spec and filter by module switches', () => {
  const paths = (key, modules = allOn) => visibleSubpages(key, modules).map((page) => page.path)
  assert.deepEqual(paths('market'), ['overview', 'history', 'signals'])
  assert.deepEqual(paths('watch'), ['quote', 'funds'])
  assert.deepEqual(paths('strategy'), ['backtest', 'temperature-lab', 'ai', 'notes'])
  assert.deepEqual(paths('portfolio'), ['portfolio', 'sim', 'calendar'])
  assert.deepEqual(paths('global'), ['crypto', 'predict'])
  assert.deepEqual(paths('system'), ['data', 'quality', 'plugins', 'settings'])
  assert.deepEqual(paths('strategy', { ...allOn, backtest: false }), ['ai', 'notes'])
  assert.deepEqual(paths('strategy', allOff), ['ai'], 'P10-C1 AI copilot stays reachable with every module off')
  assert.deepEqual(paths('portfolio', { ...allOn, portfolio: false }), ['sim'], 'sim stays reachable when portfolio is off')
})

test('all 19 pages are reachable within two clicks when modules are enabled', () => {
  for (const page of PAGE_META) {
    assert.ok(clicksToReach(page.path, allOn) <= 2, `${page.path} needs ${clicksToReach(page.path, allOn)} clicks`)
  }
  for (const page of PAGE_META.filter((item) => !item.moduleKey)) {
    assert.ok(clicksToReach(page.path, allOff) <= 2, `${page.path} always reachable`)
  }
  assert.equal(clicksToReach('sim', allOff), Infinity)
  assert.equal(visibleWorkspaces(allOff).length, 5)
  assert.equal(clicksToReach('ai', allOn), 2)
  assert.equal(clicksToReach('ai', allOff), 1)
  assert.equal(breadcrumbLabel('ai'), 'AI 副驾')
})

test('disabled pages fall back to an enabled sibling before the home page', () => {
  assert.equal(fallbackPath('crypto', { ...allOn, crypto: false }), 'predict')
  assert.equal(fallbackPath('portfolio', { ...allOn, portfolio: false }), 'sim')
  assert.equal(fallbackPath('sim', allOff), 'overview')
  assert.equal(canonicalPath('global'), 'crypto')
  assert.equal(canonicalPath('nope'), 'overview')
})

test('module catalog is shared and includes TDX home cards', () => {
  const keys = MODULE_DEFS.map((def) => def.key)
  for (const key of ['backtest', 'portfolio', 'sim', 'notes', 'crypto', 'predict', 'tdxUnusual', 'tdxTopBoard']) assert.ok(keys.includes(key), key)
  for (const page of PAGE_META.filter((item) => item.moduleKey)) assert.ok(keys.includes(page.moduleKey), `${page.path} module defined`)
  assert.equal(defaultModules().tdxUnusual, true)
  assert.deepEqual(withModuleDefaults({ tdxUnusual: false, futureModule: true }).futureModule, true)
  assert.equal(withModuleDefaults({ tdxUnusual: false }).tdxUnusual, false)
})

test('minimal mode turns off every known module but keeps unknown future keys', () => {
  const next = minimalModules({ backtest: true, tdxTopBoard: true, futureModule: true })
  for (const def of MODULE_DEFS) assert.equal(next[def.key], false, def.key)
  assert.equal(next.futureModule, true)
})

test('deep links to a disabled module report the module instead of redirecting', () => {
  assert.equal(disabledModuleOf('sim', defaultModules()), 'sim', 'simulated trading is off by default, matching the backend')
  assert.equal(disabledModuleOf('sim', { ...defaultModules(), sim: true }), null)
  assert.equal(disabledModuleOf('calendar', { portfolio: false }), 'portfolio')
  assert.equal(disabledModuleOf('overview', {}), null, 'always-on pages are never disabled')
  assert.equal(disabledModuleOf('nope', {}), null)
})
