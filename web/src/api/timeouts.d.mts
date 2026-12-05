export const DEFAULT_TIMEOUT_MS: number
export const LONG_TIMEOUT_MS: number
export const LONG_REQUEST_PREFIXES: string[]
export function requestTimeoutMs(path: string): number
export function withTimeout(callerSignal: AbortSignal | undefined, ms: number, env?: { setTimeout: (fn: () => void, ms: number) => unknown; clearTimeout: (id: unknown) => void }): { signal: AbortSignal; timedOut: () => boolean; dispose: () => void }
