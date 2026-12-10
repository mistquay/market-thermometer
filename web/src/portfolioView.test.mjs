import test from 'node:test'
import assert from 'node:assert/strict'
import { contributionNote, attributionGap } from './portfolioView.ts'

test('contributionNote 区分买入持有与再平衡口径', () => {
  assert.match(contributionNote({ rebalances: 0 }), /买入持有/)
  assert.match(contributionNote({ rebalances: 3 }), /逐日/)
  assert.doesNotMatch(contributionNote({ rebalances: 3, totalCost: 0 }), /交易成本/)
  assert.match(contributionNote({ rebalances: 3, totalCost: 0.0123 }), /交易成本 1\.23%/)
})

test('attributionGap 校验贡献扣成本后与总收益守恒', () => {
  assert.ok(Math.abs(attributionGap([0.1, 0.05], 0.01, 0.14)) < 1e-12)
  assert.equal(attributionGap(undefined, undefined, 0), 0)
})
