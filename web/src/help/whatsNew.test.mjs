import assert from 'node:assert/strict'
import test from 'node:test'
import { WHATS_NEW, hasUnreadWhatsNew, latestWhatsNewId, unreadWhatsNew } from './whatsNew.ts'

const releases = [
  { id: 'c', date: '2027-02-01', title: 'C', items: [] },
  { id: 'b', date: '2027-01-01', title: 'B', items: [] },
  { id: 'a', date: '2026-12-01', title: 'A', items: [] },
]

test('unread releases are the ones newer than the last seen id', () => {
  assert.equal(latestWhatsNewId(releases), 'c')
  assert.deepEqual(unreadWhatsNew('c', releases), [])
  assert.deepEqual(unreadWhatsNew('b', releases).map((r) => r.id), ['c'])
  assert.deepEqual(unreadWhatsNew('a', releases).map((r) => r.id), ['c', 'b'])
  // 从没看过、或看过的版本号已不在列表里：全部算没看过（宁可多提示一次）。
  assert.deepEqual(unreadWhatsNew(undefined, releases).map((r) => r.id), ['c', 'b', 'a'])
  assert.deepEqual(unreadWhatsNew('gone', releases).map((r) => r.id), ['c', 'b', 'a'])
  assert.equal(hasUnreadWhatsNew('c', releases), false)
  assert.equal(hasUnreadWhatsNew('b', releases), true)
  assert.equal(latestWhatsNewId([]), '')
})

test('every release has 1-3 items with in-app links and an id the server accepts', () => {
  const ids = new Set()
  assert.ok(WHATS_NEW.length > 0)
  for (const release of WHATS_NEW) {
    // 与 internal/web/onboarding.go 的 reWhatsNewID 一致。
    assert.match(release.id, /^[0-9A-Za-z._-]{1,32}$/)
    assert.ok(!ids.has(release.id), `duplicate id ${release.id}`)
    ids.add(release.id)
    assert.match(release.date, /^\d{4}-\d{2}-\d{2}$/)
    assert.ok(release.items.length >= 1 && release.items.length <= 3, `${release.id} has 1-3 items`)
    for (const item of release.items) {
      assert.match(item.href, /^#\//, 'links stay inside the app')
      assert.ok(item.title && item.detail && item.linkLabel)
    }
  }
  // 新版本在最前：日期不升序。
  for (let i = 1; i < WHATS_NEW.length; i++) assert.ok(WHATS_NEW[i - 1].date >= WHATS_NEW[i].date, 'newest first')
})
