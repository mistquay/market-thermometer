import test from 'node:test'
import assert from 'node:assert/strict'
import { flowAmount, flowSignClass, beijingTimeLabel, inCnTradingSession, shouldAutoRefresh, topBoardValueText, splitBoardTags, industrySourceLabel, benchmarkSourceLabel } from './tdxView.mjs'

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

test('inCnTradingSession 北京时间工作日盘中时段', () => {
  // 2026-12-04 为周五；UTC 01:30 = 北京 09:30。
  const at = (h, m) => Date.UTC(2026, 11, 4, h, m)
  assert.equal(inCnTradingSession(at(1, 29)), false) // 09:29
  assert.equal(inCnTradingSession(at(1, 30)), true) // 09:30
  assert.equal(inCnTradingSession(at(3, 29)), true) // 11:29
  assert.equal(inCnTradingSession(at(3, 30)), false) // 11:30 午休
  assert.equal(inCnTradingSession(at(4, 59)), false) // 12:59
  assert.equal(inCnTradingSession(at(5, 0)), true) // 13:00
  assert.equal(inCnTradingSession(at(6, 59)), true) // 14:59
  assert.equal(inCnTradingSession(at(7, 0)), false) // 15:00 收盘
  assert.equal(inCnTradingSession(Date.UTC(2026, 11, 5, 1, 30)), false) // 周六
  assert.equal(inCnTradingSession(Date.UTC(2026, 11, 6, 1, 30)), false) // 周日
  assert.equal(inCnTradingSession(null), false)
})

test('shouldAutoRefresh 页面隐藏或非交易时段不刷新', () => {
  const session = Date.UTC(2026, 11, 4, 2, 0) // 北京 10:00
  assert.equal(shouldAutoRefresh(session, false), true)
  assert.equal(shouldAutoRefresh(session, true), false)
  assert.equal(shouldAutoRefresh(Date.UTC(2026, 11, 4, 8, 0), false), false) // 北京 16:00
})

test('topBoardValueText 量比比值其余百分比', () => {
  assert.equal(topBoardValueText('rise', 20.019), '20.02%')
  assert.equal(topBoardValueText('fall', -18.41), '-18.41%')
  assert.equal(topBoardValueText('turnover', 12.345), '12.35%')
  assert.equal(topBoardValueText('volumeRatio', 3.14159), '3.14')
  assert.equal(topBoardValueText('rise', null), '—')
})

test('splitBoardTags 最多 5 个超出 +N', () => {
  const names = ['a', 'b', 'c', 'd', 'e', 'f', 'g']
  const r = splitBoardTags(names)
  assert.deepEqual(r.visible, ['a', 'b', 'c', 'd', 'e'])
  assert.equal(r.extraCount, 2)
  assert.equal(r.extraLabel, '+2')
  assert.equal(r.extraTitle, 'f、g')
  const few = splitBoardTags(['a', 'b'])
  assert.deepEqual(few.visible, ['a', 'b'])
  assert.equal(few.extraLabel, '')
  assert.equal(few.extraTitle, '')
  assert.deepEqual(splitBoardTags([]).visible, [])
  assert.equal(splitBoardTags(names, 3).extraLabel, '+4')
})

test('行业来源与基准来源中文映射', () => {
  assert.equal(industrySourceLabel('tdx'), '通达信')
  assert.equal(industrySourceLabel('etf'), '行业 ETF')
  assert.equal(industrySourceLabel('none'), '未映射')
  assert.equal(industrySourceLabel(undefined), '—')
  assert.equal(benchmarkSourceLabel('etf'), '行业 ETF')
  assert.equal(benchmarkSourceLabel('tdx_members'), '成分等权')
  assert.equal(benchmarkSourceLabel('benchmark'), '整体基准')
  assert.equal(benchmarkSourceLabel(undefined), '—')
})