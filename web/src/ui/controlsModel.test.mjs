import assert from 'node:assert/strict'
import test from 'node:test'
import {
  acceptsFile, changeMessage, fileSizeText, fileSummary, isHelpHotkey, mergePatchFor, nextEnabledIndex, placePopover, readPath, toggleInList,
  rejectReason, segKeyDelta, segTabStop, UNDO_WINDOW_MS,
} from './controlsModel.ts'

test('segmented arrow keys wrap around and skip disabled options', () => {
  const off = [false, true, false, false]
  assert.equal(nextEnabledIndex(off, 0, 1), 2)
  assert.equal(nextEnabledIndex(off, 3, 1), 0)
  assert.equal(nextEnabledIndex(off, 0, -1), 3)
  assert.equal(nextEnabledIndex(off, 2, -1), 0)
  assert.equal(nextEnabledIndex(off, -1, 1), 0)
  assert.equal(nextEnabledIndex(off, 2, 'first'), 0)
  assert.equal(nextEnabledIndex([false, false, true], 0, 'last'), 1)
  assert.equal(nextEnabledIndex([true, true], 0, 1), -1)
  assert.equal(nextEnabledIndex([], 0, 1), -1)
})

test('segmented key mapping and roving tab stop', () => {
  assert.equal(segKeyDelta('ArrowRight'), 1)
  assert.equal(segKeyDelta('ArrowDown'), 1)
  assert.equal(segKeyDelta('ArrowLeft'), -1)
  assert.equal(segKeyDelta('ArrowUp'), -1)
  assert.equal(segKeyDelta('Home'), 'first')
  assert.equal(segKeyDelta('End'), 'last')
  assert.equal(segKeyDelta('a'), null)
  assert.equal(segTabStop(['a', 'b', 'c'], [false, false, false], 'b'), 1)
  assert.equal(segTabStop(['a', 'b', 'c'], [true, false, false], null), 1)
  assert.equal(segTabStop(['a', 'b', 'c'], [false, true, false], 'b'), 0, 'a disabled selection is not a tab stop')
})

test('file picker summarises files in Chinese', () => {
  assert.equal(fileSummary(null), '未选择文件')
  assert.equal(fileSummary([], '还没选'), '还没选')
  assert.equal(fileSummary([{ name: 'workspace.json', size: 2048 }]), 'workspace.json（2.0 KB）')
  assert.equal(fileSummary([{ name: 'a.csv', size: 1024 * 1024 }, { name: 'b.csv', size: 1024 * 1024 }]), '2 个文件，共 2.0 MB')
  assert.equal(fileSizeText(512), '512 B')
  assert.equal(fileSizeText(20 * 1024), '20 KB')
  assert.equal(fileSizeText(-1), '')
})

test('file picker validates accept and size like <input accept>', () => {
  assert.ok(acceptsFile({ name: 'X.JSON', type: 'application/json' }, '.json'))
  assert.ok(!acceptsFile({ name: 'x.txt', type: 'text/plain' }, '.json'))
  assert.ok(acceptsFile({ name: 'p.png', type: 'image/png' }, 'image/*'))
  assert.ok(acceptsFile({ name: 'x.csv', type: 'text/csv' }, '.xlsx, text/csv'))
  assert.ok(acceptsFile({ name: 'anything' }, ''))
  assert.match(rejectReason({ name: 'x.txt', size: 1 }, '.json'), /只能选 \.json 文件/)
  assert.match(rejectReason({ name: 'big.json', size: 3 * 1024 * 1024 }, '.json', 1024 * 1024), /太大（3\.0 MB），上限 1\.0 MB/)
  assert.equal(rejectReason({ name: 'ok.json', size: 10 }, '.json', 1024), null)
})

test('popover sits below the button, right-aligned, and flips above near the bottom edge', () => {
  const viewport = { width: 1440, height: 900 }
  const pop = { width: 340, height: 200 }
  const anchor = (top, right) => ({ top, bottom: top + 20, left: right - 20, right, width: 20, height: 20 })
  assert.deepEqual(placePopover(anchor(100, 800), pop, viewport), { top: 126, left: 460, side: 'below' })
  assert.deepEqual(placePopover(anchor(800, 800), pop, viewport), { top: 594, left: 460, side: 'above' })
  assert.equal(placePopover(anchor(100, 40), pop, viewport).left, 16, 'clamped to the left margin')
  assert.equal(placePopover(anchor(100, 380), pop, { width: 390, height: 844 }).left, 34, 'fits a 390px phone')
})

