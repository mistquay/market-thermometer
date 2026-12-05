import { useSyncExternalStore } from 'react'
import { createStreamHub, type StreamSource, type StreamStatus } from './streamHubCore.mjs'

export type { StreamStatus, StreamSubscription, StreamHandler } from './streamHubCore.mjs'

// P9-B1：全站唯一的 SSE 总线。任意页面并发 /api/stream 恒 ≤ 1 条。
export const streamHub = createStreamHub({
  createEventSource: typeof EventSource === 'undefined' ? null : (url: string) => new EventSource(url) as unknown as StreamSource,
  setTimeout: (fn, ms) => window.setTimeout(fn, ms),
  clearTimeout: (id) => window.clearTimeout(id as number),
  isHidden: () => typeof document !== 'undefined' && document.visibilityState === 'hidden',
})

if (typeof document !== 'undefined') {
  document.addEventListener('visibilitychange', () => streamHub.handleVisibility())
}

/** 当前推流连接状态（connected / connecting / reconnecting / offline / idle）。 */
export function useStreamStatus(): StreamStatus {
  return useSyncExternalStore(streamHub.subscribeStatus, streamHub.getStatus, () => 'idle')
}

export const STREAM_STATUS_TEXT: Record<StreamStatus, string> = {
  idle: '未订阅',
  connecting: '连接中',
  connected: '实时推流',
  reconnecting: '重连中',
  offline: '降级轮询',
}
