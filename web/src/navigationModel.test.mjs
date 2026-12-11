import assert from 'node:assert/strict'
import test from 'node:test'
import {
  LEGACY_ROUTES, PAGE_META, WORKSPACES, activeWorkspaceKey, breadcrumbGroup, breadcrumbLabel, clicksToReach, disabledModuleOf,
  isPageHash, pageHref, resolveHash, topNavItems, visibleSubpages,
} from './navigationModel.ts'
import { MODULE_DEFS, defaultModules, minimalModules, withModuleDefaults } from './moduleCatalog.ts'

const allOn = { backtest: true, portfolio: true, sim: true, notes: true, crypto: true, predict: true }
const allOff = { backtest: false, portfolio: false, sim: false, notes: false, crypto: false, predict: false }

test('every page belongs to exactly one workspace and all 23 routes are declared once', () => {
  assert.equal(PAGE_META.length, 23)
  const declared = WORKSPACES.flatMap((ws) => ws.pages)
  assert.equal(new Set(declared).size, declared.length, 'no page listed twice')
  assert.deepEqual([...declared].sort(), PAGE_META.map((page) => page.path).sort())
  for (const page of PAGE_META) {
    const owner = WORKSPACES.find((ws) => ws.pages.includes(page.path))
    assert.equal(owner?.key, page.workspace, `${page.path} workspace mismatch`)
  }
  const routes = PAGE_META.map((page) => page.route)
  assert.equal(new Set(routes).size, routes.length, 'routes are unique')
})

test('top navigation follows plan section 6.1: eight first-level entries in order', () => {
  assert.deepEqual(WORKSPACES.map((ws) => ws.label), ['今日', '自选与看盘', '资讯', '选股', '策略与战绩', '组合与模拟盘', '研究', '系统'])
  assert.deepEqual(WORKSPACES.filter((ws) => ws.display === 'primary').map((ws) => ws.key), ['today', 'watch', 'news', 'screener', 'strategy', 'portfolio'])
  assert.equal(WORKSPACES.find((ws) => ws.key === 'research').display, 'menu')
  assert.equal(WORKSPACES.find((ws) => ws.key === 'system').display, 'icon')
  const routeOf = Object.fromEntries(PAGE_META.map((page) => [page.path, page.route]))
  assert.equal(routeOf.overview, 'today')
  assert.equal(routeOf.quote, 'watch')
  assert.equal(routeOf.news, 'news')
  assert.equal(routeOf.screener, 'screener')
  assert.ok(routeOf.backtest.startsWith('strategy') && routeOf.signals.startsWith('strategy'))
  assert.ok(['portfolio', 'sim', 'calendar'].every((path) => routeOf[path].startsWith('portfolio')))
  assert.equal(routeOf.research, 'research')
  assert.ok(['history', 'temperature-lab', 'factors', 'combo', 'ai', 'notes', 'crypto', 'predict'].every((path) => routeOf[path].startsWith('research/')))
  assert.ok(['data', 'plugins', 'settings'].every((path) => routeOf[path].startsWith('system/')))
})

test('every canonical route resolves to its own page and stays canonical', () => {
  for (const page of PAGE_META) {
    const hash = `#/${page.route}`
    const resolved = resolveHash(hash)
    assert.equal(resolved.page, page.path, hash)
    assert.equal(resolved.canonical, hash, `${hash} is already canonical`)
    assert.deepEqual(resolved.rest, [])
    assert.equal(pageHref(page.path), hash)
    assert.ok(isPageHash(hash, page.path))
  }
})

