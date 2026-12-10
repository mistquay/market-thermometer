import { useState } from 'react'
import { LayoutGrid } from 'lucide-react'
import { MODULE_DEFS } from './moduleCatalog'
import { ModulePresetPicker } from './ModulePresetPicker'
import { useUIModules } from './hooks/useUIModules'
import { useToast } from './ui/Feedback'
import { ErrorState, LoadingState } from './ui/StateViews'

/**
 * V16：功能模块开关（原「插件与模块」页的模块 tab，方案第 5 节“模块开关移到设置”）。
 * 场景预设 + 逐项开关；关闭只是隐藏导航入口与首页卡片，数据不会丢失。加密与 Polymarket 默认关闭（决策 D2）。
 */
export function ModuleSwitches() {
  const { modules, error, reload, save } = useUIModules()
  const toast = useToast()
  const [busyKey, setBusyKey] = useState('')

  const toggle = async (key: string, next: boolean) => {
    setBusyKey(key)
    try {
      await save({ [key]: next })
      const def = MODULE_DEFS.find((item) => item.key === key)
      const name = def?.label ?? key
      toast.success(def?.kind === 'card' ? `${next ? '已在首页显示' : '已从首页隐藏'}「${name}」` : `${next ? '已启用' : '已关闭'}「${name}」，顶部导航已同步`)
    } catch (e) {
      toast.error(`模块设置保存失败：${e instanceof Error ? e.message : String(e)}`)
    } finally {
      setBusyKey('')
    }
  }

  // 场景预设一次性写入整套模块开关；失败时抛给预设组件在预览里显示原因。
  const applyPreset = async (next: Record<string, boolean>) => {
    await save(next)
    toast.success('已更新模块开关，顶部导航与首页卡片已同步')
  }

  return (
    <section className="panel overflow-hidden" id="modules" aria-label="功能模块" data-ux-block="module-switches">
      <div className="panel-head flex-wrap border-b border-[var(--line)]">
        <LayoutGrid className="h-4 w-4 text-[var(--accent)]" />
        <strong>功能模块</strong>
        <span className="muted text-xs">关掉不用的功能，顶部导航、研究菜单和首页卡片立即隐藏，数据不会丢失</span>
        <button type="button" className="btn ml-auto h-7 px-2.5 text-xs" onClick={() => window.dispatchEvent(new CustomEvent('mt-open-guide'))}>
          新手向导
        </button>
      </div>
      {error && !modules ? (
        <div className="p-4"><ErrorState title="读取功能模块设置失败" error={error} onRetry={reload} /></div>
      ) : !modules ? (
        <LoadingState inline label="正在读取功能模块设置" className="px-5 py-4" />
      ) : (
        <>
          <ModulePresetPicker modules={modules} onApply={applyPreset} className="border-b border-[var(--line)] px-5 pt-4 pb-4" />
          <div className="grid grid-cols-1 gap-3 p-5 md:grid-cols-2">
            {MODULE_DEFS.map((def) => {
              const on = modules[def.key] === true
              const id = `module-switch-${def.key}`
              return (
                <div key={def.key}
                  className={`flex items-start justify-between gap-4 rounded-lg border p-3.5 ${on ? 'border-[var(--accent)]/60 bg-[var(--accent-soft)]/30' : 'border-[var(--line)] bg-[var(--bg-subtle)]'}`}>
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <label htmlFor={id} className="cursor-pointer text-sm font-semibold text-[var(--ink)]">{def.label}</label>
                      <span className="tag tag-muted">{def.badge}</span>
                      {def.defaultOn ? null : <span className="tag tag-muted" title="新部署时的默认状态">默认关闭</span>}
                    </div>
                    <p className="m-0 text-xs leading-relaxed text-[var(--ink-2)]">{def.desc}</p>
                    {def.pluginHint && <p className="m-0 text-[11px] text-[var(--ink-3)]">{def.pluginHint}</p>}
                  </div>
                  <input id={id} type="checkbox" className="mt-1 h-4 w-4 shrink-0 cursor-pointer accent-[var(--accent)]"
                    checked={on} disabled={busyKey === def.key} onChange={(e) => toggle(def.key, e.target.checked)} />
                </div>
              )
            })}
          </div>
        </>
      )}
    </section>
  )
}
