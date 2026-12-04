import test from 'node:test'
import assert from 'node:assert/strict'
import { flowAmount, flowSignClass, beijingTimeLabel } from './tdxView.mjs'

test('flowAmount 万/亿缩写与符号', () => {
  assert.equal(flowAmount(624425984), '6.2 亿')
  assert.equal(flowAmount(-624252672), '-6.2 亿')
  assert.equal(flowAmount(5270043648), '52.7 亿')
  assert.equal(flowAmount(123456), '12.3 万')
  assert.equal(flowAmount(-123456), '-12.3 万')
  assert.equal(flowAmount(9999), '9999')
  assert.equal(flowAmount(-9999), '-9999')
  assert.equal(flowAmount(0), '0')
  assert.equal(flowAmount(null), '—')
  assert.equal(flowAmount(undefined), '—')
  assert.equal(flowAmount(NaN), '—')
})

test('flowSignClass 正负着色', () => {
  assert.equal(flowSignClass(1), 'up')
  assert.equal(flowSignClass(-1), 'down')
  assert.equal(flowSignClass(0), '')
  assert.equal(flowSignClass(null), '')
  assert.equal(flowSignClass(NaN), '')
})

test('beijingTimeLabel 按 Asia/Shanghai 显示', () => {
  // 2026-12-04T01:30:05Z = 北京时间 09:30:05
  assert.equal(beijingTimeLabel(Date.UTC(2026, 11, 4, 1, 30, 5)), '09:30:05')
  // 跨日：2026-12-04T16:00:00Z = 北京时间次日 00:00:00
  assert.equal(beijingTimeLabel(Date.UTC(2026, 11, 4, 16, 0, 0)), '00:00:00')
  assert.equal(beijingTimeLabel(0), '—')
  assert.equal(beijingTimeLabel(null), '—')
})