import assert from 'node:assert/strict'
import test from 'node:test'
import { klineVisibleRange, tradeFocusBounds } from './kline.ts'

test('tradeFocusBounds returns inclusive dates and handles missing ranges', () => {
  const data = { dates: ['2026-01-01', '2026-01-02', '2026-01-03'], tradeFocus: { from: '2026-01-02', to: '2026-01-03', open: false } }
  assert.deepEqual(tradeFocusBounds(data), { first: 1, last: 2 })
  assert.equal(tradeFocusBounds({ dates: data.dates, tradeFocus: { from: '2027-01-01', to: '2027-01-02', open: false } }), undefined)
})

test('klineVisibleRange tolerates unset option and missing dataZoom', () => {
  const dates = ['2026-01-01', '2026-01-02', '2026-01-03']
  assert.equal(klineVisibleRange(undefined, dates), null)
  assert.equal(klineVisibleRange(null, dates), null)
  assert.equal(klineVisibleRange({}, dates), null)
  assert.equal(klineVisibleRange({ dataZoom: [] }, dates), null)
  assert.equal(klineVisibleRange({ dataZoom: [{ start: 0, end: 100 }] }, dates), null)
  assert.equal(klineVisibleRange({ dataZoom: [{ startValue: 0, endValue: 2 }] }, []), null)
})

test('klineVisibleRange maps zoom values to clamped date bounds', () => {
  const dates = ['2026-01-01', '2026-01-02', '2026-01-03']
  assert.deepEqual(klineVisibleRange({ dataZoom: [{ startValue: 0, endValue: 2 }] }, dates), { from: '2026-01-01', to: '2026-01-03' })
  assert.deepEqual(klineVisibleRange({ dataZoom: [{ startValue: -5, endValue: 99 }] }, dates), { from: '2026-01-01', to: '2026-01-03' })
  assert.deepEqual(klineVisibleRange({ dataZoom: [{ startValue: 1.2, endValue: 1.8 }] }, dates), { from: '2026-01-02', to: '2026-01-03' })
  assert.equal(klineVisibleRange({ dataZoom: [{ startValue: 2, endValue: 1 }] }, dates), null)
})
