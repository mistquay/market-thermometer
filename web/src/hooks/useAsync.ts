import { useCallback, useEffect, useRef, useState } from 'react'

export type AsyncState<T> = {
  data?: T
  loading: boolean
  error?: Error
  retry: () => void
}

export function useAsync<T>(key: string, fetcher: (signal: AbortSignal) => Promise<T>): AsyncState<T> {
  const [state, setState] = useState<Omit<AsyncState<T>, 'retry'>>({ loading: true })
  const [attempt, setAttempt] = useState(0)
  const sequence = useRef(0)
  const retry = useCallback(() => setAttempt((value) => value + 1), [])

  useEffect(() => {
    const controller = new AbortController()
    const current = ++sequence.current
    setState((previous) => ({ ...previous, loading: true, error: undefined }))
    fetcher(controller.signal).then(
      (data) => {
        if (current === sequence.current && !controller.signal.aborted) setState({ data, loading: false })
      },
      (reason) => {
        if (current === sequence.current && !controller.signal.aborted) setState({ loading: false, error: reason instanceof Error ? reason : new Error(String(reason)) })
      },
    )
    return () => controller.abort()
  }, [key, fetcher, attempt])

  return { ...state, retry }
}
