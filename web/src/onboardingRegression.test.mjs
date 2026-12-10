import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('onboarding waits for overview context and only opens for an empty overview', async () => {
  const app = await readFile(new URL('./App.tsx', import.meta.url), 'utf8')
  assert.match(app, /overviewData === undefined \|\| overviewData\.last/)
  assert.match(app, /OverviewDataContext\.Provider/)
  assert.doesNotMatch(app, /api\.overview\(\)/)
  assert.match(app, /if \(auth === 'in'\) loadModules\(\)/)
  assert.match(app, /\}, \[auth, loadModules\]\)/)
})

test('WP-5 U5: onboarding reports save/sync failures instead of silently moving on', async () => {
  const modal = await readFile(new URL('./OnboardingModal.tsx', import.meta.url), 'utf8')
  assert.match(modal, /模块设置保存失败：/)
  assert.match(modal, /同步启动失败：/)
  assert.match(modal, /role="alert">\{error\}/)
  const failure = modal.match(/catch \(e\) \{\s*\/\/ WP-5 U5：同步启动失败[\s\S]*?\} finally/)?.[0]
  assert.ok(failure, 'sync failure branch exists')
  assert.doesNotMatch(failure, /location\.hash|onClose\(\)/, 'a failed sync must not close the guide or navigate away')
})

test('WP-5 U2: onboarding and the empty overview start the same sync job with the same label', async () => {
  const modal = await readFile(new URL('./OnboardingModal.tsx', import.meta.url), 'utf8')
  const overview = await readFile(new URL('./Overview.tsx', import.meta.url), 'utf8')
  const data = await readFile(new URL('./DataPage.tsx', import.meta.url), 'utf8')
  assert.match(modal, /api\.startSyncFast\(\)/)
  assert.doesNotMatch(modal, /api\.startSync\(/)
  assert.match(overview, /api\.startSyncFast\(/)
  assert.match(modal, /'同步今日数据'/)
  assert.match(overview, /'同步今日数据'/)
  // 数据页空状态引用的按钮必须真实存在。
  const referenced = data.match(/点击右上角「([^」]+)」/)?.[1]
  assert.ok(referenced)
  assert.ok(data.includes(`'${referenced}'`), `DataPage has a button labelled ${referenced}`)
})
