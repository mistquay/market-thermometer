import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import { AI_MODEL_SETTINGS_HREF, isSettingsHash, parseSettingsTab, settingsTabHash } from './settingsTab.ts'

test('settings tab is parsed from the hash query and falls back to notify', () => {
  assert.equal(parseSettingsTab('#/settings?tab=ai'), 'ai')
  assert.equal(parseSettingsTab('#/settings?tab=system'), 'system')
  assert.equal(parseSettingsTab('#/settings?foo=1&tab=audit'), 'audit')
  assert.equal(parseSettingsTab('#/settings'), 'notify')
  assert.equal(parseSettingsTab('#/settings?tab=bogus'), 'notify')
  assert.equal(parseSettingsTab(''), 'notify')
  assert.equal(parseSettingsTab(AI_MODEL_SETTINGS_HREF), 'ai')
})

test('only settings hashes are treated as settings routes', () => {
  assert.equal(isSettingsHash('#/settings'), true)
  assert.equal(isSettingsHash('#/settings?tab=ai'), true)
  assert.equal(isSettingsHash('#/settingsx'), false)
  assert.equal(isSettingsHash('#/overview?tab=ai'), false)
})

test('switching tab writes ?tab= back and keeps other query params', () => {
  assert.equal(settingsTabHash('#/settings', 'ai'), '#/settings?tab=ai')
  assert.equal(settingsTabHash('#/settings?tab=ai', 'system'), '#/settings?tab=system')
  assert.equal(settingsTabHash('#/settings?tab=ai', 'notify'), '#/settings')
  assert.equal(settingsTabHash('#/settings?x=1&tab=ai', 'audit'), '#/settings?x=1&tab=audit')
  assert.equal(settingsTabHash('#/overview?tab=brief', 'ai'), '#/settings?tab=ai')
  for (const tab of ['notify', 'system', 'ai', 'audit']) assert.equal(parseSettingsTab(settingsTabHash('#/settings?tab=ai', tab)), tab)
})

test('settings page follows hashchange and the command palette links to AI model config', async () => {
  const settings = await readFile(new URL('./Settings.tsx', import.meta.url), 'utf8')
  assert.match(settings, /addEventListener\('hashchange'/)
  assert.match(settings, /history\.replaceState\(/)
  const app = await readFile(new URL('./App.tsx', import.meta.url), 'utf8')
  assert.match(app, /title: 'AI 模型配置'/)
  assert.match(app, /search: '[^']*ai[^']*模型[^']*'/)
  assert.match(app, /location\.hash = AI_MODEL_SETTINGS_HREF/)
})
