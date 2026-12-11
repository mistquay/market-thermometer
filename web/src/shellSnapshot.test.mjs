import test from 'node:test'
import assert from 'node:assert/strict'
import {
  MARKET_SNAPSHOT_KEY, MARKET_SNAPSHOT_MAX_AGE_MS, SHELL_SNAPSHOT_KEY, SHELL_SNAPSHOT_MAX_AGE_MS,
  clearSnapshots, readMarketSnapshot, readShellSnapshot, saveMarketSnapshot, saveShellSnapshot, shouldWriteMarketSnapshot, snapshotAge, snapshotLabel,
} from './shellSnapshot.ts'

function memory() {
  const map = new Map()
  return { map, getItem: (k) => (map.has(k) ? map.get(k) : null), setItem: (k, v) => { map.set(k, String(v)) }, removeItem: (k) => { map.delete(k) } }
}
const broken = { getItem() { throw new Error('denied') }, setItem() { throw new Error('quota') }, removeItem() { throw new Error('denied') } }

// 2026-12-11 15:00 北京时间
const NOW = Date.UTC(2026, 11, 11, 7, 0, 0)
const market = { indices: [{ code: '000001', name: '上证指数', price: 3401.2, pct: 0.52 }], sufficient: true }

test('外壳快照只记登录状态与时间，过旧或形状不对当作没有', () => {
  const s = memory()
  assert.equal(readShellSnapshot(NOW, s), null)
  assert.ok(saveShellSnapshot(NOW, s))
  assert.deepEqual(JSON.parse(s.map.get(SHELL_SNAPSHOT_KEY)), { v: 1, at: NOW, authenticated: true })
  assert.deepEqual(readShellSnapshot(NOW + 1000, s), { v: 1, at: NOW, authenticated: true })
  assert.equal(readShellSnapshot(NOW + SHELL_SNAPSHOT_MAX_AGE_MS + 1, s), null, '超过有效期')
  s.setItem(SHELL_SNAPSHOT_KEY, JSON.stringify({ v: 1, at: NOW, authenticated: false }))
  assert.equal(readShellSnapshot(NOW, s), null)
  s.setItem(SHELL_SNAPSHOT_KEY, JSON.stringify({ v: 2, at: NOW, authenticated: true }))
  assert.equal(readShellSnapshot(NOW, s), null, '版本不对')
  s.setItem(SHELL_SNAPSHOT_KEY, '{oops')
  assert.equal(readShellSnapshot(NOW, s), null, '解析失败')
  s.setItem(SHELL_SNAPSHOT_KEY, JSON.stringify({ v: 1, at: NOW + 3600_000, authenticated: true }))
  assert.equal(readShellSnapshot(NOW, s), null, '时间在未来（时钟被改过）')
})

test('市场带快照：形状校验、有效期、清空', () => {
  const s = memory()
  assert.equal(saveMarketSnapshot({ nope: true }, NOW, s), false, '没有指数数组不写')
  assert.ok(saveMarketSnapshot(market, NOW, s))
  assert.deepEqual(readMarketSnapshot(NOW + 5 * 60_000, s), { v: 1, at: NOW, market })
  assert.equal(readMarketSnapshot(NOW + MARKET_SNAPSHOT_MAX_AGE_MS + 1, s), null)
  saveShellSnapshot(NOW, s)
  clearSnapshots(s)
  assert.equal(s.map.has(SHELL_SNAPSHOT_KEY), false)
  assert.equal(s.map.has(MARKET_SNAPSHOT_KEY), false)
})

test('存储不可用时读返回 null、写返回 false、清空不抛错', () => {
  assert.equal(readShellSnapshot(NOW, broken), null)
  assert.equal(saveShellSnapshot(NOW, broken), false)
  assert.equal(readMarketSnapshot(NOW, broken), null)
  assert.equal(saveMarketSnapshot(market, NOW, broken), false)
  assert.doesNotThrow(() => clearSnapshots(broken))
})

test('写入节流：30 秒内不重复写', () => {
  assert.equal(shouldWriteMarketSnapshot(0, NOW), true)
  assert.equal(shouldWriteMarketSnapshot(NOW, NOW + 29_000), false)
  assert.equal(shouldWriteMarketSnapshot(NOW, NOW + 30_000), true)
})

test('快照过期标注写清多旧、是否在更新（北京时间）', () => {
  assert.equal(snapshotAge(NOW - 20_000, NOW), '刚刚')
  assert.equal(snapshotAge(NOW - 3 * 60_000, NOW), '3 分钟前')
  assert.equal(snapshotAge(NOW - 2 * 3600_000 - 60_000, NOW), '2 小时前')
  // 昨天 15:00 北京时间
  assert.equal(snapshotAge(NOW - 24 * 3600_000, NOW), '昨天 15:00')
  assert.equal(snapshotAge(NOW - 2 * 24 * 3600_000, NOW), '12月9日 15:00')
  // 北京时间 0:30 看前一天 23:50 的快照：跨日写“昨天”，不写“40 分钟前”
  const midnight = Date.UTC(2026, 11, 11, 16, 30, 0)
  assert.equal(snapshotAge(midnight - 40 * 60_000, midnight), '昨天 23:50')
  assert.equal(snapshotLabel(NOW - 3 * 60_000, false, NOW), '上次的数据（3 分钟前）· 更新中')
  assert.equal(snapshotLabel(NOW - 3 * 60_000, true, NOW), '上次的数据（3 分钟前）· 没取到最新数据，稍后自动重试')
})
