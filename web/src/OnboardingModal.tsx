import { useEffect, useState } from 'react'
import { Blocks, CheckCircle2, Play, Sparkles, X } from 'lucide-react'
import { api } from './api'

const MODULE_CHOICES = [
  { key: 'backtest', label: '策略回测与验证', desc: '对比温度计、分层持仓与买入持有的历史收益和回撤' },
  { key: 'portfolio', label: '基金/ETF 组合与定投', desc: '跟踪多资产组合净值、再平衡与每月定投回报' },
  { key: 'sim', label: 'A 股模拟交易', desc: '零成本体验按温度计信号调仓与委托记录' },
  { key: 'notes', label: '投研复盘笔记', desc: '随手记录每次操作理由与复盘心得' },
  { key: 'crypto', label: '7×24 加密行情', desc: '比特币 / 以太坊实时价格与本地多周期 K 线（需安装币安/欧易插件）' },
  { key: 'predict', label: 'Polymarket 预测市场', desc: '二元事件概率、盘口深度与套利监控（需安装 Polymarket 插件）' },
  { key: 'tdxUnusual', label: '首页盘中异动卡片', desc: '今日市场显示通达信盘中异动最近 20 条（交易时段每分钟刷新）' },
  { key: 'tdxTopBoard', label: '首页涨跌排行卡片', desc: '今日市场显示通达信涨幅/跌幅/振幅/换手/量比排行（各 10 条）' },
]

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

  const saveStep1 = async () => {
    setBusy(true)
    try {
      const saved = await api.saveUIModules(draftMods)
      onModulesChange(saved)
      window.dispatchEvent(new CustomEvent('mt-modules-changed', { detail: saved }))
      setStep(2)
    } finally {
      setBusy(false)
    }
  }

  const triggerFirstSync = async () => {
    setBusy(true)
    try {
      await api.startSync(false)
      setSyncStarted(true)
      try {
        localStorage.setItem('mt-onboarded-v1', '1')
      } catch {
        // ignore
      }
      setTimeout(() => {
        onClose()
        location.hash = '#/data'
      }, 900)
    } catch {
      onClose()
      location.hash = '#/data'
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

        <div className="p-6">
          {step === 1 && (
            <div className="space-y-4">
              <div>
                <h3 className="m-0 text-sm font-semibold text-[var(--ink)]">1. 选择你想在左侧栏显示的功能模块</h3>
                <p className="mt-1 mb-0 text-xs text-[var(--ink-2)]">
                  「今日市场」和「选股与看盘」始终保留。把暂时用不到的进阶功能关掉，界面会清爽很多：
                </p>
              </div>
              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                {MODULE_CHOICES.map((m) => {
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
                        <div className="text-xs font-semibold text-[var(--ink)]">{m.label}</div>
                        <div className="mt-0.5 text-[11px] leading-snug text-[var(--ink-2)]">{m.desc}</div>
                      </div>
                    </label>
                  )
                })}
              </div>
              <div className="flex items-center justify-between pt-2">
                <button
                  type="button"
                  className="btn btn-ghost text-xs"
                  onClick={() => setDraftMods({ backtest: false, portfolio: false, sim: false, notes: false, crypto: false, predict: false })}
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
                <button type="button" className="btn btn-ghost text-xs" onClick={() => setStep(1)}>
                  ← 上一步
                </button>
                <button type="button" className="btn btn-primary" onClick={() => setStep(3)}>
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
              <div className="flex items-center justify-between pt-2">
                <button type="button" className="btn btn-ghost text-xs" onClick={finish}>
                  稍后再说
                </button>
                <button type="button" className="btn btn-primary" disabled={busy || syncStarted} onClick={triggerFirstSync}>
                  <Play className="h-3.5 w-3.5" />
                  {syncStarted ? '已启动同步，正在跳转…' : '立即开始同步数据'}
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
