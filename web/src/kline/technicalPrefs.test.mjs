import assert from 'node:assert/strict'
import test from 'node:test'
import { DEFAULT_MA_PERIODS, MA_OPTIONS, TECHNICAL_PREFS_KEY, maSummary, normalizeMaPeriods, parseTechnicalPreferences, readTechnicalPreferences, toggleMaPeriod, writeTechnicalPreferences } from './technicalPrefs.ts'

function memoryStorage() {
  const map = new Map()
  return { map, getItem: (k) => (map.has(k) ? map.get(k) : null), setItem: (k, v) => { map.set(k, String(v)) } }
}

test('MA options cover the common periods including MA250, defaults stay MA5/20/60', () => {
  for (const p of [5, 10, 20, 60, 120, 250]) assert.ok(MA_OPTIONS.includes(p), `MA${p} selectable`)
  assert.deepEqual([...DEFAULT_MA_PERIODS], [5, 20, 60])
  assert.deepEqual(parseTechnicalPreferences(null).maPeriods, [5, 20, 60])
})

test('stored periods are filtered, de-duplicated and sorted; garbage falls back to defaults', () => {
  assert.deepEqual(normalizeMaPeriods([250, 5, 5, 7, '20', 120]), [5, 120, 250])
  assert.deepEqual(normalizeMaPeriods([]), [5, 20, 60])
  assert.deepEqual(normalizeMaPeriods('5,20'), [5, 20, 60])
  // V12 之前保存的偏好没有 maPeriods：按默认三条
  assert.deepEqual(parseTechnicalPreferences('{"ma":true,"boll":true,"pane":"macd"}'), { ma: true, maPeriods: [5, 20, 60], boll: true, pane: 'macd', relative: false })
  assert.equal(parseTechnicalPreferences('{"pane":"nope"}').pane, 'volume')
  assert.deepEqual(parseTechnicalPreferences('not json').maPeriods, [5, 20, 60])
})

test('toggling adds in period order and never removes the last line', () => {
  assert.deepEqual(toggleMaPeriod([5, 20, 60], 250), [5, 20, 60, 250])
  assert.deepEqual(toggleMaPeriod([5, 20, 60], 10), [5, 10, 20, 60])
  assert.deepEqual(toggleMaPeriod([5, 20, 60], 20), [5, 60])
  assert.deepEqual(toggleMaPeriod([60], 60), [60])
  assert.equal(maSummary([5, 250]), 'MA5 / MA250')
})

test('the choice is remembered across visits and storage failures are harmless', () => {
  const s = memoryStorage()
  const next = { ...parseTechnicalPreferences(null), maPeriods: [5, 10, 250] }
  writeTechnicalPreferences(next, s)
  assert.ok(s.map.has(TECHNICAL_PREFS_KEY))
  assert.deepEqual(readTechnicalPreferences(s).maPeriods, [5, 10, 250])
  const throwing = { getItem: () => { throw new Error('denied') }, setItem: () => { throw new Error('denied') } }
  assert.deepEqual(readTechnicalPreferences(throwing).maPeriods, [5, 20, 60])
  assert.doesNotThrow(() => writeTechnicalPreferences(next, throwing))
})
