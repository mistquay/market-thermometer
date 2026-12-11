import { useState } from 'react'
import { MODULE_DEFS, type ModuleDef } from './moduleCatalog'
import { ModulePresetPicker } from './ModulePresetPicker'
import { useUIModules } from './hooks/useUIModules'
import { settingText } from './settings/settingsIndex'
import { useInstant } from './settings/useInstant'
import { useToast } from './ui/Feedback'
import { HelpTip } from './ui/HelpTip'
import { SettingGroup } from './ui/SettingGroup'
import { SwitchRow } from './ui/SettingRow'
import { ErrorState, LoadingState } from './ui/StateViews'

const KIND_GROUPS: { kind: ModuleDef['kind']; title: string; description: string }[] = [
  { kind: 'sidebar', title: '页面', description: '关掉后顶部导航与研究菜单里不再出现，后台对应的任务也停下；数据保留，随时可以再打开。' },
  { kind: 'card', title: '首页卡片', description: '只影响“今日”页上是否显示这张卡片。' },
]

/**
 * 功能模块开关（系统设置 · 功能模块，方案 7.10）：场景预设在顶部，每个模块一行“名称 + 说明 + 开关”，改了立即生效、可撤销。
 * 出厂默认关闭的模块只写一行灰字“出厂默认：关”，不再挂与当前状态矛盾的“默认关闭”标签。
 */
export function ModuleSwitches({ onChanged }: { onChanged?: () => void } = {}) {
  const { modules, error, reload, save } = useUIModules()
  const toast = useToast()
  const instant = useInstant()
  const [busyKey, setBusyKey] = useState('')

  const toggle = async (def: ModuleDef, next: boolean) => {
    setBusyKey(def.key)
    await instant({
      label: def.kind === 'card' ? `首页卡片「${def.label}」` : `功能模块「${def.label}」`,
      value: next,
      previous: !next,
      message: def.kind === 'card' ? `${next ? '已在首页显示' : '已从首页隐藏'}「${def.label}」` : `${next ? '已打开' : '已关闭'}「${def.label}」，顶部导航已同步`,
      apply: async (v) => { await save({ [def.key]: v }); onChanged?.() },
    })
    setBusyKey('')
  }

  // 场景预设一次性写入整套模块开关；失败时抛给预设组件在预览里显示原因（预设组件自带撤销）。
  const applyPreset = async (next: Record<string, boolean>) => {
    await save(next)
    toast.success('已按预设更新模块开关，顶部导航与首页卡片已同步')
    onChanged?.()
  }

  if (error && !modules) return <ErrorState title="读取功能模块设置失败" error={error} onRetry={reload} />
  if (!modules) return <LoadingState inline label="正在读取功能模块设置" />
  const preset = settingText('modules.preset')

  return (
    <div className="grid gap-[22px]" data-ux-block="module-switches" data-help-key="module-switches">
      <SettingGroup title={<span className="inline-flex items-center gap-1">按场景一键切换<HelpTip helpKey="module-switches" label="功能模块" /></span>} description={preset.desc}
        actions={<button type="button" className="btn btn-ghost h-7 px-2.5 text-xs" onClick={() => window.dispatchEvent(new CustomEvent('mt-open-guide'))}>打开新手向导</button>}>
        <div className="px-4 py-3" data-setting-key="modules.preset">
          <ModulePresetPicker modules={modules} onApply={applyPreset} />
        </div>
      </SettingGroup>
      {KIND_GROUPS.map((group) => (
        <SettingGroup key={group.kind} title={group.title} description={group.description}>
          {MODULE_DEFS.filter((def) => def.kind === group.kind).map((def) => (
            <SwitchRow key={def.key} settingKey={`module.${def.key}`} title={def.label}
              description={def.pluginHint ? `${def.desc}${def.pluginHint}。` : def.desc}
              badge={def.defaultOn ? undefined : <span className="setting-factory">出厂默认：关</span>}
              checked={modules[def.key] === true} busy={busyKey === def.key} onChange={(next) => { void toggle(def, next) }} />
          ))}
        </SettingGroup>
      ))}
    </div>
  )
}
