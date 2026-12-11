// v4 P16：首屏快照（方案 10.3 第 7 项）。纯逻辑 + 安全存储，便于 node --test（shellSnapshot.test.mjs）。
//
// 1. 外壳：只记“这个浏览器上次是登录状态”和时间，不存任何业务数据。打开页面时据此先按已登录渲染外壳与当前页
//    （页面数据请求与 /api/bootstrap 并行发出，不再等 bootstrap 一个往返）；bootstrap 回来说没登录、或任何接口返回 401，
//    立刻清空快照并回到登录页，页面上不会留下旧数据（页面数据都来自需要登录的接口，过期会话拿不到）。
// 2. 首页市场带：上一次成功取到的指数、成交额与涨跌家数（公开行情，不含自选与持仓），打开首页时先显示并标
//    “x 分钟前 · 更新中”，新数据到达后替换；只在确认已登录之后才显示，取新数据失败时标“没取到最新数据”。
// 读写全部经 safeStorage（隐私模式、配额满时静默失败），键带版本号，读到的形状不对或太旧一律当作没有。

import { readStorageJSON, removeStorage, writeStorageJSON, type StorageArea, type StorageLike } from './safeStorage.ts'

export const SHELL_SNAPSHOT_KEY = 'mt-shell-snapshot-v1'
export const MARKET_SNAPSHOT_KEY = 'mt-market-snapshot-v1'
/** 乐观登录只认 14 天内的快照（与服务端会话时长同一量级；更久没打开就老老实实先验证）。 */
export const SHELL_SNAPSHOT_MAX_AGE_MS = 14 * 24 * 3600_000
/** 市场带快照最多显示 4 天前的（覆盖长周末）；更旧的不如直接显示“正在取报价”。 */
export const MARKET_SNAPSHOT_MAX_AGE_MS = 4 * 24 * 3600_000
/** 市场带快照的写入间隔：指数 3 秒一跳，没必要每跳都写本地存储。 */
export const MARKET_SNAPSHOT_WRITE_MS = 30_000

type Store = StorageArea | StorageLike

export type ShellSnapshot = { v: 1; at: number; authenticated: true }
export type MarketSnapshot<T> = { v: 1; at: number; market: T }

const validAt = (at: unknown, now: number, maxAge: number): at is number =>
  typeof at === 'number' && Number.isFinite(at) && at <= now + 60_000 && now - at <= maxAge

export function readShellSnapshot(now = Date.now(), storage: Store = 'local'): ShellSnapshot | null {
  const raw = readStorageJSON(SHELL_SNAPSHOT_KEY, storage) as Partial<ShellSnapshot> | null
  if (!raw || typeof raw !== 'object' || raw.v !== 1 || raw.authenticated !== true || !validAt(raw.at, now, SHELL_SNAPSHOT_MAX_AGE_MS)) return null
  return { v: 1, at: raw.at, authenticated: true }
}

export function saveShellSnapshot(now = Date.now(), storage: Store = 'local'): boolean {
  return writeStorageJSON(SHELL_SNAPSHOT_KEY, { v: 1, at: now, authenticated: true } satisfies ShellSnapshot, storage)
}

/** 退出登录、会话过期（401）、bootstrap 说没登录时调用：外壳与市场带快照一起清掉。 */
export function clearSnapshots(storage: Store = 'local'): void {
  removeStorage(SHELL_SNAPSHOT_KEY, storage)
  removeStorage(MARKET_SNAPSHOT_KEY, storage)
}

/** 市场带的最小形状校验：有指数数组（数据本身由 MarketStrip 按字段防御性渲染）。 */
function looksLikeMarket(value: unknown): boolean {
  return !!value && typeof value === 'object' && Array.isArray((value as { indices?: unknown }).indices)
}

export function readMarketSnapshot<T>(now = Date.now(), storage: Store = 'local'): MarketSnapshot<T> | null {
  const raw = readStorageJSON(MARKET_SNAPSHOT_KEY, storage) as Partial<MarketSnapshot<T>> | null
  if (!raw || typeof raw !== 'object' || raw.v !== 1 || !validAt(raw.at, now, MARKET_SNAPSHOT_MAX_AGE_MS) || !looksLikeMarket(raw.market)) return null
  return { v: 1, at: raw.at, market: raw.market as T }
}

export function saveMarketSnapshot<T>(market: T, now = Date.now(), storage: Store = 'local'): boolean {
  if (!looksLikeMarket(market)) return false
  return writeStorageJSON(MARKET_SNAPSHOT_KEY, { v: 1, at: now, market } satisfies MarketSnapshot<T>, storage)
}

/** 上一次写入之后是否该再写一次（节流）。 */
export function shouldWriteMarketSnapshot(lastWrite: number, now: number): boolean {
  return lastWrite <= 0 || now - lastWrite >= MARKET_SNAPSHOT_WRITE_MS
}

const pad = (n: number) => String(n).padStart(2, '0')

/** 北京时间的日期与时刻（不依赖浏览器时区）。 */
function shanghai(ms: number): { day: string; time: string; md: string } {
  const d = new Date(ms + 8 * 3600_000)
  return {
    day: `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`,
    time: `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`,
    md: `${d.getUTCMonth() + 1}月${d.getUTCDate()}日`,
  }
}

/** 快照有多旧：刚刚 / x 分钟前 / x 小时前（同一天）/ 昨天 15:00 / 12月9日 15:00（北京时间）。 */
export function snapshotAge(at: number, now = Date.now()): string {
  const diff = Math.max(0, now - at)
  if (diff < 60_000) return '刚刚'
  const a = shanghai(at), n = shanghai(now)
  if (a.day === n.day) return diff < 3600_000 ? `${Math.floor(diff / 60_000)} 分钟前` : `${Math.floor(diff / 3600_000)} 小时前`
  if (a.day === shanghai(now - 24 * 3600_000).day) return `昨天 ${a.time}`
  return `${a.md} ${a.time}`
}

/** 市场带快照的标注：“上次的数据（x 分钟前）· 更新中”；取新数据失败时改成“没取到最新数据”。 */
export function snapshotLabel(at: number, failed: boolean, now = Date.now()): string {
  return `上次的数据（${snapshotAge(at, now)}）· ${failed ? '没取到最新数据，稍后自动重试' : '更新中'}`
}
