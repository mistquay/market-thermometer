import { useEffect, useRef } from 'react'
import { createVisibilityPoller, type PollContext, type PollEnv, type VisibilityPoller } from './visibilityPoll.mjs'

export type { PollContext } from './visibilityPoll.mjs'

const browserEnv: PollEnv = {
  setTimeout: (fn, ms) => window.setTimeout(fn, ms),
  clearTimeout: (id) => window.clearTimeout(id as number),
  isHidden: () => document.visibilityState === 'hidden',
  onVisibilityChange: (fn) => {
    document.addEventListener('visibilitychange', fn)
    return () => document.removeEventListener('visibilitychange', fn)
  },
}

/** 在副作用内部使用的命令式版本（需要与 latestRequest 等每轮上下文配合时）。返回停止函数。 */
export function startVisibilityPoll(run: (ctx: PollContext) => unknown, intervalMs: number, options?: { immediate?: boolean }): VisibilityPoller {
  return createVisibilityPoller({ run, intervalMs, immediate: options?.immediate, env: browserEnv })
}

/**
 * P9-B4：后台标签页自动暂停的轮询。intervalMs 为 null/0/false 时不轮询；
 * 后台暂停、切回前台立即拉取、inFlight 防重入、卸载自动清理。
 * run 总是调用最新闭包；key 变化（或 immediate/interval 变化）时重启，immediate=true 会立即拉取一次。
 */
export function useVisibilityPoll(run: (ctx: PollContext) => unknown, intervalMs: number | null | false | undefined, options?: { immediate?: boolean; key?: string | number }) {
  const latest = useRef(run)
  useEffect(() => { latest.current = run })
  const immediate = options?.immediate ?? false
  const key = options?.key
  useEffect(() => {
    if (!intervalMs || intervalMs <= 0) return
    const poller = startVisibilityPoll((ctx) => latest.current(ctx), intervalMs, { immediate })
    return () => poller.stop()
  }, [intervalMs, immediate, key])
}
