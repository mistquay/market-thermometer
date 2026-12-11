import { useEffect, useState } from 'react'
import { Blocks, CheckCircle2, Play, Sparkles } from 'lucide-react'
import { api } from './api'
import { MODULE_DEFS, minimalModules } from './moduleCatalog'
import { ModulePresetPicker } from './ModulePresetPicker'
import { Modal } from './ui/Modal'
import { ErrorState } from './ui/StateViews'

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

  // V3：首次初始化由后台自动分阶段进行（空库时极速同步必然失败），向导不再直接触发同步，只带用户去看进度；
  // 定时任务关闭（不会自动开始）时顺手开始初始化。
  const viewInitProgress = async () => {
    setBusy(true)
    setError('')
    try {
      const status = await api.initStatus()
      if (status.state === 'idle' && status.needed) await api.initAction('start')
      try {
        localStorage.setItem('mt-onboarded-v1', '1')
      } catch {
        // ignore
      }
      onClose()
      location.hash = '#/overview'
    } catch (e) {
      // 读取失败时留在第 3 步显示原因并允许重试。
      setError(`读取初始化进度失败：${errorText(e)}`)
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
    // 未完成的引导不随点遮罩消失；Esc 与右上角关闭等同「稍后再说」（记为已看过）。
    <Modal
      size="xl"
      icon={<Sparkles className="h-4 w-4" />}
      title="欢迎使用脉图投研 · 3 步极简上手"
      description={`第 ${step} / 3 步 · 随时可在「系统设置 → 账户 → 功能模块」调整`}
      closeLabel="关闭引导"
      dismissOnBackdrop={false}
      onClose={finish}
    >
      <div>
          {step === 1 && (
            <div className="space-y-4">
              <div>
                <h3 className="m-0 text-base font-semibold text-[var(--ink)]">1. 选择你想在顶部导航显示的功能模块</h3>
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
              {error && <ErrorState error={error} className="m-0" />}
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
                    后续可在「系统 → 插件」页随时安装币安、OKX、Polymarket 或添加第三方 Git 插件仓库源。
                  </p>
                </div>
              </div>
              <div className="flex items-center justify-between pt-2">
                <button type="button" className="btn btn-ghost text-xs" onClick={() => goStep(1)}>
                  ← 上一步
                </button>
                <button type="button" className="btn btn-primary" onClick={() => goStep(3)}>
                  下一步：数据初始化 →
                </button>
              </div>
            </div>
          )}

          {step === 3 && (
            <div className="space-y-4">
              <div className="flex items-start gap-3 rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4">
                <CheckCircle2 className="mt-0.5 h-5 w-5 shrink-0 text-[var(--ok)]" />
                <div className="space-y-1.5">
                  <div className="text-sm font-semibold text-[var(--ink)]">3. 数据会自动补齐，不需要手动同步</div>
                  <p className="m-0 text-xs leading-relaxed text-[var(--ink-2)]">
                    后台正在分阶段拉取数据，每完成一个阶段就解锁对应功能：核心指标（温度、估值、仓位建议，通常几分钟）→ 证券清单与名称 → 自选、持仓与核心 ETF → 全市场日线（数小时，后台进行，可暂停）→ 广度与因子快照。
                  </p>
                </div>
              </div>
              {error && <ErrorState error={error} className="m-0" />}
              <div className="flex items-center justify-between pt-2">
                <button type="button" className="btn btn-ghost text-xs" onClick={finish}>
                  稍后再说
                </button>
                <button type="button" className="btn btn-primary" disabled={busy} onClick={viewInitProgress}>
                  <Play className="h-3.5 w-3.5" />
                  {busy ? '正在打开…' : '查看初始化进度'}
                </button>
              </div>
            </div>
          )}
      </div>
    </Modal>
  )
}
