import assert from 'node:assert/strict'
import test from 'node:test'
import { BENEFIT_LABEL, RESEARCH_GROUPS, researchGroups, researchSummary, researchToolPaths } from './researchHomeModel.ts'
import { pageHref, pageMeta } from '../../navigationModel.ts'
import { defaultModules } from '../../moduleCatalog.ts'

const allOn = { backtest: true, portfolio: true, sim: true, notes: true, crypto: true, predict: true }
const allOff = { backtest: false, portfolio: false, sim: false, notes: false, crypto: false, predict: false }

test('research home lists every research tool exactly once (plan section 6.1)', () => {
  const listed = RESEARCH_GROUPS.flatMap((group) => group.tools.map((tool) => tool.path))
  assert.equal(new Set(listed).size, listed.length, 'no tool listed twice')
  assert.deepEqual([...listed].sort(), researchToolPaths().sort())
  for (const path of ['history', 'temperature-lab', 'factors', 'combo', 'ai', 'notes', 'crypto', 'predict']) assert.ok(listed.includes(path), path)
  assert.ok(!listed.includes('research'), 'the home does not link to itself')
})

test('every card says which of the four questions it helps with, in plain words', () => {
  for (const group of RESEARCH_GROUPS) {
    assert.ok(group.lead.length > 0, `${group.key} has a one-line lead`)
    for (const tool of group.tools) {
      assert.ok(BENEFIT_LABEL[tool.benefit], `${tool.path} benefit`)
      assert.ok(tool.desc.length >= 10, `${tool.path} has a plain description`)
      if (tool.term) assert.ok(tool.term.plain.length > 0, `${tool.path} explains ${tool.term.name}`)
    }
  }
  const factors = RESEARCH_GROUPS.flatMap((group) => group.tools).find((tool) => tool.path === 'factors')
  assert.equal(factors.term.name, 'Rank IC', 'jargon on the factor card is explained')
})

test('D2: global markets (crypto, Polymarket) are grouped together and off by default with a one-click enable', () => {
  const global = researchGroups(defaultModules()).find((group) => group.key === 'global')
  assert.deepEqual(global.cards.map((card) => card.path), ['crypto', 'predict'])
  for (const card of global.cards) {
    assert.equal(card.disabledModule, card.path, `${card.path} is off by default`)
    assert.match(card.enableLabel, /^启用/)
    assert.ok(card.pluginHint, `${card.path} tells which plugin to install`)
  }
  const on = researchGroups(allOn).find((group) => group.key === 'global')
  assert.ok(on.cards.every((card) => card.disabledModule === null && card.enableLabel === undefined))
})

test('cards carry canonical links and labels from the navigation model', () => {
  for (const group of researchGroups(allOn)) {
    for (const card of group.cards) {
      assert.equal(card.href, pageHref(card.path))
      assert.equal(card.label, pageMeta(card.path).label)
      assert.ok(card.href.startsWith('#/research/'), card.href)
    }
  }
})

test('disabled modules stay visible on the research home instead of disappearing', () => {
  const cards = researchGroups(allOff).flatMap((group) => group.cards)
  assert.equal(cards.length, researchToolPaths().length)
  const off = cards.filter((card) => card.disabledModule).map((card) => card.path).sort()
  assert.deepEqual(off, ['combo', 'crypto', 'notes', 'predict', 'temperature-lab'])
  assert.ok(cards.filter((card) => !card.disabledModule).every((card) => ['valuation', 'history', 'factors', 'ai'].includes(card.path)))
})

test('summary line states how many tools are usable and names the ones that are off', () => {
  assert.equal(researchSummary(allOn), '9 个研究工具全部可用。')
  const text = researchSummary(defaultModules())
  assert.match(text, /^6 个研究工具可用；/)
  assert.match(text, /研究笔记、加密行情、Polymarket未启用/)
  assert.doesNotMatch(text, /undefined|NaN/)
})