test('? opens the help panel only outside inputs and dialogs', () => {
  const base = { key: '?', ctrlKey: false, metaKey: false, altKey: false, editable: false, dialogOpen: false }
  assert.ok(isHelpHotkey(base))
  assert.ok(!isHelpHotkey({ ...base, key: '/' }))
  assert.ok(!isHelpHotkey({ ...base, editable: true }))
  assert.ok(!isHelpHotkey({ ...base, dialogOpen: true }))
  assert.ok(!isHelpHotkey({ ...base, ctrlKey: true }))
  assert.ok(!isHelpHotkey({ ...base, isComposing: true }))
  assert.ok(!isHelpHotkey({ ...base, defaultPrevented: true }))
})

test('instant settings build a one-path JSON Merge Patch and readable toasts', () => {
  assert.deepEqual(mergePatchFor('news.llmTags', true), { news: { llmTags: true } })
  assert.deepEqual(mergePatchFor('news.notify.thresholds.macro', 2), { news: { notify: { thresholds: { macro: 2 } } } })
  assert.deepEqual(mergePatchFor('backfillStart', '2010-01-04'), { backfillStart: '2010-01-04' })
  assert.deepEqual(mergePatchFor('news.sources', ['cls']), { news: { sources: ['cls'] } })
  assert.throws(() => mergePatchFor('', 1))
  assert.throws(() => mergePatchFor('news.sources', null), /null/)
  assert.equal(readPath({ news: { notify: { perMinute: 3 } } }, 'news.notify.perMinute'), 3)
  assert.equal(readPath({ news: null }, 'news.notify'), undefined)
  assert.equal(changeMessage('资讯自动打标', true), '已开启：资讯自动打标')
  assert.equal(changeMessage('资讯自动打标', false), '已关闭：资讯自动打标')
  assert.equal(changeMessage('每分钟弹窗上限', 4, '4 条'), '每分钟弹窗上限已改为 4 条')
  assert.equal(changeMessage('资讯源', ['a', 'b']), '资讯源已改为 2 项')
  assert.equal(UNDO_WINDOW_MS, 5000)
})

test('list toggles add or remove one item so undo only restores that item', () => {
  assert.deepEqual(toggleInList(['a', 'b', 'c'], 'b', false), ['a', 'c'])
  assert.deepEqual(toggleInList(['a', 'c'], 'b', true), ['a', 'c', 'b'])
  assert.deepEqual(toggleInList(['a', 'b'], 'b', true), ['a', 'b'], 'no duplicates')
  assert.deepEqual(toggleInList(null, 'x', true), ['x'])
  // 连关 a、b，再撤销 a：只恢复 a，b 仍是关的。
  let list = ['a', 'b', 'c']
  list = toggleInList(list, 'a', false)
  list = toggleInList(list, 'b', false)
  assert.deepEqual(toggleInList(list, 'a', true), ['c', 'a'])
})

// v4 P18（复评 P2-12）：设置页时间与日期框统一 24 小时制与 YYYY-MM-DD，手输的常见写法规整，不合法不保存。
test('normalizeHHMM / normalizeYMD accept common inputs and reject invalid ones', async () => {
  const { normalizeHHMM, normalizeYMD } = await import('./controlsModel.ts')
  assert.equal(normalizeHHMM('17:30'), '17:30')
  assert.equal(normalizeHHMM('9:5'), '09:05')
  assert.equal(normalizeHHMM('0930'), '09:30')
  assert.equal(normalizeHHMM('930'), '09:30')
  assert.equal(normalizeHHMM('17：30'), '17:30')
  assert.equal(normalizeHHMM('17'), '17:00')
  assert.equal(normalizeHHMM(''), '')
  for (const bad of ['24:00', '12:60', '5:30 PM', 'ab', '1:2:3']) assert.equal(normalizeHHMM(bad), null, bad)
  assert.equal(normalizeYMD('2005-01-01'), '2005-01-01')
  assert.equal(normalizeYMD('2005/1/1'), '2005-01-01')
  assert.equal(normalizeYMD('20050101'), '2005-01-01')
  assert.equal(normalizeYMD('2005年1月1日'), '2005-01-01')
  assert.equal(normalizeYMD(''), '')
  for (const bad of ['01/01/2005', '2005-02-30', '2005-13-01', '2005']) assert.equal(normalizeYMD(bad), null, bad)
})

