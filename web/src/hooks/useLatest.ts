import { useEffect, useMemo } from 'react'

export function latestRequest() {
  let active: AbortController | undefined
  const cancel = () => {
    active?.abort()
    active = undefined
  }
  return {
    cancel,
    start() {
      cancel()
      const controller = new AbortController()
      active = controller
      return { signal: controller.signal, current: () => active === controller && !controller.signal.aborted }
    },
  }
}

export function useLatest() {
  const request = useMemo(latestRequest, [])
  useEffect(() => request.cancel, [request])
  return request
}
