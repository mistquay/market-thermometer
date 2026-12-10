import assert from 'node:assert/strict'
import test from 'node:test'
import { beijingClock, dataDotLabel, dataDotStatus, marketStatusRefreshDelay, spriteKey } from './topBarModel.ts'

test('market clock always shows Beijing time regardless of the browser time zone', () => {
  assert.equal(beijingClock(Date.parse('2026-12-10T02:42:15Z')), '10:42:15')
  assert.equal(beijingClock(Date.parse('2026-12-10T16:00:01Z')), '00:00:01')
  assert.equal(beijingClock(Number.NaN), '--:--:--')
})

test('market status refreshes right after the next phase change, bounded to 1s..5min', () => {
  assert.equal(marketStatusRefreshDelay('2026-12-10T11:30:00+08:00', '2026-12-10T11:29:30+08:00'), 31_000)
  assert.equal(marketStatusRefreshDelay('2026-12-10T11:30:00+08:00', '2026-12-10T11:30:05+08:00'), 1_000)
  assert.equal(marketStatusRefreshDelay('2026-12-11T00:00:00+08:00', '2026-12-10T15:00:00+08:00'), 300_000)
  assert.equal(marketStatusRefreshDelay('', 'bad'), 300_000)
})

test('data status dot maps freshness domains to ok / stale / partial / missing', () => {
  const d = (key, status) => ({ key, name: key, status })
  assert.deepEqual(dataDotStatus([d('a', 'fresh'), d('b', 'disabled')]), { status: 'ok', issues: [] })
  assert.equal(dataDotStatus([d('a', 'fresh'), d('b', 'partial')]).status, 'partial')
  assert.equal(dataDotStatus([d('a', 'partial'), d('b', 'lagging')]).status, 'stale')
  const worst = dataDotStatus([d('a', 'partial'), d('b', 'lagging'), d('c', 'missing'), d('d', 'fresh')])
  assert.equal(worst.status, 'missing')
  assert.deepEqual(worst.issues.map((x) => x.key), ['c', 'b', 'a'], 'most severe first')
  assert.equal(dataDotStatus(null).status, 'ok')
  assert.equal(dataDotLabel('ok', 0), '数据状态：全部正常')
  assert.equal(dataDotLabel('missing', 2), '数据状态：2 项需要处理')
})

test('keyboard sprite opens on bare digits and letters only outside inputs and dialogs', () => {
  assert.equal(spriteKey({ key: '6' }), '6')
  assert.equal(spriteKey({ key: 'G' }), 'g')
  assert.equal(spriteKey({ key: 'z' }), 'z')
  for (const blocked of [
    { key: '6', editable: true },
    { key: '6', dialogOpen: true },
    { key: '6', ctrlKey: true },
    { key: 'k', metaKey: true },
    { key: '6', altKey: true },
    { key: 'a', isComposing: true },
    { key: '6', defaultPrevented: true },
    { key: 'Enter' },
    { key: 'ArrowDown' },
    { key: ' ' },
    { key: '/' },
    { key: '?' },
  ]) assert.equal(spriteKey(blocked), null, JSON.stringify(blocked))
  assert.equal(spriteKey({ key: 'j', pageOwnsLetters: true }), null, 'pages with letter hotkeys keep their letters')
  assert.equal(spriteKey({ key: '3', pageOwnsLetters: true }), '3', 'digits still open the sprite')
})
