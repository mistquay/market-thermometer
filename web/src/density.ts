import { useSyncExternalStore } from 'react'
import { readStorage, writeStorage } from './safeStorage.ts'
import { DENSITY_STORAGE_KEY, parseDensity, type Density } from './densityMode.ts'

// WP-9：界面密度偏好。首帧由 index.html 的防闪屏脚本设置 <html data-density>，这里负责切换与跨标签页同步。
const changed = 'mt-density-changed'
const readDensity = (): Density => parseDensity(readStorage(DENSITY_STORAGE_KEY))

function applyDensity(density: Density) {
  document.documentElement.dataset.density = density
}

function subscribe(listener: () => void) {
  // 其他标签页改了密度：先同步 data-density 再通知 React。
  const onStorage = (e: StorageEvent) => {
    if (e.key !== null && e.key !== DENSITY_STORAGE_KEY) return
    applyDensity(readDensity())
    listener()
  }
  window.addEventListener(changed, listener)
  window.addEventListener('storage', onStorage)
  return () => {
    window.removeEventListener(changed, listener)
    window.removeEventListener('storage', onStorage)
  }
}

export function useDensity(): Density {
  return useSyncExternalStore(subscribe, readDensity, () => 'comfortable' as Density)
}

export function setDensity(density: Density) {
  writeStorage(DENSITY_STORAGE_KEY, density)
  applyDensity(density)
  window.dispatchEvent(new Event(changed))
}
