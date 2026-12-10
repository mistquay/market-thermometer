// WP-8：localStorage / sessionStorage 的安全读写。
// 隐私模式、禁用站点数据或配额满时，连访问 window.localStorage 本身都可能抛错，
// 所以取 Storage 对象也放在 try 内；失败时读返回 null、写静默忽略，页面照常可用。

export type StorageArea = 'local' | 'session'
export type StorageLike = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>

function area(kind: StorageArea): StorageLike {
  return kind === 'session' ? globalThis.sessionStorage : globalThis.localStorage
}

function resolve(storage: StorageArea | StorageLike): StorageLike {
  return typeof storage === 'string' ? area(storage) : storage
}

export function readStorage(key: string, storage: StorageArea | StorageLike = 'local'): string | null {
  try {
    return resolve(storage).getItem(key)
  } catch {
    return null
  }
}

export function writeStorage(key: string, value: string, storage: StorageArea | StorageLike = 'local'): boolean {
  try {
    resolve(storage).setItem(key, value)
    return true
  } catch {
    return false
  }
}

export function removeStorage(key: string, storage: StorageArea | StorageLike = 'local'): void {
  try {
    resolve(storage).removeItem(key)
  } catch {
    // 无存储也可用
  }
}

/** 读 JSON；缺失、解析失败或存储不可用时返回 null。 */
export function readStorageJSON(key: string, storage: StorageArea | StorageLike = 'local'): unknown {
  const raw = readStorage(key, storage)
  if (raw == null) return null
  try {
    return JSON.parse(raw)
  } catch {
    return null
  }
}

export function writeStorageJSON(key: string, value: unknown, storage: StorageArea | StorageLike = 'local'): boolean {
  let raw: string
  try {
    raw = JSON.stringify(value)
  } catch {
    return false
  }
  return writeStorage(key, raw, storage)
}

/** 永不抛错的 localStorage 代理，供接受 Storage 参数的既有纯函数使用。 */
export const safeLocalStorage: StorageLike = {
  getItem: (key) => readStorage(key, 'local'),
  setItem: (key, value) => { writeStorage(key, value, 'local') },
  removeItem: (key) => removeStorage(key, 'local'),
}
