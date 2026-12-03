import test from 'node:test'
import assert from 'node:assert/strict'
import { valuationCrosshairIndex, valuationZoomRange } from './valuationLink.mjs'

const dates = ['2024-01-02', '2024-01-03', '2024-01-04', '2024-01-05', '2024-01-08']

test('valuationZoomRange maps a visible date range to clipped indices', () => {
  assert.deepEqual(valuationZoomRange({ from: '2024-01-03', to: '2024-01-05' }, dates), { startValue: 1, endValue: 3 })
  // 区间超出估值图范围：两侧裁剪
  assert.deepEqual(valuationZoomRange({ from: '2023-01-01', to: '2025-01-01' }, dates), { startValue: 0, endValue: 4 })
  assert.deepEqual(valuationZoomRange({ from: '2023-01-01', to: '2024-01-04' }, dates), { startValue: 0, endValue: 2 })
  assert.deepEqual(valuationZoomRange({ from: '2024-01-05', to: '2025-01-01' }, dates), { startValue: 3, endValue: 4 })
})

test('valuationZoomRange returns null when the ranges do not overlap', () => {
  assert.equal(valuationZoomRange({ from: '2023-01-01', to: '2023-12-31' }, dates), null)
  assert.equal(valuationZoomRange({ from: '2025-01-01', to: '2025-12-31' }, dates), null)
  // 完全落在两个交易日之间的空隙
  assert.equal(valuationZoomRange({ from: '2024-01-06', to: '2024-01-07' }, dates), null)
  assert.equal(valuationZoomRange(null, dates), null)
  assert.equal(valuationZoomRange({ from: '2024-01-02', to: '2024-01-08' }, []), null)
  assert.equal(valuationZoomRange({ from: '2024-01-08', to: '2024-01-02' }, dates), null)
})

test('valuationZoomRange handles a single-date valuation array', () => {
  assert.deepEqual(valuationZoomRange({ from: '2024-01-04', to: '2024-01-04' }, ['2024-01-04']), { startValue: 0, endValue: 0 })
  assert.equal(valuationZoomRange({ from: '2024-01-03', to: '2024-01-03' }, ['2024-01-04']), null)
})

test('valuationCrosshairIndex finds exact dates and hides outside the array', () => {
  assert.equal(valuationCrosshairIndex('2024-01-04', dates), 2)
  assert.equal(valuationCrosshairIndex('2024-01-02', dates), 0)
  assert.equal(valuationCrosshairIndex('2024-01-08', dates), 4)
  assert.equal(valuationCrosshairIndex('2023-12-29', dates), null)
  assert.equal(valuationCrosshairIndex('2024-01-09', dates), null)
  assert.equal(valuationCrosshairIndex('2024-01-06', dates), null)
  assert.equal(valuationCrosshairIndex(null, dates), null)
})
