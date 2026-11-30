import { useEffect, useRef } from 'react'

type Handlers<T> = { [K in keyof T]?: (data: T[K]) => void }
type Fallback<T> = () => Promise<Partial<T>>

export function useLiveStream<T extends object>(topic: string | null, handlers: Handlers<T>, fallback: Fallback<T>) {
  const current = useRef({ handlers, fallback })
  current.current = { handlers, fallback }

  useEffect(() => {
    if (!topic) return
    let stopped = false
    let connected = false
    let timer: number | undefined
    const stream = typeof EventSource === 'undefined'
      ? null
      : new EventSource(`/api/stream?topics=${encodeURIComponent(topic)}`)

    const dispatch = <K extends keyof T>(event: K, value: T[K]) => current.current.handlers[event]?.(value)
    const scheduleFallback = () => {
      if (stopped || connected || timer !== undefined) return
      timer = window.setTimeout(async () => {
        try {
          if (!connected && document.visibilityState !== 'hidden') {
            const updates = await current.current.fallback()
            if (!stopped && !connected) {
              for (const event of Object.keys(updates) as (keyof T)[]) {
                const value = updates[event]
                if (value !== undefined) dispatch(event, value)
              }
            }
          }
        } catch {
          // 连接恢复前继续低频重试。
        } finally {
          timer = undefined
          scheduleFallback()
        }
      }, 12_000)
    }

    if (stream) {
      stream.onopen = () => { connected = true }
      stream.onerror = () => {
        connected = false
        scheduleFallback()
      }
      for (const event of Object.keys(current.current.handlers) as (keyof T)[]) {
        stream.addEventListener(String(event), (message: MessageEvent<string>) => {
          if (stopped) return
          try {
            dispatch(event, JSON.parse(message.data) as T[typeof event])
          } catch {
            // 下次行情会继续更新。
          }
        })
      }
    }
    scheduleFallback()
    return () => {
      stopped = true
      stream?.close()
      window.clearTimeout(timer)
    }
  }, [topic])
}