test('every legacy hash opens the matching new page (old bookmarks keep working)', () => {
  const cases = {
    '': ['overview', '#/today'],
    '#': ['overview', '#/today'],
    '#/': ['overview', '#/today'],
    '#/overview': ['overview', '#/today'],
    '#/market': ['overview', '#/today'],
    '#/quote': ['quote', '#/watch'],
    '#/funds': ['funds', '#/watch/funds'],
    '#/watch': ['quote', '#/watch'],
    '#/screener': ['screener', '#/screener'],
    '#/backtest': ['backtest', '#/strategy/backtest'],
    '#/signals': ['signals', '#/strategy/signals'],
    '#/strategy': ['signals', '#/strategy/signals'],
    '#/history': ['history', '#/research/history'],
    '#/temperature-lab': ['temperature-lab', '#/research/temperature-lab'],
    '#/ai': ['ai', '#/research/ai'],
    '#/notes': ['notes', '#/research/notes'],
    '#/crypto': ['crypto', '#/research/crypto'],
    '#/predict': ['predict', '#/research/predict'],
    '#/global': ['crypto', '#/research/crypto'],
    '#/research': ['research', '#/research'],
    '#/factors': ['factors', '#/research/factors'],
    '#/combo': ['combo', '#/research/combo'],
    '#/portfolio': ['sim', '#/portfolio'],
    '#/portfolio/sim': ['sim', '#/portfolio'],
    '#/portfolio/plans': ['portfolio', '#/portfolio/plans'],
    '#/sim': ['sim', '#/portfolio'],
    '#/calendar': ['calendar', '#/portfolio/calendar'],
    '#/data': ['data', '#/system/data'],
    '#/quality': ['data', '#/system/data'],
    '#/system/quality': ['data', '#/system/data'],
    '#/plugins': ['plugins', '#/system/plugins'],
    '#/settings': ['settings', '#/system/settings'],
    '#/system': ['data', '#/system/data'],
  }
  for (const [hash, [page, canonical]] of Object.entries(cases)) {
    const resolved = resolveHash(hash)
    assert.equal(resolved.page, page, `${hash} page`)
    assert.equal(resolved.canonical, canonical, `${hash} canonical`)
  }
  // 别名表里的每个旧首段都指向一个真实页面路由。
  for (const [old, next] of Object.entries(LEGACY_ROUTES)) {
    assert.ok(PAGE_META.some((page) => page.route === next), `${old} → ${next} is a real route`)
  }
  // 页面键都可以作为 hash 打开（原来的页面键，加上研究首页、因子研究、多策略母组合）；
  // #/portfolio 例外：V15 起它就是合并后的“组合与模拟盘”落地页，目标组合带 ?id= 时仍直达。
  for (const page of PAGE_META.filter((item) => item.path !== 'news' && item.path !== 'portfolio')) {
    assert.equal(resolveHash(`#/${page.path}`).page, page.path, `#/${page.path}`)
  }
})

test('legacy hashes keep their parameters and sub paths', () => {
  const cases = {
    '#/quote?code=600519': ['quote', '#/watch?code=600519', []],
    '#/quote?kind=fund&code=510300&date=2026-01-05': ['quote', '#/watch?kind=fund&code=510300&date=2026-01-05', []],
    '#/quote/stock/600519': ['quote', '#/watch/stock/600519', ['stock', '600519']],
    '#/quote/fund/510300': ['quote', '#/watch/fund/510300', ['fund', '510300']],
    '#/overview?tab=brief&date=2026-01-02': ['overview', '#/today?tab=brief&date=2026-01-02', []],
    '#/overview?sync=12': ['overview', '#/today?sync=12', []],
    '#/backtest?workbench=custom&strategy=7': ['backtest', '#/strategy/backtest?workbench=custom&strategy=7', []],
    '#/strategy?workbench=custom&strategy=7': ['backtest', '#/strategy/backtest?workbench=custom&strategy=7', []],
    '#/strategy?workbench=rotation': ['backtest', '#/strategy/backtest?workbench=rotation', []],
    '#/backtest?workbench=combo': ['combo', '#/research/combo', []],
    '#/strategy/backtest?workbench=combo': ['combo', '#/research/combo', []],
    '#/strategy?workbench=combo': ['combo', '#/research/combo', []],
    '#/settings?tab=ai': ['settings', '#/system/settings?tab=ai', []],
    '#/crypto?symbol=BTCUSDT&venue=okx': ['crypto', '#/research/crypto?symbol=BTCUSDT&venue=okx', []],
    '#/predict/some-event-slug': ['predict', '#/research/predict/some-event-slug', ['some-event-slug']],
    '#/predict/acct/3': ['predict', '#/research/predict/acct/3', ['acct', '3']],
    '#/portfolio?id=3': ['portfolio', '#/portfolio/plans?id=3', []],
    '#/portfolio/sim?action=rebalance': ['sim', '#/portfolio?action=rebalance', []],
    '#/sim?action=rebalance': ['sim', '#/portfolio?action=rebalance', []],
    '#/sim?code=600519&name=%E8%8C%85%E5%8F%B0&action=buy': ['sim', '#/portfolio?code=600519&name=%E8%8C%85%E5%8F%B0&action=buy', []],
    '#/ai?session=5': ['ai', '#/research/ai?session=5', []],
    '#/market?tab=trend': ['overview', '#/today?tab=trend', []],
  }
  for (const [hash, [page, canonical, rest]] of Object.entries(cases)) {
    const resolved = resolveHash(hash)
    assert.equal(resolved.page, page, `${hash} page`)
    assert.equal(resolved.canonical, canonical, `${hash} canonical`)
    assert.deepEqual(resolved.rest, rest, `${hash} rest`)
  }
})

