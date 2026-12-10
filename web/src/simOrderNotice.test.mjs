import assert from 'node:assert/strict'
import test from 'node:test'
import { simOrderPlacedMessage } from './simOrderNotice.ts'

test('manual order notice names the order, code, side, quantity and queued status', () => {
  const text = simOrderPlacedMessage({ ids: [42], code: '600000', name: '浦发银行', side: 'buy', qty: 1500 })
  assert.match(text, /#42/)
  assert.match(text, /买入 600000 浦发银行 1,500 股/)
  assert.match(text, /待撮合/)
  const sell = simOrderPlacedMessage({ ids: [], code: '510300', side: 'sell', qty: 100 })
  assert.match(sell, /^委托已提交：卖出 510300 100 股/)
})
