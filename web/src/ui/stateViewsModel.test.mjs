import test from 'node:test'
import assert from 'node:assert/strict'
import { cx, dataState, errorMessage, hasError, hashHref, isBlankValue, isInsufficient, kpiToneClass, lacksData, panelStatus, plainError, toneOf } from './stateViewsModel.ts'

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

test('dataState orders the five states: error, loading, insufficient, empty, stale, ready', () => {
  assert.equal(dataState({ error: 'x', loading: true, insufficient: true, empty: true, stale: true }), 'error')
  assert.equal(dataState({ loading: true, insufficient: true, empty: true }), 'loading')
  assert.equal(dataState({ insufficient: { missing: '缺日线' }, empty: true, stale: true }), 'insufficient')
  assert.equal(dataState({ empty: true, stale: true }), 'empty')
  assert.equal(dataState({ stale: { asOf: '2026-12-09' } }), 'stale')
  assert.equal(dataState({ insufficient: false, empty: null, stale: false }), 'ready')
  assert.equal(dataState({}), 'ready')
})

test('isInsufficient trusts only an explicit backend sufficient:false', () => {
  assert.equal(isInsufficient({ sufficient: false, reason: '样本不足' }), true)
  assert.equal(isInsufficient({ sufficient: true }), false)
  // 旧接口没有该字段：按充足处理，不靠前端猜。
  assert.equal(isInsufficient({}), false)
  assert.equal(isInsufficient(undefined), false)
  assert.equal(isInsufficient(null), false)
})

test('plainError turns raw upstream errors into plain words and keeps the original as detail', () => {
  assert.deepEqual(plainError(new Error('Get "https://x": context deadline exceeded')), { message: '数据源响应超时，可能是上游网络较慢，稍后重试通常可以恢复', detail: 'Get "https://x": context deadline exceeded' })
  assert.equal(plainError(new TypeError('Failed to fetch')).message, '网络连接失败，请检查服务是否在运行或网络是否通畅')
  assert.equal(plainError('证券名称：http 502').message, '数据源暂时不可用，稍后会自动重试')
  assert.equal(plainError('http 429').message, '请求过于频繁，数据源暂时限流，请稍后再试')
  assert.equal(plainError('status 403').detail, 'status 403')
  // 已经是业务文案的原样保留，没有技术细节。
  assert.deepEqual(plainError('接口超时'), { message: '接口超时', detail: '' })
  assert.deepEqual(plainError(''), { message: '', detail: '' })
  assert.deepEqual(plainError(null), { message: '', detail: '' })
})

test('isBlankValue treats 0, empty and placeholder dashes as no data', () => {
  for (const value of [0, -0, null, undefined, NaN, Infinity, '', '  ', '—', '-', '--']) assert.equal(isBlankValue(value), true, String(value))
  for (const value of [0.001, -3, '0.5', '贵州茅台', false, {}]) assert.equal(isBlankValue(value), false, String(value))
})

test('lacksData flags a table whose numeric columns are all zero or empty, ignoring text columns', () => {
  const rows = [{ code: '600519', ic: 0, ir: null }, { code: '000001', ic: 0, ir: undefined }]
  const code = (r) => r.code, ic = (r) => r.ic, ir = (r) => r.ir
  assert.equal(lacksData(rows, [code, ic, ir]), true)
  assert.equal(lacksData([...rows, { code: '300750', ic: 0.04, ir: null }], [code, ic, ir]), false)
  // 只有文本列：没有可判定的数值列。
  assert.equal(lacksData(rows, [code]), false)
  // 没有行是“空”，不是“数据不足”。
  assert.equal(lacksData([], [ic]), false)
  // 真实的 0 混在有值的列里不算 0 墙。
  assert.equal(lacksData([{ n: 0 }, { n: 12 }], [(r) => r.n]), false)
})
