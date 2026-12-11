import assert from 'node:assert/strict'
import test from 'node:test'
import { SCREENER_INIT } from '../screenerFilters.ts'
import {
  CONDITION_GROUPS, NUMBER_CHIPS, applyDraft, backtestKey, backtestProgressText, backtestRequest, chipFromAI, chipNotes,
  conditionChips, draftFromNL, editChipValue, groupCounts, removeChip, understoodText,
} from './nlModel.ts'

const s15 = {
  filters: { kind: 'stock', mvMin: '100', divYieldMin: '3', ret20Min: '-5', board: '881385' },
  sources: { kind: 'rule', mvMin: 'rule', divYieldMin: 'rule', ret20Min: 'rule', board: 'rule' },
  notes: { ret20Min: '“近20天没怎么跌”按近 20 个交易日跌幅不超过 5% 理解' },
}

test('an NL draft carries only the parsed conditions — no hidden default market-cap floor', () => {
  const draft = draftFromNL(s15)
  assert.equal(draft.mvMin, '100')
  const chips = conditionChips(draft, { 881385: '银行' })
  assert.deepEqual(chips.map((c) => c.label), ['板块：银行', '总市值 ≥ 100 亿', '近20日涨跌 ≥ -5%', '股息率 ≥ 3%'])
  assert.equal(understoodText(chips), '我理解的是：板块：银行、总市值 ≥ 100 亿、近20日涨跌 ≥ -5%、股息率 ≥ 3%。')
  // 只给了行业时，草稿里没有默认的“市值 ≥50 亿”
  const onlyIndustry = draftFromNL({ filters: { industry: '881394' } })
  assert.equal(onlyIndustry.mvMin, '')
  assert.deepEqual(conditionChips(onlyIndustry).map((c) => c.id), ['industry'])
})

test('unknown keys and non-numeric values from the server are dropped from the draft', () => {
  const draft = draftFromNL({ filters: { turnoverMin: '5', peMax: 'abc', pbMax: '2', aboveMa200: 'yes', watched: '1', kind: 'crypto' } })
  assert.equal(draft.pbMax, '2')
  assert.equal(draft.peMax, '')
  assert.equal(draft.aboveMa200, '')
  assert.equal(draft.watched, true)
  assert.equal(draft.kind, 'stock')
  assert.equal('turnoverMin' in draft, false)
})

test('chips can be removed and edited, and the sent filter follows the chips exactly', () => {
  let draft = draftFromNL(s15)
  const chips = conditionChips(draft)
  draft = removeChip(draft, chips.find((c) => c.id === 'ret20'))
  assert.equal(draft.ret20Min, '')
  draft = editChipValue(draft, 'divYieldMin', '4')
  assert.equal(draft.divYieldMin, '4')
  assert.equal(editChipValue(draft, 'divYieldMin', '四'), null)
  const applied = applyDraft({ ...SCREENER_INIT, asOf: '2024-09-18', sort: 'pe', desc: '0', factorWeights: { value: 50 } }, draft)
  assert.equal(applied.asOf, '2024-09-18')
  assert.equal(applied.sort, 'pe')
  assert.equal(applied.factorWeights, undefined)
  assert.deepEqual(conditionChips(applied).map((c) => c.id), conditionChips(draft).map((c) => c.id))
  const kindChip = conditionChips({ ...draft, kind: 'fund' }).find((c) => c.id === 'kind')
  assert.equal(removeChip({ ...draft, kind: 'fund' }, kindChip).kind, 'stock')
})

test('notes and AI marks follow the remaining chips', () => {
  const draft = draftFromNL(s15)
  const chips = conditionChips(draft)
  assert.deepEqual(chipNotes(chips, s15.notes), [s15.notes.ret20Min])
  const withoutRet = conditionChips(removeChip(draft, chips.find((c) => c.id === 'ret20')))
  assert.deepEqual(chipNotes(withoutRet, s15.notes), [])
  assert.equal(chipFromAI(chips[0], { board: 'ai' }), true)
  assert.equal(chipFromAI(chips[0], s15.sources), false)
})

test('conditions fall into the five groups; ranges count once', () => {
  assert.deepEqual(CONDITION_GROUPS.map((g) => g.label), ['估值', '规模', '走势', '财务', '行业'])
  const f = { ...SCREENER_INIT, peMin: '0', peMax: '20', pbMax: '1', amtMin: '5000', aboveMa200: '1', roeMin: '10', industry: '881394' }
  const chips = conditionChips(f)
  assert.deepEqual(groupCounts(chips), { valuation: 2, size: 2, trend: 1, finance: 1, industry: 1 })
  assert.equal(chips.length, 7)
  // 默认条件“总市值 ≥50 亿”本身也算一个已选条件
  assert.deepEqual(conditionChips(SCREENER_INIT).map((c) => c.label), ['总市值 ≥ 50 亿'])
  for (const d of NUMBER_CHIPS) assert.ok(CONDITION_GROUPS.some((g) => g.id === d.group))
})

test('backtest request mirrors the screener conditions and has a stable key', () => {
  const f = { ...SCREENER_INIT, divYieldMin: '3', industry: '881389', watched: true, sort: 'divYieldTtm' }
  const req = backtestRequest(f)
  assert.deepEqual(req, { filters: { kind: 'stock', mvMin: '50', divYieldMin: '3', industry: '881389', watched: '1' }, sort: 'divYieldTtm' })
  assert.equal(backtestKey(req), backtestKey(backtestRequest({ ...f, limit: 500, page: 3 })))
  assert.notEqual(backtestKey(req), backtestKey(backtestRequest({ ...f, divYieldMin: '4' })))
  const ranked = backtestRequest({ ...f, factorWeights: { value: 40, quality: 60 } })
  assert.deepEqual(ranked.factorWeights, { value: 40, quality: 60 })
})

test('progress text says “正在回测（约 2 分钟）” with queue position or elapsed time', () => {
  assert.equal(backtestProgressText('queued', 2, 0, 120), '正在回测（约 2 分钟）· 排队中，前面还有 2 个')
  assert.equal(backtestProgressText('running', 0, 75_000, 120), '正在回测（约 2 分钟）· 已用 1 分 15 秒')
  assert.equal(backtestProgressText('running', 0, 9_400, 120), '正在回测（约 2 分钟）· 已用 9 秒')
})
