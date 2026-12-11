import test from 'node:test'
import assert from 'node:assert/strict'
import {
  ACTION_DEFS, actionEntries, arrangePalette, askAIEntry, askAIQuestion, matchScore, SECTION_ORDER, settingEntries, settingEntryHref,
} from './paletteActions.ts'
import { PAGE_META } from './navigationModel.ts'

const allPages = new Set(PAGE_META.map((p) => p.path))
const env = (extra = {}) => ({ pages: allPages, ...extra })
const maotai = { kind: 'stock', code: '600519', name: '贵州茅台' }

test('匹配打分：标题开头 < 标题包含 < 搜索词 < 去掉“这只”后命中', () => {
  assert.equal(matchScore('回测', '回测这只', ''), 0)
  assert.equal(matchScore('这只', '回测这只', ''), 1)
  assert.equal(matchScore('通知阈值', '资讯弹出阈值', '通知阈值 弹窗'), 2)
  assert.equal(matchScore('回测这只', '策略回测', 'backtest 回测'), 3)
  assert.equal(matchScore('完全无关', '策略回测', 'backtest'), null)
  assert.equal(matchScore('', '任何标题'), 3)
})

test('动作注册表：有当前股票时标题带代码与名称，写操作是 watch-add（执行前确认）', () => {
  const items = actionEntries('加自选', env(), maotai)
  assert.equal(items[0].title, '加入自选：600519 贵州茅台')
  assert.deepEqual(items[0].effect, { type: 'watch-add', target: maotai })
  const backtest = actionEntries('回测这只', env(), maotai)[0]
  assert.equal(backtest.title, '回测这只：600519 贵州茅台')
  assert.equal(backtest.score, 0)
  assert.deepEqual(backtest.effect, { type: 'href', href: '#/strategy/backtest?workbench=custom&target=stock%3A600519' })
  const alert = actionEntries('告警', env(), maotai)[0]
  assert.deepEqual(alert.effect, { type: 'alert', target: maotai })
})

test('动作注册表：没有对象时用兜底标题，不会对空对象执行写操作', () => {
  const items = actionEntries('', env())
  assert.ok(items.every((item) => item.effect.type !== 'watch-add'))
  assert.ok(items.some((item) => item.title.startsWith('加入自选（先打开')))
  assert.ok(items.some((item) => item.title === '新建盯盘告警' && item.effect.type === 'alert' && item.effect.target === undefined))
})

test('按建议调仓只打开模拟盘调仓预览，不直接下单', () => {
  const rebalance = actionEntries('调仓', env()).find((item) => item.key === 'action:rebalance')
  assert.ok(rebalance)
  assert.deepEqual(rebalance.effect, { type: 'href', href: '#/portfolio?action=rebalance' })
  // 注册表里除了“加自选”（watch-add，执行前确认）之外没有任何写接口类的动作。
  const effects = ACTION_DEFS.map((def) => def.effect(maotai, env()).type)
  assert.deepEqual([...new Set(effects)].sort(), ['alert', 'href', 'watch-add'])
})

test('动作按页面可用性隐藏：模拟盘、回测、云图没开或没上线时不列', () => {
  const pages = new Set([...allPages].filter((p) => p !== 'sim' && p !== 'backtest'))
  const keys = actionEntries('', env({ pages }), maotai, true).map((item) => item.key)
  assert.ok(!keys.some((k) => k.startsWith('action:rebalance')))
  assert.ok(!keys.some((k) => k.startsWith('action:backtest')))
  // 云图（v4 P6 已上线）：页面表里有 cloud 就列，去向带上代码；页面表里没有时不列。
  assert.ok(allPages.has('cloud'), 'v4 P6: the cloud page is part of the navigation')
  const cloud = actionEntries('云图', env(), maotai)
  assert.ok(cloud.length > 0)
  assert.deepEqual(cloud[0].effect, { type: 'href', href: '#/cloud?code=600519' })
  const noCloud = new Set([...allPages].filter((p) => p !== 'cloud'))
  assert.equal(actionEntries('云图', env({ pages: noCloud }), maotai).length, 0)
})

test('搜索命中的证券：只列适用这只的动作，加密交易对不能加自选', () => {
  const btc = { kind: 'crypto', code: 'BTCUSDT', name: '' }
  const keys = actionEntries('btc', env(), btc, true).map((item) => item.key)
  assert.ok(keys.includes('action:alert:crypto:BTCUSDT'))
  assert.ok(!keys.some((k) => k.startsWith('action:watch-add')))
})

