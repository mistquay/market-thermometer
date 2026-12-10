import assert from 'node:assert/strict'
import test from 'node:test'
import { AI_MODEL_SETTINGS_HREF, isSettingsHash, parseSettingsTab, settingsTabHash } from './settingsTab.ts'

test('settings tab is parsed from the hash query and falls back to notify', () => {
  assert.equal(parseSettingsTab('#/settings?tab=ai'), 'ai')
  assert.equal(parseSettingsTab('#/settings?tab=system'), 'system')
  assert.equal(parseSettingsTab('#/settings?foo=1&tab=audit'), 'audit')
  assert.equal(parseSettingsTab('#/settings'), 'notify')
  assert.equal(parseSettingsTab('#/settings?tab=bogus'), 'notify')
  assert.equal(parseSettingsTab(''), 'notify')
  assert.equal(parseSettingsTab(AI_MODEL_SETTINGS_HREF), 'ai')
  assert.equal(parseSettingsTab('#/system/settings?tab=system'), 'system')
  assert.equal(AI_MODEL_SETTINGS_HREF, '#/system/settings?tab=ai')
})

test('only settings hashes are treated as settings routes', () => {
  assert.equal(isSettingsHash('#/settings'), true)
  assert.equal(isSettingsHash('#/settings?tab=ai'), true)
  assert.equal(isSettingsHash('#/settingsx'), false)
  assert.equal(isSettingsHash('#/overview?tab=ai'), false)
  assert.equal(isSettingsHash('#/system/settings?tab=ai'), true)
  assert.equal(isSettingsHash('#/system'), false, 'the bare system route opens data sync')
})

test('switching tab writes ?tab= back and keeps other query params', () => {
  assert.equal(settingsTabHash('#/settings', 'ai'), '#/system/settings?tab=ai', 'legacy hashes are rewritten to the new route')
  assert.equal(settingsTabHash('#/system/settings?tab=ai', 'system'), '#/system/settings?tab=system')
  assert.equal(settingsTabHash('#/system/settings?tab=ai', 'notify'), '#/system/settings')
  assert.equal(settingsTabHash('#/system/settings?x=1&tab=ai', 'audit'), '#/system/settings?x=1&tab=audit')
  assert.equal(settingsTabHash('#/today?tab=brief', 'ai'), '#/system/settings?tab=ai')
  for (const tab of ['notify', 'system', 'ai', 'audit']) assert.equal(parseSettingsTab(settingsTabHash('#/settings?tab=ai', tab)), tab)
})
