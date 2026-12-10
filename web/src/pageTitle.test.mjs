import assert from 'node:assert/strict'
import test from 'node:test'
import { APP_TITLE, pageTitle } from './pageTitle.ts'

test('page titles combine the page label with the app name', () => {
  assert.equal(pageTitle('quote'), 'K线看盘 · 脉图投研')
  assert.equal(pageTitle('overview'), '今日市场 · 脉图投研')
  assert.equal(pageTitle('settings'), '系统设置 · 脉图投研')
})

test('unknown pages and signed-out screens use the bare app name', () => {
  assert.equal(pageTitle('nope'), APP_TITLE)
  assert.equal(pageTitle('quote', false), APP_TITLE)
})
