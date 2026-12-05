import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

test('job polling has no side effects inside the setState updater', async () => {
  const source = await readFile(new URL('./JobStatusPill.tsx', import.meta.url), 'utf8')
  assert.match(source, /setJob\(next\)/)
  assert.doesNotMatch(source, /setJob\(\(previous\).*publishJobCompletion/s)
  // P9-B4：零监听者的 publishJobCompletion / useJobPoll 已作为死代码删除。
  assert.doesNotMatch(source, /publishJobCompletion|useJobPoll/)
})
