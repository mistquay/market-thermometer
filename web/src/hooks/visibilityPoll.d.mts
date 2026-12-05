export type PollContext = { active: () => boolean }
export type PollEnv = {
  setTimeout: (fn: () => void, ms: number) => unknown
  clearTimeout: (id: unknown) => void
  isHidden: () => boolean
  onVisibilityChange: (fn: () => void) => (() => void) | void
}
export type VisibilityPoller = { refresh: () => Promise<void>; stop: () => void; isInFlight: () => boolean }
export function createVisibilityPoller(options: { run: (ctx: PollContext) => unknown; intervalMs: number; immediate?: boolean; env: PollEnv }): VisibilityPoller