test('new watch routes accept kind/code and a bare code; funds wins over the code slot', () => {
  assert.deepEqual(resolveHash('#/watch/stock/600519').rest, ['stock', '600519'])
  assert.deepEqual(resolveHash('#/watch/600519').rest, ['600519'])
  assert.equal(resolveHash('#/watch/funds').page, 'funds')
  assert.equal(resolveHash('#/watch/funds?code=000001').canonical, '#/watch/funds?code=000001')
  assert.equal(resolveHash('#/news/42').page, 'news')
  assert.deepEqual(resolveHash('#/news/42').rest, ['42'])
})

test('unknown routes fall back to Today, unknown sub routes to the workspace default page', () => {
  assert.equal(resolveHash('#/nope').page, 'overview')
  assert.equal(resolveHash('#/nope').canonical, '#/today')
  assert.equal(resolveHash('#/research/valuation').page, 'valuation', 'V8: the old home valuation radar, thermometer and brief live on their own research page')
  assert.equal(resolveHash('#/research/valuation?tab=brief').canonical, '#/research/valuation?tab=brief')
  assert.equal(resolveHash('#/research/global').canonical, '#/research/crypto')
  assert.equal(resolveHash('#/research').page, 'research', 'V16: the research workspace has its own home page')
  assert.ok(!resolveHash('#/research').bare)
  assert.ok(!resolveHash('#/research/ai').bare)
  assert.equal(resolveHash('#/research/nope').page, 'research', 'unknown research sub routes fall back to the research home')
  assert.equal(resolveHash('#/research/nope?x=1').canonical, '#/research?x=1')
  assert.deepEqual(resolveHash('#/research/nope').rest, [], 'the exact research home route never swallows trailing segments')
  assert.equal(resolveHash('#/system/unknown?x=1').canonical, '#/system/data?x=1')
})

test('pageHref builds canonical links with optional queries', () => {
  assert.equal(pageHref('backtest', 'workbench=custom'), '#/strategy/backtest?workbench=custom')
  assert.equal(pageHref('settings', { tab: 'ai' }), '#/system/settings?tab=ai')
  assert.equal(pageHref('quote', new URLSearchParams({ kind: 'stock', code: '600519' })), '#/watch?kind=stock&code=600519')
  assert.equal(pageHref('overview', ''), '#/today')
  assert.equal(pageHref('nope'), '#/today')
})

test('breadcrumbs, highlight and subnav share one source', () => {
  const cases = {
    portfolio: ['组合与模拟盘', 'portfolio'],
    sim: ['组合与模拟盘', 'portfolio'],
    calendar: ['组合与模拟盘', 'portfolio'],
    backtest: ['策略与战绩', 'strategy'],
    signals: ['策略与战绩', 'strategy'],
    'temperature-lab': ['研究', 'research'],
    notes: ['研究', 'research'],
    ai: ['研究', 'research'],
    history: ['研究', 'research'],
    research: ['研究', 'research'],
    factors: ['研究', 'research'],
    combo: ['研究', 'research'],
    funds: ['自选与看盘', 'watch'],
    quote: ['自选与看盘', 'watch'],
    predict: ['研究', 'research'],
    plugins: ['系统', 'system'],
    settings: ['系统', 'system'],
  }
  for (const [path, [group, key]] of Object.entries(cases)) {
    assert.equal(breadcrumbGroup(path), group, `${path} breadcrumb`)
    assert.equal(activeWorkspaceKey(path), key, `${path} highlight`)
    assert.ok(visibleSubpages(key, allOn).some((page) => page.path === path), `${path} reachable from its workspace`)
  }
  assert.equal(breadcrumbLabel('quote'), '看盘')
})

test('sub pages filter by module switches', () => {
  const paths = (key, modules = allOn) => visibleSubpages(key, modules).map((page) => page.path)
  assert.deepEqual(paths('watch'), ['quote', 'funds'])
  assert.deepEqual(paths('strategy'), ['signals', 'backtest'], 'V14: track record overview first')
  assert.deepEqual(paths('strategy', allOff), ['signals'])
  assert.deepEqual(paths('portfolio'), ['sim', 'portfolio', 'calendar'])
  assert.deepEqual(paths('portfolio', { ...allOn, portfolio: false }), ['sim'], 'sim stays reachable when portfolio is off')
  assert.deepEqual(paths('portfolio', allOff), [])
  assert.deepEqual(paths('research'), ['research', 'valuation', 'history', 'temperature-lab', 'factors', 'combo', 'ai', 'notes', 'crypto', 'predict'])
  assert.deepEqual(paths('research', allOff), ['research', 'valuation', 'history', 'factors', 'ai'], 'research home, valuation, valuation history, factors and AI stay with every module off')
  assert.deepEqual(paths('research', defaultModules()).filter((path) => path === 'crypto' || path === 'predict'), [], 'D2: crypto and Polymarket are off by default')
  assert.deepEqual(paths('system', allOff), ['data', 'plugins', 'settings'])
})

