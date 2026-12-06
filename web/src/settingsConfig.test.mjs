import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import { mergeConfigSection, parseList, readPerpForm, saveResultMessage, validatePerpForm, withCryptoPerp, withNetworkDraft } from './settingsConfig.mjs'

const baseConfig = () => ({
  listen: '127.0.0.1:8080', allowedHosts: [], httpProxy: '', backfillStart: '2005-01-01',
  crypto: { primary: 'auto', symbols: ['BTCUSDT'], perp: { enabled: false, venues: [], symbols: [], history: { '1h': 180 }, fundingDays: 90, oiPeriod: '1H', oiDays: 30 } },
  news: { enabled: true, sources: ['sina_724'] },
})

test('cross-card saves merge onto the latest snapshot instead of overwriting each other', () => {
  // ConfigPanel 打开时的网络草稿
  const draft = { httpProxy: 'http://127.0.0.1:7890', listen: '127.0.0.1:8080', backfillStart: '2010-01-01', allowedHosts: 'a.local, b.local' }
  // 期间另一张卡片保存了新闻源与默认交易所，共享状态已更新
  let latest = mergeConfigSection(baseConfig(), { news: { enabled: true, sources: ['sina_724', 'ths_724'] } })
  latest = mergeConfigSection(latest, { crypto: { ...latest.crypto, primary: 'okx' } })
  const body = withNetworkDraft(latest, draft)
  assert.deepEqual(body.news.sources, ['sina_724', 'ths_724'], 'news change survives the network save')
  assert.equal(body.crypto.primary, 'okx')
  assert.equal(body.httpProxy, 'http://127.0.0.1:7890')
  assert.deepEqual(body.allowedHosts, ['a.local', 'b.local'])
  assert.equal(body.backfillStart, '2010-01-01')
})

test('parseList trims, splits on commas/whitespace, dedupes and upper-cases', () => {
  assert.deepEqual(parseList(' btcusdt,ethusdt，btcusdt  sol-usdt '), ['BTCUSDT', 'ETHUSDT', 'SOL-USDT'])
  assert.deepEqual(parseList('Host.Local a', false), ['Host.Local', 'a'])
  assert.deepEqual(parseList(null), [])
})

test('perp form reads defaults, validates input and keeps advanced fields when saving', () => {
  const cfg = baseConfig()
  const form = readPerpForm(cfg)
  assert.deepEqual(form, { enabled: false, venues: ['okx'], symbolsText: 'BTCUSDT, ETHUSDT, SOLUSDT' })
  assert.equal(validatePerpForm(form), '', 'disabled form is always valid')
  assert.match(validatePerpForm({ enabled: true, venues: [], symbolsText: 'BTCUSDT' }), /交易所/)
  assert.match(validatePerpForm({ enabled: true, venues: ['okx'], symbolsText: ' ' }), /品种/)
  assert.match(validatePerpForm({ enabled: true, venues: ['okx'], symbolsText: 'BTC-USD' }), /格式/)
  const saved = withCryptoPerp(cfg, { enabled: true, venues: ['binance', 'okx', 'bybit'], symbolsText: 'btcusdt, ethusdt' })
  assert.deepEqual(saved.crypto.perp.venues, ['okx', 'binance'], 'known venues only, canonical order')
  assert.deepEqual(saved.crypto.perp.symbols, ['BTCUSDT', 'ETHUSDT'])
  assert.equal(saved.crypto.perp.enabled, true)
  assert.equal(saved.crypto.perp.fundingDays, 90)
  assert.deepEqual(saved.crypto.perp.history, { '1h': 180 })
  assert.deepEqual(saved.crypto.symbols, ['BTCUSDT'], 'spot config untouched')
  assert.deepEqual(saved.news, cfg.news)
  assert.deepEqual(readPerpForm(saved), { enabled: true, venues: ['okx', 'binance'], symbolsText: 'BTCUSDT, ETHUSDT' })
})

test('save result message surfaces reload warnings before restart hints', () => {
  assert.equal(saveResultMessage({ warnings: ['热重载失败'] }, '已保存').level, 'error')
  assert.deepEqual(saveResultMessage({ restartRequired: true, restartKeys: ['polymarket.book'] }, '已保存'), { level: 'info', text: '已保存；polymarket.book将在重启后生效' })
  assert.deepEqual(saveResultMessage({ warnings: null }, '已保存'), { level: 'success', text: '已保存' })
})

test('Settings owns the single AppConfig state and exposes load errors with retry', async () => {
  const settings = await readFile(new URL('./Settings.tsx', import.meta.url), 'utf8')
  const panel = await readFile(new URL('./ConfigPanel.tsx', import.meta.url), 'utf8')
  const types = await readFile(new URL('./api/types.ts', import.meta.url), 'utf8')
  assert.match(settings, /<ConfigPanel resp=\{cfgResp\} onConfigSaved=\{applySaved\}/)
  assert.match(settings, /系统配置加载失败/)
  assert.match(settings, /onClick=\{loadConfig\}/)
  assert.match(settings, /id="crypto-perp"/)
  assert.doesNotMatch(panel, /api\.appConfig\(\)/, 'ConfigPanel no longer loads its own copy')
  assert.match(panel, /withNetworkDraft\(resp\.config, draft\)/)
  assert.match(types, /perp\?: CryptoPerpConfig/)
  assert.match(types, /llmTags\?: boolean/)
})

test('news drawer is height-bounded, scrollable and closes on Escape / outside click', async () => {
  const app = await readFile(new URL('./App.tsx', import.meta.url), 'utf8')
  const store = await readFile(new URL('./newsStore.tsx', import.meta.url), 'utf8')
  assert.match(app, /max-h-\[calc\(100vh-5\.5rem\)\][^"]*flex-col|flex-col[^"]*max-h-\[calc\(100vh-5\.5rem\)\]/)
  assert.match(app, /event\.key === 'Escape'/)
  assert.match(app, /pointerdown/)
  assert.match(app, /<NewsList scroll \/>/)
  assert.match(store, /min-h-0 flex-1 overflow-y-auto/)
  assert.match(store, /!drawerOpenRef\.current/)
  assert.match(store, /新闻加载失败/)
  assert.doesNotMatch(store, /catch \{ if \(reset\) \{ itemsRef\.current = \[\]; setItems\(\[\]\) \} \}/, 'failures no longer pretend to be an empty list')
})

test('style and rendering fixes: .input, Screener tab-btn, non-mutating calendar sort', async () => {
  const styles = await readFile(new URL('./styles.css', import.meta.url), 'utf8')
  const screener = await readFile(new URL('./Screener.tsx', import.meta.url), 'utf8')
  const calendar = await readFile(new URL('./EventCalendar.tsx', import.meta.url), 'utf8')
  assert.match(styles, /\n  \.input \{/)
  assert.match(screener, /className=\{`tab-btn \$\{!research \? 'on' : ''\}`\}/)
  // P10-A2：排序抽到 eventCalendarView.mjs 的 sortEvents，仍须复制后再排序、不原地修改状态
  const calendarView = await readFile(new URL('./eventCalendarView.mjs', import.meta.url), 'utf8')
  assert.match(calendar, /sortEvents\(/)
  assert.match(calendarView, /\[\.\.\.\(items \?\? \[\]\)\]\.sort\(/)
  assert.doesNotMatch(calendar, /\{items\.sort\(/)
})
