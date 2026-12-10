import assert from 'node:assert/strict'
import test from 'node:test'
import {
  MODULE_DEFS, MODULE_PRESETS, applyModulePreset, defaultModules, matchModulePreset, modulePresetDiff, modulePresetPluginHints, sameModuleSwitches,
  withModuleDefaults,
} from './moduleCatalog.ts'

const keys = (defs) => defs.map((def) => def.key)
const preset = (key) => MODULE_PRESETS.find((item) => item.key === key)
// 旧版后端的原始返回：没有首页卡片键（缺失的键按前端默认补齐），portfolio/sim/notes 默认关。
const serverDefaults = { backtest: true, portfolio: false, sim: false, notes: false, crypto: false, predict: false }

test('three scenario presets, each sets every known module explicitly', () => {
  assert.deepEqual(MODULE_PRESETS.map((item) => item.key), ['ashare', 'quant', 'global'])
  assert.deepEqual(MODULE_PRESETS.map((item) => item.label), ['A 股择时与选股', '全市场量化', '加密与预测市场'])
  for (const item of MODULE_PRESETS) {
    assert.deepEqual(Object.keys(item.modules).sort(), keys(MODULE_DEFS).sort(), `${item.key} covers exactly the module catalog`)
    for (const value of Object.values(item.modules)) assert.equal(typeof value, 'boolean')
    assert.ok(item.desc.length > 0)
  }
  const signatures = MODULE_PRESETS.map((item) => JSON.stringify(keys(MODULE_DEFS).map((key) => item.modules[key])))
  assert.equal(new Set(signatures).size, MODULE_PRESETS.length, 'presets are pairwise different')
})

test('preset contents match their scenario', () => {
  assert.equal(preset('ashare').modules.crypto, false)
  assert.equal(preset('ashare').modules.predict, false)
  assert.equal(preset('ashare').modules.tdxUnusual, true)
  assert.equal(preset('quant').modules.backtest, true)
  assert.equal(preset('quant').modules.portfolio, true)
  assert.equal(preset('quant').modules.sim, true)
  assert.equal(preset('global').modules.crypto, true)
  assert.equal(preset('global').modules.predict, true)
  assert.equal(preset('global').modules.backtest, false)
  assert.equal(preset('global').modules.sim, false)
})

test('applyModulePreset writes explicit false for modules to hide and keeps unknown keys', () => {
  const current = { ...defaultModules(), futureModule: true }
  const snapshot = structuredClone(current)
  const next = applyModulePreset(current, preset('global'))
  assert.deepEqual(current, snapshot, 'input is not mutated')
  assert.equal(next.futureModule, true)
  for (const def of MODULE_DEFS) assert.equal(next[def.key], preset('global').modules[def.key], def.key)
  // PUT /api/modules 逐键合并：要关闭的模块必须显式出现在请求里。
  assert.equal(next.backtest, false)
  assert.equal(next.tdxTopBoard, false)
  assert.deepEqual(applyModulePreset(next, preset('global')), next, 'idempotent')
})

test('diff compares effective values, so missing home-card keys count as on', () => {
  const diff = modulePresetDiff(serverDefaults, preset('global'))
  assert.deepEqual(keys(diff.turnOn).sort(), ['crypto', 'notes', 'predict'])
  assert.deepEqual(keys(diff.turnOff).sort(), ['backtest', 'tdxTopBoard', 'tdxUnusual'])
  assert.deepEqual(keys(diff.unchanged).sort(), ['portfolio', 'sim'])
  assert.equal(diff.turnOn.length + diff.turnOff.length + diff.unchanged.length, MODULE_DEFS.length)
  // 与页面勾选状态（withModuleDefaults）一致。
  for (const def of diff.turnOff) assert.equal(withModuleDefaults(serverDefaults)[def.key], true)
  for (const def of diff.turnOn) assert.equal(withModuleDefaults(serverDefaults)[def.key], false)
})

test('after applying, the preset is current and the diff is empty', () => {
  for (const item of MODULE_PRESETS) {
    const next = applyModulePreset(serverDefaults, item)
    assert.equal(matchModulePreset(next)?.key, item.key)
    const diff = modulePresetDiff(next, item)
    assert.equal(diff.turnOn.length + diff.turnOff.length, 0)
    assert.equal(diff.unchanged.length, MODULE_DEFS.length)
  }
  assert.equal(matchModulePreset(serverDefaults), null)
  assert.equal(matchModulePreset({}), null, 'frontend defaults are not one of the presets')
  assert.equal(matchModulePreset({ ...applyModulePreset({}, preset('quant')), futureModule: false })?.key, 'quant', 'unknown keys do not affect matching')
})

test('undo: writing back the previous effective snapshot restores the original switches', () => {
  const previous = withModuleDefaults(serverDefaults)
  const applied = applyModulePreset(serverDefaults, preset('ashare'))
  // 撤销等于把应用前的整套开关再 PUT 一次（逐键合并会覆盖预设写入的每个已知键）。
  const restored = { ...applied, ...previous }
  assert.deepEqual(withModuleDefaults(restored), previous)
})

test('plugin hints only mention modules that the preset turns on', () => {
  const hints = modulePresetPluginHints(modulePresetDiff(serverDefaults, preset('global')))
  assert.equal(hints.length, 2)
  assert.ok(hints.some((hint) => hint.includes('加密行情')))
  assert.ok(hints.some((hint) => hint.includes('Polymarket')))
  assert.deepEqual(modulePresetPluginHints(modulePresetDiff(serverDefaults, preset('quant'))), [])
})

test('sameModuleSwitches compares effective known keys only (undo is offered only while switches still equal the preset)', () => {
  const applied = applyModulePreset(serverDefaults, preset('ashare'))
  assert.equal(sameModuleSwitches(applied, { ...applied, futureModule: true }), true)
  assert.equal(sameModuleSwitches({}, defaultModules()), true, 'missing keys fall back to defaults')
  assert.equal(sameModuleSwitches(applied, { ...applied, notes: !applied.notes }), false, 'a manual toggle after applying invalidates undo')
})

test('frontend module defaults match the backend (store.DefaultUIModules): advanced modules start off', () => {
  const defaults = defaultModules()
  assert.deepEqual(defaults, { backtest: true, portfolio: false, sim: false, notes: false, crypto: false, predict: false, tdxUnusual: true, tdxTopBoard: true })
  assert.deepEqual(withModuleDefaults(serverDefaults), defaults, 'old backend response plus frontend defaults equals the new backend defaults')
})
