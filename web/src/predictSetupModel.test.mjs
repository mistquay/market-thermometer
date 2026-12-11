import assert from 'node:assert/strict'
import test from 'node:test'
import { PM_PROXY_HINT, PROXY_SETTING_QUERY, pmEnableValue, pmFirstSyncing, pmSetupView, pmSyncProblem, pmUndoValue } from './predictSetupModel.ts'

const DEFAULT_SERIES = ['btc-up-or-down-5m', 'btc-up-or-down-15m']
const setup = (over = {}) => ({ configured: false, available: true, builtin: 'polymarket', defaultSeries: DEFAULT_SERIES, source: '', proxy: false, proxySet: false, reason: 'off', ...over })
const configured = (status = {}, over = {}) => ({
  configured: true, source: 'polymarket', series: DEFAULT_SERIES, stats: [], watched: [], book: { configured: false },
  status: { running: false, errors: 0, log: [], every: '10m0s', lastRun: '2026-12-11T10:00:00Z', ...status }, ...over,
})

test('availability: source empty → one-click enable; wrong source → switch back to the builtin; never sends people to the plugin market', () => {
  const off = pmSetupView(setup())
  assert.equal(off.kind, 'enable')
  assert.equal(off.action, '一键启用')
  assert.match(off.detail, /不需要钱包|只读/)
  const wrong = pmSetupView(setup({ reason: 'source', source: 'polymarket-old' }))
  assert.equal(wrong.kind, 'fix-source')
  assert.match(wrong.title, /polymarket-old/)
  for (const view of [off, wrong, pmSetupView(setup({ reason: 'pending', source: 'polymarket' })), pmSetupView(setup({ available: false }))]) {
    assert.doesNotMatch(JSON.stringify(view), /插件商店|插件市场|一键安装/, 'no dead end into an empty plugin market')
  }
})

test('availability: bad proxy and old backends are explained, not offered a broken button', () => {
  const proxy = pmSetupView(setup({ reason: 'proxy', source: 'polymarket', proxy: true, proxySet: true }))
  assert.equal(proxy.kind, 'proxy')
  assert.equal(proxy.settingKey, 'httpProxy')
  assert.equal(pmSetupView(setup({ reason: 'pending', source: 'polymarket' })).kind, 'pending')
  // 旧版后端只返回 { configured: false }：没有内置数据源，不显示启用按钮。
  const old = pmSetupView({ configured: false })
  assert.equal(old.kind, 'unavailable')
  assert.ok(!('action' in old))
})

test('enable flow: writes the builtin source, adds default series only when none are configured, undo restores the old source', () => {
  assert.deepEqual(pmEnableValue(setup(), []), { source: 'polymarket', series: DEFAULT_SERIES })
  assert.deepEqual(pmEnableValue(setup(), undefined), { source: 'polymarket', series: DEFAULT_SERIES })
  assert.deepEqual(pmEnableValue(setup(), ['eth-up-or-down-15m']), { source: 'polymarket' }, 'keeps the series the user chose')
  assert.deepEqual(pmEnableValue(setup({ builtin: '' }), ['x']), { source: 'polymarket' })
  const value = pmEnableValue(setup(), [])
  value.series.push('mutated')
  assert.deepEqual(setup().defaultSeries, DEFAULT_SERIES, 'default series is copied, not shared')
  assert.deepEqual(pmUndoValue(setup({ source: '' })), { source: '' })
  assert.deepEqual(pmUndoValue(setup({ reason: 'source', source: 'polymarket-old' })), { source: 'polymarket-old' })
})

test('no-proxy wording: a failed first sync with no events is explained as a network problem with the next step', () => {
  const noProxy = pmSyncProblem(configured({ errors: 6 }), 0)
  assert.equal(noProxy.kind, 'proxy-settings')
  assert.equal(noProxy.settingKey, 'httpProxy')
  assert.ok(noProxy.detail.includes(PM_PROXY_HINT))
  assert.match(noProxy.detail, /海外出站代理/)
  const proxyOff = pmSyncProblem(configured({ errors: 6 }, { proxySet: true, proxy: false }), 0)
  assert.equal(proxyOff.kind, 'proxy-on')
  const proxyOn = pmSyncProblem(configured({ errors: 6 }, { proxySet: true, proxy: true }), 0)
  assert.equal(proxyOn.kind, 'proxy-settings')
  assert.match(proxyOn.title, /经海外出站代理也连不上/)
  for (const p of [noProxy, proxyOff, proxyOn]) assert.doesNotMatch(p.detail, /dial tcp|timeout|context deadline/, 'no raw error strings')
})

test('no-proxy wording: occasional failures with local events, running syncs and clean syncs are not treated as a network problem', () => {
  assert.equal(pmSyncProblem(configured({ errors: 1 }), 120), null)
  assert.equal(pmSyncProblem(configured({ errors: 3, running: true }), 0), null)
  assert.equal(pmSyncProblem(configured({ errors: 0 }), 0), null)
})

test('first sync: the event list refreshes while the first round is still running', () => {
  assert.equal(pmFirstSyncing(null, 0), false)
  assert.equal(pmFirstSyncing(setup(), 0), false)
  assert.equal(pmFirstSyncing(configured({ running: true }), 0), true)
  assert.equal(pmFirstSyncing(configured({ running: false, lastRun: undefined }), 0), true, 'enabled but the first round has not started yet')
  assert.equal(pmFirstSyncing(configured({ running: false }), 0), false)
  assert.equal(pmFirstSyncing(configured({ running: true }), 5000), false, 'routine syncs with plenty of local data do not poll')
})

test('the “go to settings · network” link lands on the proxy row', async () => {
  const { pageHref } = await import('./navigationModel.ts')
  const { settingHref } = await import('./settings/settingsIndex.ts')
  assert.equal(pageHref('settings', PROXY_SETTING_QUERY), settingHref('httpProxy'))
  assert.equal(pageHref('settings', { tab: 'data', item: 'crypto.primary' }), settingHref('crypto.primary'), 'the crypto drawer link (CryptoDrawer.tsx) lands on the crypto row')
})
