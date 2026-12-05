export type StreamStatus = 'idle' | 'connecting' | 'connected' | 'reconnecting' | 'offline'
export type StreamHandler = (data: unknown, topic: string) => void
export type StreamSource = {
  addEventListener(type: string, listener: (message: { data: string; target?: unknown }) => void): void
  close(): void
  onopen: ((event?: unknown) => void) | null
  onerror: ((event?: unknown) => void) | null
}
export type StreamHubEnv = {
  createEventSource: ((url: string) => StreamSource | null) | null
  setTimeout: (fn: () => void, ms: number) => unknown
  clearTimeout: (id: unknown) => void
  isHidden?: () => boolean
  debounceMs?: number
}
export type StreamSubscription = {
  topics: string | string[]
  handlers?: Record<string, StreamHandler>
  onReconnect?: (info: { first: boolean }) => void
  onResume?: (info: { connected: boolean }) => void
}
export type StreamHub = {
  subscribe(subscription: StreamSubscription): () => void
  handleVisibility(): void
  getStatus(): StreamStatus
  subscribeStatus(listener: (status: StreamStatus) => void): () => void
  debug(): { topics: string[]; refs: Record<string, number>; opens: number; failures: number; subscribers: number; connections: number }
  reset(): void
}
export const DEFAULT_DEBOUNCE_MS: number
export const OFFLINE_AFTER_FAILURES: number
export const BACKOFF_BASE_MS: number
export const BACKOFF_MAX_MS: number
export function normalizeTopics(input: string | string[] | null | undefined): string[]
export function buildStreamURL(topics: string | string[]): string
export function nextBackoff(attempt: number, base?: number, max?: number): number
export function statusAfterFailure(failures: number): StreamStatus
export function parseEnvelope(raw: string): { topic: string; data: unknown }
export function createStreamHub(env: StreamHubEnv): StreamHub
