// v4 P18（复评 P2-6）：后台任务状态的轮询间隔（纯函数，便于 node --test）。
// 推送连着时不轮询（状态一变服务端就推）；推送断开时退回轮询：任务运行中 2 秒一次，空闲 15 秒一次。

export const JOB_POLL_RUNNING_MS = 2_000
export const JOB_POLL_IDLE_MS = 15_000

export function jobPollMs(live: boolean, running: boolean): number | null {
  if (live) return null
  return running ? JOB_POLL_RUNNING_MS : JOB_POLL_IDLE_MS
}