test('all eight first-level entries stay visible even when their modules are off', () => {
  for (const modules of [allOn, allOff, defaultModules()]) {
    const items = topNavItems(modules)
    assert.equal(items.length, 8)
    for (const item of items) assert.equal(item.href, pageHref(item.entry))
  }
  const off = Object.fromEntries(topNavItems(allOff).map((item) => [item.key, item]))
  assert.equal(off.portfolio.entry, 'sim', 'all modules off: entry shows the enable notice')
  assert.deepEqual(off.portfolio.items, [])
  assert.equal(off.strategy.entry, 'signals', 'backtest off: strategy still lands on the track record overview')
  const on = Object.fromEntries(topNavItems(allOn).map((item) => [item.key, item]))
  assert.equal(on.strategy.entry, 'signals')
  assert.equal(on.portfolio.entry, 'sim', 'V15: #/portfolio lands on holdings and the paper account')
  assert.equal(topNavItems({ ...allOn, sim: false }).find((item) => item.key === 'portfolio').entry, 'portfolio')
  assert.equal(topNavItems({ ...allOn, portfolio: false }).find((item) => item.key === 'portfolio').entry, 'sim')
})

test('every first-level page is one click away; menus and sub pages two', () => {
  for (const modules of [allOn, allOff]) {
    for (const item of topNavItems(modules).filter((nav) => nav.display === 'primary' && nav.items.length)) {
      assert.equal(clicksToReach(item.entry, modules), 1, `${item.key} entry`)
    }
  }
  for (const page of PAGE_META) assert.ok(clicksToReach(page.path, allOn) <= 2, `${page.path} needs ${clicksToReach(page.path, allOn)} clicks`)
  for (const page of PAGE_META.filter((item) => !item.moduleKey)) assert.ok(clicksToReach(page.path, allOff) <= 2, `${page.path} always reachable`)
  for (const path of ['overview', 'quote', 'news', 'screener', 'signals', 'sim']) assert.equal(clicksToReach(path, allOn), 1, path)
  assert.equal(clicksToReach('portfolio', allOn), 2)
  assert.equal(clicksToReach('backtest', allOn), 2)
  assert.equal(clicksToReach('signals', allOff), 1)
  assert.equal(clicksToReach('ai', allOn), 2)
  assert.equal(clicksToReach('research', allOn), 2, 'research home is the first item of the research menu')
  assert.equal(clicksToReach('factors', allOff), 2)
  assert.equal(clicksToReach('settings', allOn), 2)
  assert.equal(clicksToReach('sim', allOff), Infinity)
})

test('deep links to a disabled module report the module instead of redirecting', () => {
  assert.equal(disabledModuleOf('sim', { ...allOn, sim: false }), 'sim')
  assert.equal(disabledModuleOf('sim', allOn), null)
  assert.equal(disabledModuleOf('calendar', { portfolio: false }), 'portfolio')
  assert.equal(disabledModuleOf('temperature-lab', { backtest: false }), 'backtest')
  assert.equal(disabledModuleOf('combo', { backtest: false }), 'backtest')
  assert.equal(disabledModuleOf('research', {}), null)
  assert.equal(disabledModuleOf('crypto', defaultModules()), 'crypto', 'D2: crypto deep links show the enable notice by default')
  assert.equal(disabledModuleOf('predict', defaultModules()), 'predict')
  assert.equal(disabledModuleOf('overview', {}), null, 'always-on pages are never disabled')
  assert.equal(disabledModuleOf('news', {}), null)
  assert.equal(disabledModuleOf('nope', {}), null)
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

test('V3: modules default off like the backend, so their deep links show the enable notice', () => {
  assert.equal(disabledModuleOf('sim', defaultModules()), 'sim', 'simulated trading is off by default, matching the backend')
  assert.equal(disabledModuleOf('sim', { ...defaultModules(), sim: true }), null)
  assert.equal(disabledModuleOf('calendar', { portfolio: false }), 'portfolio')
  assert.equal(disabledModuleOf('overview', {}), null, 'always-on pages are never disabled')
  assert.equal(disabledModuleOf('nope', {}), null)
})
