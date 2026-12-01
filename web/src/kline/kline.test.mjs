import assert from 'node:assert/strict'
import test from 'node:test'
import { tradeFocusBounds } from './kline.ts'

test('tradeFocusBounds returns inclusive dates and handles missing ranges', () => {
  const data = { dates: ['2026-01-01', '2026-01-02', '2026-01-03'], tradeFocus: { from: '2026-01-02', to: '2026-01-03', open: false } }
  assert.deepEqual(tradeFocusBounds(data), { first: 1, last: 2 })
  assert.equal(tradeFocusBounds({ dates: data.dates, tradeFocus: { from: '2027-01-01', to: '2027-01-02', open: false } }), undefined)
})
