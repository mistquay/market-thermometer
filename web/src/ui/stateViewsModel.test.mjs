import test from 'node:test'
import assert from 'node:assert/strict'
import { cx, errorMessage, hasError, hashHref, kpiToneClass, panelStatus, toneOf } from './stateViewsModel.ts'

test('errorMessage summarises Error objects, strings and other values', () => {
  assert.equal(errorMessage(new Error('接口超时')), '接口超时')
  assert.equal(errorMessage(new TypeError('')), 'TypeError')
  assert.equal(errorMessage('网络不可用'), '网络不可用')
  assert.equal(errorMessage(503), '503')
  assert.equal(errorMessage(null), '')
  assert.equal(errorMessage(undefined), '')
  assert.equal(errorMessage({ toString() { throw new Error('nope') } }), '未知错误')
})

test('hasError ignores empty sentinels used by page state', () => {
  for (const value of [undefined, null, false, '']) assert.equal(hasError(value), false)
  for (const value of ['x', new Error('x'), 0, {}]) assert.equal(hasError(value), true)
})

test('hashHref only lets in-app hash routes through', () => {
  assert.equal(hashHref('#/data'), '#/data')
  assert.equal(hashHref('#/settings?tab=ai'), '#/settings?tab=ai')
  for (const bad of ['javascript:alert(1)', 'https://example.com', '//evil.example', '#data', '']) assert.equal(hashHref(bad), '#/')
})

test('panelStatus prefers error, then loading, then empty', () => {
  assert.equal(panelStatus({ error: 'x', loading: true, empty: true }), 'error')
  assert.equal(panelStatus({ error: '', loading: true, empty: true }), 'loading')
  assert.equal(panelStatus({ empty: { title: '暂无' } }), 'empty')
  assert.equal(panelStatus({ empty: false }), 'ready')
  assert.equal(panelStatus({}), 'ready')
})

test('KPI tones follow A-share red-up / green-down and keep US colours separate', () => {
  assert.equal(toneOf(0.01), 'up')
  assert.equal(toneOf(-0.01), 'down')
  assert.equal(toneOf(0.0001), '')
  assert.equal(toneOf(null), '')
  assert.equal(toneOf(NaN), '')
  assert.equal(kpiToneClass('up'), 'up')
  assert.equal(kpiToneClass('us-down'), 'us-down')
  assert.equal(kpiToneClass('warn'), 'text-[var(--warn)]')
  assert.equal(kpiToneClass(undefined), '')
  assert.equal(cx('a', false, null, undefined, '', 'b'), 'a b')
})
