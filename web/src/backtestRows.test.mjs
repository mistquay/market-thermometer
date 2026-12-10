import test from 'node:test'
import assert from 'node:assert/strict'
import { strategyLacksData } from './backtestRows.ts'

test('a never-invested strategy in an insufficient run is shown as missing data', () => {
  assert.equal(strategyLacksData({ totalRet: 0, exposure: 0, switches: 0 }, true), true)
})

test('real zero results and sufficient runs keep their numbers', () => {
  // 数据充足时，一直空仓的 0% 是真实结果。
  assert.equal(strategyLacksData({ totalRet: 0, exposure: 0, switches: 0 }, false), false)
  // 持过仓或有收益就不是缺数据。
  assert.equal(strategyLacksData({ totalRet: 0.36, exposure: 0.62, switches: 40 }, true), false)
  assert.equal(strategyLacksData({ totalRet: 0, exposure: 0.1, switches: 2 }, true), false)
  assert.equal(strategyLacksData(undefined, true), false)
})
