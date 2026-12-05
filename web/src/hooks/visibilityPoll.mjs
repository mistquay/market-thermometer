// P9-B4：后台标签页感知的轮询器纯逻辑（不依赖 DOM，便于 node --test）。
// - 标签页隐藏时不发请求、不挂定时器；切回前台立即拉取一次再恢复节奏；
// - 内置 inFlight 防重入：上一轮未完成时跳过本轮；
// - 每轮结束后才排下一轮（setTimeout 链），慢请求不会堆积；
// - run 收到 { active }，停止后 active() 为 false，用于丢弃过期响应。

export function createVisibilityPoller({ run, intervalMs, immediate = false, env }) {
  let stopped = false
  let inFlight = false
  let timer = null
  const ctx = { active: () => !stopped }

  const clear = () => {
    if (timer !== null) env.clearTimeout(timer)
    timer = null
  }
  const schedule = () => {
    clear()
    if (stopped || env.isHidden()) return
    timer = env.setTimeout(() => { timer = null; void tick() }, intervalMs)
  }
  const tick = async () => {
    if (stopped || env.isHidden()) return
    if (inFlight) return
    inFlight = true
    clear()
    try {
      await run(ctx)
    } catch {
      // 轮询失败静默重试，由调用方自行展示错误。
    } finally {
      inFlight = false
      schedule()
    }
  }
  const removeListener = env.onVisibilityChange(() => {
    if (stopped) return
    if (env.isHidden()) clear()
    else void tick()
  })
  if (immediate) void tick()
  else schedule()

  return {
    /** 立即拉取一次（若正在请求中则忽略）。 */
    refresh: () => tick(),
    stop() {
      stopped = true
      clear()
      removeListener?.()
    },
    isInFlight: () => inFlight,
  }
}
