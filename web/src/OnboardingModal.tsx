import { useEffect, useState } from 'react'
import { Blocks, CheckCircle2, Play, Sparkles, X } from 'lucide-react'
import { api } from './api'
import { MODULE_DEFS, minimalModules } from './moduleCatalog'
import { ModulePresetPicker } from './ModulePresetPicker'

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e)) || '未知错误'

export function OnboardingModal({
  open,
  onClose,
  modules,
  onModulesChange,
}: {
  open: boolean
  onClose: () => void
  modules: Record<string, boolean>
  onModulesChange: (next: Record<string, boolean>) => void
}) {
  const [step, setStep] = useState<1 | 2 | 3>(1)
  const [draftMods, setDraftMods] = useState<Record<string, boolean>>(modules)
  const [pluginCount, setPluginCount] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const [syncStarted, setSyncStarted] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    setDraftMods(modules)
  }, [modules])

  useEffect(() => {
    if (!open) return
    api.pluginsCatalog().then(
      (c) => setPluginCount(c.items.filter((x) => x.installed && x.enabled).length),
      () => setPluginCount(null),
    )
  }, [open])

  if (!open) return null

  const goStep = (next: 1 | 2 | 3) => {
    setError('')
    setStep(next)
  }

  const saveStep1 = async () => {
    setBusy(true)
    setError('')
    try {
      const saved = await api.saveUIModules(draftMods)
      onModulesChange(saved)
      window.dispatchEvent(new CustomEvent('mt-modules-changed', { detail: saved }))
      setStep(2)
    } catch (e) {
      // WP-5 U5：保存失败时留在第 1 步并说明原因，而不是静默无反应。
      setError(`模块设置保存失败：${errorText(e)}`)
    } finally {
      setBusy(false)
    }
  }

  // WP-5 U2：与首页空状态的「同步今日数据」使用同一个极速同步任务（sync-fast），
  // 数秒内即可生成今日温度；全市场个股可稍后在数据同步页后台补齐。
  const triggerFirstSync = async () => {
    setBusy(true)
    setError('')
    try {
      const job = await api.startSyncFast()
      setSyncStarted(true)
      try {
        localStorage.setItem('mt-onboarded-v1', '1')
      } catch {
        // ignore
      }
      setTimeout(() => {
        onClose()
        location.hash = `#/overview?sync=${job.id}`
      }, 900)
    } catch (e) {
      // WP-5 U5：同步启动失败时不跳转，留在第 3 步显示原因并允许重试。
      setError(`同步启动失败：${errorText(e)}`)
    } finally {
      setBusy(false)
    }
  }

  const finish = () => {
    try {
      localStorage.setItem('mt-onboarded-v1', '1')
    } catch {
      // ignore
    }
    onClose()
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4 backdrop-blur-xs">
      <div className="relative w-full max-w-xl overflow-hidden rounded-2xl border border-[var(--line-strong)] bg-[var(--panel)] shadow-2xl">
        <div className="flex items-center justify-between border-b border-[var(--line)] bg-[var(--bg-subtle)] px-6 py-4">
          <div className="flex items-center gap-2.5">
            <span className="flex h-8 w-8 items-center justify-center rounded-xl bg-[var(--accent-soft)] text-[var(--accent)]">
              <Sparkles className="h-4 w-4" />
            </span>
            <div>
              <h2 className="m-0 text-base font-semibold text-[var(--ink)]">欢迎使用脉图投研 · 3 步极简上手</h2>
              <p className="m-0 text-xs text-[var(--ink-2)]">第 {step} / 3 步 · 随时可在「插件与模块」页面调整</p>
            </div>
          </div>
          <button
            type="button"
            onClick={finish}
            className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--ink-3)] hover:bg-[var(--panel-2)] hover:text-[var(--ink)]"
            aria-label="关闭引导"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="max-h-[calc(100dvh_-_8rem)] overflow-y-auto p-6">
          {step === 1 && (
            <div className="space-y-4">
              <div>
                <h3 className="m-0 text-sm font-semibold text-[var(--ink)]">1. 选择你想在左侧栏显示的功能模块</h3>
                <p className="mt-1 mb-0 text-xs text-[var(--ink-2)]">
                  「今日市场」和「选股与看盘」始终保留。把暂时用不到的进阶功能关掉，界面会清爽很多：
                </p>
              </div>
              <ModulePresetPicker
                modules={draftMods}
                onApply={setDraftMods}
                note="点击「下一步」时保存。"
                label={(def) => def.guideLabel}
                className="rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-3"
              />
              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                {MODULE_DEFS.map((m) => {
                  const on = !!draftMods[m.key]
                  return (
                    <label
                      key={m.key}
                      className={`flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 transition-colors ${
                        on
                          ? 'border-[var(--accent)] bg-[var(--accent-soft)]/50'
                          : 'border-[var(--line)] bg-[var(--bg-subtle)] hover:border-[var(--line-strong)]'
                      }`}
                    >
                      <input
                        type="checkbox"
                        className="mt-0.5 h-4 w-4 accent-[var(--accent)]"
                        checked={on}
                        onChange={(e) => setDraftMods({ ...draftMods, [m.key]: e.target.checked })}
                      />
                      <div className="min-w-0">
                        <div className="text-xs font-semibold text-[var(--ink)]">{m.guideLabel}</div>
                        <div className="mt-0.5 text-[11px] leading-snug text-[var(--ink-2)]">{m.guideDesc}</div>
                      </div>
                    </label>
                  )
                })}
              </div>
              {error && <p className="error m-0" role="alert">{error}</p>}
              <div className="flex items-center justify-between pt-2">
                <button
                  type="button"
                  className="btn btn-ghost text-xs"
                  onClick={() => setDraftMods(minimalModules(draftMods))}
                >
                  极简新手模式（全部精简）
                </button>
                <button type="button" className="btn btn-primary" disabled={busy} onClick={saveStep1}>
                  下一步：数据源插件 →
                </button>
              </div>
            </div>
          )}

          {step === 2 && (
            <div className="space-y-4">
              <div className="flex items-start gap-3 rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4">
                <Blocks className="mt-0.5 h-5 w-5 shrink-0 text-[var(--accent)]" />
                <div className="space-y-1.5">
                  <div className="text-sm font-semibold text-[var(--ink)]">
                    2. 独立插件架构已就绪
                    {pluginCount !== null && <span className="tag tag-ok ml-2">已启用 {pluginCount} 个插件</span>}
                  </div>
                  <p className="m-0 text-xs leading-relaxed text-[var(--ink-2)]">
                    所有数据源与消息推送渠道均已从主程序解耦为标准独立插件（支持 Go 原生编译包与 Python 脚本插件）。
                    系统已自动为你挂载中证指数、东方财富、通达信、腾讯财经等核心 A 股免费插件。
                  </p>
                  <p className="m-0 text-xs text-[var(--ink-3)]">
                    后续可在「插件与模块」页随时安装币安、OKX、Polymarket 或添加第三方 Git 插件仓库源。
                  </p>
                </div>
              </div>
              <div className="flex items-center justify-between pt-2">
                <button type="button" className="btn btn-ghost text-xs" onClick={() => goStep(1)}>
                  ← 上一步
                </button>
                <button type="button" className="btn btn-primary" onClick={() => goStep(3)}>
                  下一步：同步市场数据 →
                </button>
              </div>
            </div>
          )}

          {step === 3 && (
            <div className="space-y-4">
              <div className="flex items-start gap-3 rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4">
                <CheckCircle2 className="mt-0.5 h-5 w-5 shrink-0 text-[var(--ok)]" />
                <div className="space-y-1.5">
                  <div className="text-sm font-semibold text-[var(--ink)]">3. 一键拉取最新 A 股指标并计算今日温度</div>
                  <p className="m-0 text-xs leading-relaxed text-[var(--ink-2)]">
                    点击下方按钮将自动从已启用的数据源插件拉取沪深 300、国债收益率、成交热度与两融数据，写入本地高性能 DuckDB 时序引擎，并在数秒内生成今日市场温度与仓位参考。
                  </p>
                </div>
              </div>
              {error && <p className="error m-0" role="alert">{error}</p>}
              <div className="flex items-center justify-between pt-2">
                <button type="button" className="btn btn-ghost text-xs" onClick={finish}>
                  稍后再说
                </button>
                <button type="button" className="btn btn-primary" disabled={busy || syncStarted} onClick={triggerFirstSync}>
                  <Play className="h-3.5 w-3.5" />
                  {syncStarted ? '已启动同步，正在返回首页…' : busy ? '正在启动…' : '同步今日数据'}
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
