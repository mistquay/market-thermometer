// P9-B4：前端请求默认超时。普通请求 30s；回测、实验室、同步、因子研究、选股冷启动、AI、存储治理等
// 长耗时接口放宽到 180s，避免误杀（后端仍有各自的超时与取消）。

export const DEFAULT_TIMEOUT_MS = 30_000
export const LONG_TIMEOUT_MS = 180_000

export const LONG_REQUEST_PREFIXES = [
  '/api/backtest', // 含 temperature-lab / custom / scan / rotation / combo / robust / ablation
  '/api/screener', // 选股冷启动预热与 factor-research
  '/api/jobs/', // 同步 / 回填任务
  '/api/crypto/sync',
  '/api/crypto/backfill',
  '/api/pm/sync',
  '/api/pm/eval',
  '/api/ai/',
  '/api/storage',
  '/api/workspace/',
  '/api/plugins/install',
  '/api/model/health',
  '/api/industry/attribution',
  '/api/quality',
  '/api/radar',
  '/api/notify/daily-test',
]

/** 按路径（忽略查询串）决定超时。 */
export function requestTimeoutMs(path) {
  const pathname = String(path).split('?')[0]
  return LONG_REQUEST_PREFIXES.some(prefix => pathname.startsWith(prefix)) ? LONG_TIMEOUT_MS : DEFAULT_TIMEOUT_MS
}

/**
 * 组合调用方的取消信号与超时：返回 { signal, timedOut(), dispose() }。
 * 调用方取消时原样传播（AbortError），超时时 timedOut() 为 true，供上层转成明确的超时错误。
 */
export function withTimeout(callerSignal, ms, env = globalThis) {
  const controller = new AbortController()
  let timedOut = false
  const onAbort = () => controller.abort(callerSignal?.reason)
  if (callerSignal) {
    if (callerSignal.aborted) controller.abort(callerSignal.reason)
    else callerSignal.addEventListener('abort', onAbort, { once: true })
  }
  const timer = env.setTimeout(() => { timedOut = true; controller.abort() }, ms)
  return {
    signal: controller.signal,
    timedOut: () => timedOut,
    dispose() {
      env.clearTimeout(timer)
      callerSignal?.removeEventListener?.('abort', onAbort)
    },
  }
}