test('设置项用 P7 的设置项注册表：通知阈值直达那一行（?item=），键唯一', () => {
  const [top] = settingEntries('通知阈值')
  assert.equal(top.title, '资讯弹出阈值')
  // “通知”是默认分组，不写 ?tab=；其余分组写 ?tab=。
  assert.deepEqual(top.effect, { type: 'href', href: '#/system/settings?item=news.notify.thresholds' })
  assert.equal(settingEntries('AI 模型')[0].effect.href, '#/system/settings?tab=ai&item=ai.provider')
  assert.equal(settingEntries('资讯源')[0].effect.href, '#/system/settings?tab=data&item=news.sources', 'S14：关资讯源一次搜索直达')
  assert.ok(settingEntries('永续').every((e) => e.key.startsWith('setting:crypto.perp')))
  assert.ok(settingEntries('模拟交易').some((e) => e.key === 'setting:module.sim'), 'module switches come from the registry too')
  assert.equal(new Set(settingEntries('设置', undefined, 999).map((s) => s.key)).size, settingEntries('设置', undefined, 999).length)
  assert.deepEqual(settingEntries(''), [])
  assert.equal(settingEntryHref({ key: 'httpProxy' }), '#/system/settings?tab=network&item=httpProxy')
})

test('问 AI：永远有一项；没配置模型时改成“配置 AI”', () => {
  assert.deepEqual(askAIQuestion('问 AI 这只为什么跌'), { explicit: true, question: '这只为什么跌' })
  assert.deepEqual(askAIQuestion('问ai：今天怎么样'), { explicit: true, question: '今天怎么样' })
  assert.deepEqual(askAIQuestion('AI 模型'), { explicit: false, question: 'AI 模型' })
  assert.deepEqual(askAIEntry('问 AI 这只为什么跌', 'yes').effect, { type: 'ask-ai', question: '这只为什么跌' })
  assert.equal(askAIEntry('为什么跌', 'error').title, '问 AI：为什么跌')
  assert.equal(askAIEntry('', 'loading').title, '问 AI（带上当前页面）')
  const off = askAIEntry('为什么跌', 'no')
  assert.match(off.title, /配置 AI/)
  assert.equal(off.effect.type, 'href')
  assert.match(off.effect.href, /tab=ai/)
})

test('分组排序：最好的组在前，问 AI 默认最后、“问 AI …”开头时最前', () => {
  const entry = (section, score, key = `${section}:${score}`) => ({ key, section, title: key, detail: '', effect: { type: 'href', href: '#/x' }, score })
  const ask = askAIEntry('通知阈值', 'yes')
  const list = arrangePalette({ 页面: [entry('页面', 3)], 设置项: [entry('设置项', 2)], 证券: [], '问 AI': [ask] }, '通知阈值')
  assert.deepEqual(list.map((e) => e.section), ['设置项', '页面', '问 AI'])
  const same = arrangePalette({ 页面: [entry('页面', 1)], 动作: [entry('动作', 1)], '问 AI': [ask] }, 'x')
  assert.deepEqual(same.map((e) => e.section), ['动作', '页面', '问 AI'])
  const explicit = arrangePalette({ 页面: [entry('页面', 0)], '问 AI': [askAIEntry('问 AI 为什么跌', 'yes')] }, '问 AI 为什么跌')
  assert.equal(explicit[0].section, '问 AI')
  assert.deepEqual(SECTION_ORDER, ['证券', '动作', '页面', '设置项', '问 AI'])
})

test('S19 三个查询：通知阈值命中设置项，回测这只命中动作，问 AI 排第一', () => {
  const ask = (q) => askAIEntry(q, 'yes')
  const pages = (q) => PAGE_META.flatMap((p) => {
    const score = matchScore(q, p.label, p.path)
    return score === null ? [] : [{ key: `page:${p.path}`, section: '页面', title: p.label, detail: '', effect: { type: 'href', href: '#/' }, score }]
  })
  const run = (q) => arrangePalette({ 动作: actionEntries(q, env(), maotai), 页面: pages(q), 设置项: settingEntries(q), '问 AI': [ask(q)] }, q)
  assert.match(run('通知阈值')[0].title, /通知|阈值/)
  assert.match(run('回测这只')[0].title, /^回测这只：600519/)
  assert.match(run('问 AI 这只为什么跌')[0].title, /^问 AI：这只为什么跌/)
})

test('术语举例：只在当前页面有 A 股或场内基金、且术语能举例时给 subject', async () => {
  const { termExampleSubject, TERM_EXAMPLE_KEYS } = await import('./ui/termExampleModel.ts')
  assert.equal(termExampleSubject('peTTM', { page: 'quote', kind: 'stock', code: '600519' }), 'peTTM:600519')
  assert.equal(termExampleSubject('dividendYield', { page: 'quote', kind: 'fund', code: '510300' }), 'dividendYield:510300')
  assert.equal(termExampleSubject('sharpe', { page: 'quote', kind: 'stock', code: '600519' }), '')
  assert.equal(termExampleSubject('peTTM', { page: 'quote', kind: 'index', code: '000300' }), '')
  assert.equal(termExampleSubject('peTTM', { page: 'overview' }), '')
  assert.equal(termExampleSubject('peTTM', undefined), '')
  // 能举例的术语都在术语表里（键与服务端 insight_term.go 一致）。
  const { GLOSSARY } = await import('./glossary.ts')
  for (const key of TERM_EXAMPLE_KEYS) assert.ok(key in GLOSSARY, key)
})
