import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { JOB_POLL_IDLE_MS, JOB_POLL_RUNNING_MS, jobPollMs } from './jobStatusCore.ts'

// v4 P18（复评 P2-6）：推送连着时不轮询任务状态；断开时退回轮询（运行中 2 秒、空闲 15 秒）。
test('job status polls only when the push stream is down', () => {
  assert.equal(jobPollMs(true, true), null)
  assert.equal(jobPollMs(true, false), null)
  assert.equal(jobPollMs(false, true), JOB_POLL_RUNNING_MS)
  assert.equal(jobPollMs(false, false), JOB_POLL_IDLE_MS)
  assert.ok(JOB_POLL_IDLE_MS >= 10_000, 'idle fallback poll stays slow')
})

// 页面不再各自请求 /api/jobs/current：只有共享的 hooks/jobStatus.ts 调 api.currentJob()。
test('only the shared job status hook calls api.currentJob()', () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const offenders = []
  const walk = (dir) => {
    for (const name of readdirSync(dir)) {
      const path = join(dir, name)
      if (statSync(path).isDirectory()) { walk(path); continue }
      if (!/\.tsx?$/.test(name) || /\.test\./.test(name)) continue
      if (path.endsWith(join('hooks', 'jobStatus.ts')) || path.endsWith(join('api', 'endpoints.ts'))) continue
      if (/api\.currentJob\(/.test(readFileSync(path, 'utf8'))) offenders.push(path)
    }
  }
  walk(root)
  assert.deepEqual(offenders, [])
})
