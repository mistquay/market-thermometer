import { useSyncExternalStore } from 'react'
import { readStorage, writeStorage } from './safeStorage.ts'

export type Market = 'cn' | 'us'

export function marketPalette(market: Market) {
  const style = getComputedStyle(document.documentElement)
  return {
    up: style.getPropertyValue(`--${market}-up`).trim(),
    down: style.getPropertyValue(`--${market}-down`).trim(),
    upClass: market === 'cn' ? 'up' : 'us-up',
    downClass: market === 'cn' ? 'down' : 'us-down',
  }
}

const storageKey = 'mt-crypto-palette'
const changed = 'mt-crypto-palette-changed'
const readPreference = (): Market => readStorage(storageKey) === 'cn' ? 'cn' : 'us'

function subscribe(listener: () => void) {
  window.addEventListener(changed, listener)
  window.addEventListener('storage', listener)
  return () => {
    window.removeEventListener(changed, listener)
    window.removeEventListener('storage', listener)
  }
}

export function useCryptoPalette() {
  return useSyncExternalStore(subscribe, readPreference)
}

export function setCryptoPalette(market: Market) {
  writeStorage(storageKey, market)
  window.dispatchEvent(new Event(changed))
}
