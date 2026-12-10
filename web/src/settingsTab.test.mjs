import assert from 'node:assert/strict'
import test from 'node:test'
import { AI_MODEL_SETTINGS_HREF, LEGACY_SETTINGS_TABS, MODULE_SETTINGS_HREF, SETTINGS_TABS, SETTINGS_TAB_LABEL, isSettingsHash, parseSettingsTab, settingsTabHash } from './settingsTab.ts'
import { PERP_SETTINGS_HREF } from './cryptoPerp.ts'

test('settings tab is parsed from the hash query and falls back to notify', () => {
  assert.equal(parseSettingsTab('#/settings?tab=ai'), 'ai')
  assert.equal(parseSettingsTab('#/settings?tab=data'), 'data')
  assert.equal(parseSettingsTab('#/settings?foo=1&tab=account'), 'account')
  assert.equal(parseSettingsTab('#/settings'), 'notify')
  assert.equal(parseSettingsTab('#/settings?tab=bogus'), 'notify')
  assert.equal(parseSettingsTab(''), 'notify')
  assert.equal(parseSettingsTab(AI_MODEL_SETTINGS_HREF), 'ai')
  assert.equal(parseSettingsTab('#/system/settings?tab=data'), 'data')
  assert.equal(AI_MODEL_SETTINGS_HREF, '#/system/settings?tab=ai')
})

test('V16: settings are grouped as notify / data & network / AI / account (plan section 5)', () => {
  assert.deepEqual(SETTINGS_TABS.map((tab) => SETTINGS_TAB_LABEL[tab]), ['通知', '数据与网络', 'AI', '账户'])
  assert.equal(parseSettingsTab(MODULE_SETTINGS_HREF), 'account', 'module switches live under account')
  assert.equal(parseSettingsTab(PERP_SETTINGS_HREF), 'data', 'the crypto perp link opens the tab that holds the perp panel')
  assert.ok(isSettingsHash(PERP_SETTINGS_HREF))
})

test('V16: old tab names keep working as aliases (bookmarks and in-app links)', () => {
  assert.equal(parseSettingsTab('#/settings?tab=system'), 'data', 'old network/password/storage tab opens data & network')
  assert.equal(parseSettingsTab('#/system/settings?tab=system'), 'data')
  assert.equal(parseSettingsTab('#/settings?foo=1&tab=audit'), 'account', 'old audit log tab opens account')
  assert.equal(parseSettingsTab('#/system/settings?tab=modules'), 'account')
  for (const target of Object.values(LEGACY_SETTINGS_TABS)) assert.ok(SETTINGS_TABS.includes(target))
  for (const old of Object.keys(LEGACY_SETTINGS_TABS)) assert.ok(!SETTINGS_TABS.includes(old), `${old} is not also a current tab`)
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
  assert.equal(settingsTabHash('#/system/settings?tab=ai', 'data'), '#/system/settings?tab=data')
  assert.equal(settingsTabHash('#/settings?tab=system', 'account'), '#/system/settings?tab=account', 'switching away from a legacy alias writes the new tab name')
  assert.equal(settingsTabHash('#/system/settings?tab=ai', 'notify'), '#/system/settings')
  assert.equal(settingsTabHash('#/system/settings?x=1&tab=ai', 'account'), '#/system/settings?x=1&tab=account')
  assert.equal(settingsTabHash('#/today?tab=brief', 'ai'), '#/system/settings?tab=ai')
  for (const tab of SETTINGS_TABS) assert.equal(parseSettingsTab(settingsTabHash('#/settings?tab=ai', tab)), tab)
})
