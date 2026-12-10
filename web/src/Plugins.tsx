import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  ArrowUpCircle,
  Blocks,
  CheckCircle2,
  Coins,
  Database,
  Download,
  FolderGit2,
  Globe,
  LayoutGrid,
  Play,
  Plus,
  Power,
  RefreshCw,
  Search,
  SlidersHorizontal,
  Terminal,
  Trash2,
  X,
} from 'lucide-react'
import { api, ApiError, type PluginInfo, type PluginSource } from './api'
import { useConfirm, useToast } from './ui/Feedback'
import { MODULE_DEFS, withModuleDefaults } from './moduleCatalog'
import { ModulePresetPicker } from './ModulePresetPicker'

type CenterTab = 'market' | 'installed' | 'modules' | 'sources'
type TestResult = { busy: boolean; text?: string; error?: string }

const CATEGORY_FILTER = [
  { key: 'all', label: '全部插件' },
  { key: 'cn_market', label: 'A 股与基金数据源' },
  { key: 'global', label: '加密与预测市场' },
  { key: 'notify', label: '消息推送渠道' },
  { key: 'custom', label: '自定义与扩展' },
] as const

const RUNTIME_BADGE: Record<string, { text: string; cls: string }> = {
  go: { text: 'Go 原生进程', cls: 'tag-cold' },
  python: { text: 'Python 插件', cls: 'tag-warn' },
  binary: { text: '独立子进程', cls: 'tag-muted' },
}

export default function Plugins() {
  const [tab, setTab] = useState<CenterTab>('market')
  const [items, setItems] = useState<PluginInfo[]>([])
  const [sources, setSources] = useState<PluginSource[]>([])
  const [modules, setModules] = useState<Record<string, boolean>>({})
  const [cat, setCat] = useState<string>('all')
  const [q, setQ] = useState('')
  const [loading, setLoading] = useState(true)
  const [busyId, setBusyId] = useState<string>('')
  const [refreshingSrc, setRefreshingSrc] = useState(false)
  const [error, setError] = useState('')
  const [tests, setTests] = useState<Record<string, TestResult>>({})
  const [configModal, setConfigModal] = useState<PluginInfo | null>(null)
  const [installModal, setInstallModal] = useState<PluginInfo | null>(null)
  const [logModal, setLogModal] = useState<PluginInfo | null>(null)

  // 新增插件源表单
  const [srcName, setSrcName] = useState('')
  const [srcURL, setSrcURL] = useState('')
  const [srcPassword, setSrcPassword] = useState('')
  const [addingSrc, setAddingSrc] = useState(false)

  const confirm = useConfirm()
  const toast = useToast()

  const load = useCallback(() => {
    setLoading(true)
    setError('')
    api
      .pluginsCatalog()
      .then((res) => {
        setItems(res.items ?? [])
        setSources(res.sources ?? [])
        setModules(res.modules ?? {})
      })
      .catch((e: Error) => setError(e.message))
      .finally(() => setLoading(false))
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const notifyModulesChanged = (next: Record<string, boolean>) => {
    setModules(next)
    window.dispatchEvent(new CustomEvent('mt-modules-changed', { detail: next }))
  }

  const install = async (p: PluginInfo, password: string) => {
    setBusyId(p.id)
    setError('')
    try {
      await api.installPlugin(p.sourceId ?? '', p.id, password)
      toast.success(`${p.installed ? '已更新' : '已安装并启用'}插件「${p.label}」`)
      const latestMods = await api.uiModules().catch(() => modules)
      notifyModulesChanged(latestMods)
      setInstallModal(null)
      load()
    } finally {
      setBusyId('')
    }
  }

  const uninstall = async (p: PluginInfo) => {
    const ok = await confirm({
      title: '卸载插件',
      message: `确定卸载插件「${p.label}」吗？卸载将停止其独立子进程并删除插件目录（已入库的历史市场数据会安全保留，后续可随时从插件市场重新安装）。`,
      confirmText: '确认卸载',
      danger: true,
    })
    if (!ok) return
    setBusyId(p.id)
    try {
      await api.uninstallPlugin(p.kind, p.name)
      toast.success(`已卸载插件「${p.label}」`)
      load()
    } catch (e) {
      toast.error(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusyId('')
    }
  }

  const togglePluginEnabled = async (p: PluginInfo) => {
    setBusyId(p.id)
    try {
      await api.savePlugin(p.kind, p.name, { enabled: !p.enabled, config: {} })
      toast.success(`${!p.enabled ? '已启用' : '已停用'}插件「${p.label}」`)
      const latestMods = await api.uiModules().catch(() => modules)
      notifyModulesChanged(latestMods)
      load()
    } catch (e) {
      toast.error(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusyId('')
    }
  }

  const testPlugin = async (p: PluginInfo) => {
    setTests((t) => ({ ...t, [p.id]: { busy: true } }))
    try {
      const r = await api.testPlugin(p.kind, p.name)
      const text = `${r.target}：成功获取 ${r.count} 条记录，耗时 ${r.elapsedMs} ms`
      setTests((t) => ({ ...t, [p.id]: { busy: false, text: r.error ? undefined : text, error: r.error } }))
    } catch (e) {
      setTests((t) => ({ ...t, [p.id]: { busy: false, error: e instanceof Error ? e.message : String(e) } }))
    }
    load()
  }

  const toggleModule = async (key: string, nextVal: boolean) => {
    try {
      const saved = await api.saveUIModules({ ...modules, [key]: nextVal })
      notifyModulesChanged(saved)
      const def = MODULE_DEFS.find((item) => item.key === key)
      toast.success(def?.kind === 'card' ? `${nextVal ? '已在首页显示' : '已从首页隐藏'}「${def.label}」` : `${nextVal ? '已在左侧栏启用' : '已从左侧栏隐藏'}模块`)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e))
    }
  }

  // WP-21：场景预设一次性写入整套模块开关；失败时抛给预设组件在预览里显示原因。
  const applyModulePreset = async (next: Record<string, boolean>) => {
    const saved = await api.saveUIModules(next)
    notifyModulesChanged(saved)
    toast.success('已更新模块开关，侧栏与首页卡片已同步')
  }

  const addSource = async () => {
    if (!srcURL.trim() || !srcPassword) return
    const password = srcPassword
    setSrcPassword('')
    setAddingSrc(true)
    setError('')
    try {
      const s = await api.addPluginSource(srcName.trim(), srcURL.trim(), password)
      setSrcName('')
      setSrcURL('')
      toast.success(`已添加插件源「${s.name}」`)
      load()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setAddingSrc(false)
    }
  }

  const refreshSources = async (id = '') => {
    setRefreshingSrc(true)
    try {
      await api.refreshPluginSources(id)
      toast.success('插件源索引已同步最新')
      load()
    } catch (e) {
      toast.error(e instanceof ApiError ? e.message : String(e))
    } finally {
      setRefreshingSrc(false)
    }
  }

  const removeSource = async (s: PluginSource) => {
    const ok = await confirm({
      title: '移除第三方插件源',
      message: `确认移除插件源「${s.name}」？（已安装的插件不受影响）`,
      confirmText: '确认移除',
      danger: true,
    })
    if (!ok) return
    try {
      await api.removePluginSource(s.id)
      toast.success(`已移除插件源「${s.name}」`)
      load()
    } catch (e) {
      toast.error(e instanceof ApiError ? e.message : String(e))
    }
  }

  const installedCount = items.filter((x) => x.installed).length
  const updatableCount = items.filter((x) => x.installed && x.updateAvailable).length

  const filteredItems = useMemo(() => {
    const kw = q.trim().toLowerCase()
    return items.filter((p) => {
      if (tab === 'installed' && !p.installed) return false
      if (cat !== 'all') {
        const raw = p.category || ''
        let norm = raw
        if (raw === 'a_share' || raw === 'fund') norm = 'cn_market'
        else if (raw === 'crypto' || raw === 'predict') norm = 'global'
        else if (raw === 'example') norm = 'custom'
        else if (!norm) {
          norm =
            p.kind === 'notifier'
              ? 'notify'
              : p.kind === 'crypto_source' || p.kind === 'prediction_source'
                ? 'global'
                : 'cn_market'
        }
        if (norm !== cat) return false
      }
      if (kw) {
        const hay = `${p.label} ${p.name} ${p.description ?? ''} ${(p.tags ?? []).join(' ')}`.toLowerCase()
        if (!hay.includes(kw)) return false
      }
      return true
    })
  }, [items, tab, cat, q])

  return (
    <div className="page">
      {/* 顶部标题与概览统计 */}
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="m-0">插件商店与功能模块</h1>
            <span className="tag tag-ok">全插件子进程解耦架构</span>
          </div>
          <p className="sub mt-1">
            管理独立进程插件。远程源使用 HTTPS，安装包须提供 SHA256 校验和。
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button type="button" className="btn" disabled={refreshingSrc} onClick={() => refreshSources()}>
            <RefreshCw className={`h-3.5 w-3.5 ${refreshingSrc ? 'animate-spin' : ''}`} />
            {refreshingSrc ? '同步索引中…' : '刷新插件源'}
          </button>
        </div>
      </div>

      {error && (
        <div className="error" role="alert">
          {error}
        </div>
      )}

      {/* 4 大工作区 Tab */}
      <div className="tabs-bar" role="tablist">
        <button type="button" role="tab" aria-selected={tab === 'market'} className={`tab-btn ${tab === 'market' ? 'on' : ''}`} onClick={() => setTab('market')}>
          <Blocks className="h-4 w-4" />
          插件市场
          <span className="tag tag-muted">{items.length}</span>
        </button>
        <button type="button" role="tab" aria-selected={tab === 'installed'} className={`tab-btn ${tab === 'installed' ? 'on' : ''}`} onClick={() => setTab('installed')}>
          <CheckCircle2 className="h-4 w-4" />
          已安装插件
          <span className="tag tag-ok">{installedCount}</span>
          {updatableCount > 0 && <span className="tag tag-warn">{updatableCount} 可更新</span>}
        </button>
        <button type="button" role="tab" aria-selected={tab === 'modules'} className={`tab-btn ${tab === 'modules' ? 'on' : ''}`} onClick={() => setTab('modules')}>
          <LayoutGrid className="h-4 w-4" />
          侧栏功能模块开关
        </button>
        <button type="button" role="tab" aria-selected={tab === 'sources'} className={`tab-btn ${tab === 'sources' ? 'on' : ''}`} onClick={() => setTab('sources')}>
          <FolderGit2 className="h-4 w-4" />
          插件源管理
          <span className="tag tag-muted">{sources.length}</span>
        </button>
      </div>

      {/* Tab 1 & 2: 插件市场 / 已安装卡片网格 */}
      {(tab === 'market' || tab === 'installed') && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="seg flex-wrap">
              {CATEGORY_FILTER.map((c) => (
                <button key={c.key} type="button" className={cat === c.key ? 'on' : ''} onClick={() => setCat(c.key)}>
                  {c.label}
                </button>
              ))}
            </div>
            <div className="relative w-full sm:w-64">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--ink-3)]" />
              <input
                value={q}
                onChange={(e) => setQ(e.target.value)}
                placeholder="搜索插件名称或标签…"
                aria-label="搜索插件"
                className="h-8.5 w-full rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] pr-8 pl-9 text-xs text-[var(--ink)] placeholder:text-[var(--ink-3)] focus:border-[var(--accent)] focus:outline-none"
              />
              {q && (
                <button
                  type="button"
                  onClick={() => setQ('')}
                  aria-label="清空搜索"
                  className="absolute top-1/2 right-2.5 -translate-y-1/2 text-[var(--ink-3)] hover:text-[var(--ink)]"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
          </div>

          {loading ? (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
              {[1, 2, 3, 4, 5, 6].map((i) => (
                <div key={i} className="h-48 animate-pulse rounded-xl border border-[var(--line)] bg-[var(--panel)]" />
              ))}
            </div>
          ) : filteredItems.length === 0 ? (
            <div className="panel empty">没有匹配的插件。</div>
          ) : (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
              {filteredItems.map((p) => {
                const rt = RUNTIME_BADGE[p.runtime ?? 'binary'] ?? RUNTIME_BADGE.binary
                const isBusy = busyId === p.id
                const tRes = tests[p.id]

                return (
                  <article
                    key={p.id}
                    className={`panel flex flex-col justify-between p-5 transition-colors hover:border-[var(--line-strong)] ${
                      p.installed && !p.enabled ? 'opacity-70' : ''
                    }`}
                  >
                    <div className="space-y-3">
                      {/* 卡片头：图标 + 名称 + 状态徽章 */}
                      <div className="flex items-start justify-between gap-3">
                        <div className="flex items-center gap-3">
                          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] text-[var(--accent)]">
                            {p.kind === 'crypto_source' || p.kind === 'prediction_source' ? (
                              <Coins className="h-5 w-5" />
                            ) : p.kind === 'notifier' ? (
                              <Globe className="h-5 w-5" />
                            ) : (
                              <Database className="h-5 w-5" />
                            )}
                          </span>
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <strong className="truncate text-sm font-semibold text-[var(--ink)]">{p.label}</strong>
                              <span className="mono text-[11px] text-[var(--ink-3)]">v{p.version}</span>
                            </div>
                            <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-[var(--ink-3)]">
                              <span>{p.kindLabel}</span>
                              <span>·</span>
                              <span>{p.sourceName || '官方源'}</span>
                            </div>
                          </div>
                        </div>

                        {p.installed ? (
                          <span className={`tag shrink-0 ${p.enabled ? 'tag-ok' : 'tag-muted'}`}>
                            {p.enabled ? p.state || '已启用' : '已停用'}
                          </span>
                        ) : (
                          <span className="tag tag-muted shrink-0">未安装</span>
                        )}
                      </div>

                      {/* 描述 */}
                      <p className="m-0 line-clamp-2 min-h-[36px] text-xs leading-relaxed text-[var(--ink-2)]">
                        {p.description || '符合标准协议的可插拔独立子进程插件。'}
                      </p>

                      {/* 运行时与能力标签 */}
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className={`tag ${rt.cls}`}>{rt.text}</span>
                        {p.recommended && <span className="tag tag-ok">官方推荐</span>}
                        {(p.tags ?? []).slice(0, 3).map((tg) => (
                          <span key={tg} className="tag tag-muted">
                            {tg}
                          </span>
                        ))}
                      </div>

                      {/* 测试结果反馈 */}
                      {tRes && !tRes.busy && (
                        <div
                          className={`rounded-lg px-3 py-1.5 text-xs ${
                            tRes.error
                              ? 'border border-[var(--bad)]/30 bg-[var(--bad)]/10 text-[var(--bad)]'
                              : 'border border-[var(--ok)]/30 bg-[var(--ok)]/10 text-[var(--ok)]'
                          }`}
                        >
                          {tRes.error ? `连接异常：${tRes.error}` : tRes.text}
                        </div>
                      )}
                      {p.process?.lastError && (
                        <div className="rounded-lg border border-[var(--bad)]/30 bg-[var(--bad)]/10 px-3 py-1.5 text-xs text-[var(--bad)]">
                          最近错误：{p.process.lastError}
                        </div>
                      )}
                    </div>

                    {/* 底部操作栏 */}
                    <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--line)] pt-3.5">
                      {!p.installed ? (
                        <button
                          type="button"
                          className="btn btn-primary w-full justify-center"
                          disabled={isBusy}
                          onClick={() => setInstallModal(p)}
                        >
                          <Download className="h-3.5 w-3.5" />
                          {isBusy ? '正在编译安装…' : '一键安装并启用'}
                        </button>
                      ) : (
                        <>
                          <div className="flex flex-wrap items-center gap-1.5">
                            <button
                              type="button"
                              className="btn btn-ghost h-8 px-2.5 text-xs"
                              disabled={isBusy}
                              onClick={() => togglePluginEnabled(p)}
                              title={p.enabled ? '停用该插件' : '启用该插件'}
                            >
                              <Power className={`h-3.5 w-3.5 ${p.enabled ? 'text-[var(--ok)]' : 'text-[var(--ink-3)]'}`} />
                              {p.enabled ? '停用' : '启用'}
                            </button>

                            {p.testable && (
                              <button
                                type="button"
                                className="btn btn-ghost h-8 px-2.5 text-xs"
                                disabled={tRes?.busy || isBusy}
                                onClick={() => testPlugin(p)}
                              >
                                <Play className="h-3.5 w-3.5" />
                                {tRes?.busy ? '测试中…' : '测试'}
                              </button>
                            )}

                            {p.kind !== 'notifier' && (p.config ?? []).length > 0 && (
                              <button
                                type="button"
                                className="btn btn-ghost h-8 px-2.5 text-xs"
                                onClick={() => setConfigModal(p)}
                              >
                                <SlidersHorizontal className="h-3.5 w-3.5" />
                                配置
                              </button>
                            )}

                            {p.kind === 'notifier' && (
                              <a href="#/settings" className="btn btn-ghost h-8 px-2.5 text-xs no-underline">
                                配机器人
                              </a>
                            )}

                            {p.process && (
                              <button
                                type="button"
                                className="btn btn-ghost h-8 px-2 text-xs"
                                title="查看子进程状态与日志"
                                aria-label={`查看「${p.label}」子进程状态与日志`}
                                onClick={() => setLogModal(p)}
                              >
                                <Terminal className="h-3.5 w-3.5" />
                              </button>
                            )}
                          </div>

                          <div className="flex items-center gap-1">
                            {p.updateAvailable && (
                              <button
                                type="button"
                                className="btn btn-primary h-8 px-2.5 text-xs"
                                disabled={isBusy}
                                onClick={() => setInstallModal(p)}
                              >
                                <ArrowUpCircle className="h-3.5 w-3.5" />
                                升级 v{p.latestVersion}
                              </button>
                            )}
                            {p.uninstallable && (
                              <button
                                type="button"
                                className="btn btn-ghost h-8 px-2 text-xs text-[var(--ink-3)] hover:text-[var(--bad)]"
                                disabled={isBusy}
                                title="卸载插件"
                                aria-label={`卸载插件「${p.label}」`}
                                onClick={() => uninstall(p)}
                              >
                                <Trash2 className="h-3.5 w-3.5" />
                              </button>
                            )}
                          </div>
                        </>
                      )}
                    </div>
                  </article>
                )
              })}
            </div>
          )}
        </>
      )}

      {/* Tab 3: 侧边栏可选功能模块开关 */}
      {tab === 'modules' && (
        <section className="panel overflow-hidden">
          <div className="panel-head border-b border-[var(--line)]">
            <LayoutGrid className="h-4 w-4 text-[var(--accent)]" />
            <strong>自定义侧栏页面与首页卡片</strong>
            <span className="muted text-xs">按需精简界面：关闭不用的模块后，侧栏与二级子导航、首页卡片立即隐藏，数据不会丢失</span>
          </div>
          <ModulePresetPicker modules={modules} onApply={applyModulePreset} className="border-b border-[var(--line)] px-5 pt-4 pb-4" />
          <div className="grid grid-cols-1 gap-4 p-5 md:grid-cols-2">
            {MODULE_DEFS.map((m) => {
              const on = !!withModuleDefaults(modules)[m.key]
              return (
                <div
                  key={m.key}
                  className={`flex items-start justify-between gap-4 rounded-xl border p-4 transition-colors ${
                    on ? 'border-[var(--accent)]/60 bg-[var(--accent-soft)]/30' : 'border-[var(--line)] bg-[var(--bg-subtle)]'
                  }`}
                >
                  <div className="space-y-1">
                    <div className="flex items-center gap-2">
                      <strong className="text-sm font-semibold text-[var(--ink)]">{m.label}</strong>
                      <span className="tag tag-muted">{m.badge}</span>
                    </div>
                    <p className="m-0 text-xs leading-relaxed text-[var(--ink-2)]">{m.desc}</p>
                    {m.pluginHint && <div className="text-[11px] text-[var(--ink-3)]">{m.pluginHint}</div>}
                  </div>
                  <label className="relative inline-flex shrink-0 cursor-pointer items-center pt-1">
                    <input
                      type="checkbox"
                      className="h-4.5 w-4.5 cursor-pointer accent-[var(--accent)]"
                      checked={on}
                      onChange={(e) => toggleModule(m.key, e.target.checked)}
                    />
                  </label>
                </div>
              )
            })}
          </div>
        </section>
      )}

      {/* Tab 4: 官方与第三方插件源仓库管理 */}
      {tab === 'sources' && (
        <div className="space-y-4">
          <section className="panel overflow-hidden">
            <div className="panel-head border-b border-[var(--line)]">
              <FolderGit2 className="h-4 w-4 text-[var(--accent)]" />
              <strong>已配置的插件市场源</strong>
              <span className="muted text-xs">只要仓库根目录包含符合 Registry v1 规范的 registry.json，无论是官方还是第三方源均可直接挂载</span>
            </div>
            <div className="divide-y divide-[var(--line)]">
              {sources.map((s) => (
                <div key={s.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
                  <div className="min-w-0 space-y-1">
                    <div className="flex items-center gap-2">
                      <strong className="text-sm font-semibold text-[var(--ink)]">{s.name}</strong>
                      {s.builtin ? <span className="tag tag-ok">官方源</span> : <span className="tag tag-muted">第三方源</span>}
                    </div>
                    <div className="truncate text-xs mono text-[var(--ink-2)]">{s.url}</div>
                    {s.updatedAt && (
                      <div className="text-[11px] text-[var(--ink-3)]">
                        上次同步：{new Date(s.updatedAt).toLocaleString('zh-CN', { hour12: false })}
                      </div>
                    )}
                  </div>
                  <div className="flex items-center gap-2">
                    <button type="button" className="btn btn-ghost text-xs" disabled={refreshingSrc} onClick={() => refreshSources(s.id)}>
                      <RefreshCw className={`h-3.5 w-3.5 ${refreshingSrc ? 'animate-spin' : ''}`} />
                      同步更新
                    </button>
                    {!s.builtin && (
                      <button type="button" className="btn btn-ghost text-xs text-[var(--bad)]" onClick={() => removeSource(s)}>
                        <Trash2 className="h-3.5 w-3.5" />
                        移除
                      </button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          </section>

          <section className="panel overflow-hidden">
            <div className="panel-head border-b border-[var(--line)]">
              <Plus className="h-4 w-4 text-[var(--accent)]" />
              <strong>添加 HTTPS 插件源</strong>
            </div>
            <div className="grid grid-cols-1 gap-3.5 p-5 md:grid-cols-[200px_1fr_200px_auto] md:items-end">
              <label className="field">
                <span>源名称（可选）</span>
                <input value={srcName} onChange={(e) => setSrcName(e.target.value)} placeholder="如：社区量化插件源" />
              </label>
              <label className="field">
                <span>HTTPS Git 仓库地址或 registry.json URL</span>
                <input
                  className="mono"
                  value={srcURL}
                  onChange={(e) => setSrcURL(e.target.value)}
                  placeholder="https://github.com/your-org/mt-plugins.git"
                />
              </label>
              <label className="field">
                <span>重新输入管理员口令</span>
                <input type="password" autoComplete="current-password" value={srcPassword} onChange={(e) => setSrcPassword(e.target.value)} />
              </label>
              <button type="button" className="btn btn-primary h-9" disabled={addingSrc || !srcURL.trim() || !srcPassword} onClick={addSource}>
                <Plus className="h-3.5 w-3.5" />
                {addingSrc ? '校验拉取中…' : '添加并拉取'}
              </button>
            </div>
          </section>
        </div>
      )}

      {installModal && (
        <InstallPluginDialog
          plugin={installModal}
          busy={busyId === installModal.id}
          onClose={() => setInstallModal(null)}
          onInstall={(password) => install(installModal, password)}
        />
      )}
      {configModal && (
        <PluginConfigModal
          plugin={configModal}
          onClose={() => setConfigModal(null)}
          onSaved={() => {
            setConfigModal(null)
            load()
          }}
        />
      )}

      {/* 插件进程运行状态与日志弹窗 */}
      {logModal && logModal.process && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4 backdrop-blur-xs" onClick={() => setLogModal(null)}>
          <div className="w-full max-w-lg rounded-2xl border border-[var(--line-strong)] bg-[var(--panel)] p-5 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between border-b border-[var(--line)] pb-3">
              <strong className="text-sm font-semibold">{logModal.label} · 独立进程诊断</strong>
              <button type="button" onClick={() => setLogModal(null)} className="text-[var(--ink-3)] hover:text-[var(--ink)]">
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="mt-3 space-y-2 text-xs text-[var(--ink-2)]">
              <div>
                运行状态：
                <strong className="ml-1 text-[var(--ink)]">
                  {logModal.process.running ? `运行中 (PID ${logModal.process.pid})` : '按需唤醒待命（首次请求时自动拉起）'}
                </strong>
              </div>
              <div className="break-all">
                安装目录：<code className="mono text-[11px]">{logModal.process.dir}</code>
              </div>
              <div>
                近 10 分钟拉起次数：<span className="mono">{logModal.process.starts}</span>
              </div>
              {logModal.process.stderr.length > 0 ? (
                <pre className="log mt-2 max-h-60 overflow-auto">{logModal.process.stderr.join('\n')}</pre>
              ) : (
                <div className="rounded-lg bg-[var(--bg-subtle)] p-3 text-[var(--ink-3)]">暂无标准错误日志输出。</div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

function InstallPluginDialog({ plugin, busy, onClose, onInstall }: {
  plugin: PluginInfo
  busy: boolean
  onClose: () => void
  onInstall: (password: string) => Promise<void>
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const action = plugin.installed ? '更新' : '安装'

  useEffect(() => {
    const element = dialog.current
    element?.showModal()
    return () => element?.close()
  }, [])

  return (
    <dialog
      ref={dialog}
      aria-labelledby="plugin-install-title"
      className="m-auto w-[calc(100%-2rem)] max-w-md rounded-2xl border border-[var(--line-strong)] bg-[var(--panel)] p-5 text-[var(--ink)] shadow-2xl backdrop:bg-black/55"
      onCancel={(e) => { e.preventDefault(); if (!busy) onClose() }}
    >
      <h2 id="plugin-install-title" className="text-base font-semibold">{action}「{plugin.label}」</h2>
      <form className="mt-4 space-y-3" onSubmit={async (e) => {
        e.preventDefault()
        if (busy || !password) return
        setError('')
        const submitted = password
        setPassword('')
        try {
          await onInstall(submitted)
        } catch (e) {
          setError(e instanceof ApiError ? e.message : String(e))
        }
      }}>
        <label className="field">
          <span>重新输入管理员口令</span>
          <input type="password" autoComplete="current-password" value={password} disabled={busy} required onChange={(e) => setPassword(e.target.value)} />
        </label>
        {error && <p className="error" role="alert">{error}</p>}
        <div className="flex justify-end gap-2">
          <button type="button" className="btn" disabled={busy} onClick={onClose}>取消</button>
          <button type="submit" className="btn btn-primary" disabled={busy || !password}>{busy ? `${action}中…` : `确认${action}`}</button>
        </div>
      </form>
    </dialog>
  )
}

function PluginConfigModal({ plugin: p, onClose, onSaved }: { plugin: PluginInfo; onClose: () => void; onSaved: () => void }) {
  const [values, setValues] = useState<Record<string, string>>(() => {
    const init: Record<string, string> = {}
    for (const f of p.config ?? []) {
      if (!f.secret) init[f.key] = p.values?.[f.key] ?? ''
    }
    return init
  })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const toast = useToast()

  const submit = async () => {
    setBusy(true)
    setErr('')
    try {
      await api.savePlugin(p.kind, p.name, { enabled: p.enabled, config: values })
      toast.success(`已保存「${p.label}」配置并热重启插件进程`)
      onSaved()
    } catch (e) {
      setErr(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4 backdrop-blur-xs" onClick={onClose}>
      <div className="w-full max-w-md rounded-2xl border border-[var(--line-strong)] bg-[var(--panel)] p-5 shadow-2xl" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between border-b border-[var(--line)] pb-3">
          <strong className="text-sm font-semibold">{p.label} · 参数设置</strong>
          <button type="button" onClick={onClose} className="text-[var(--ink-3)] hover:text-[var(--ink)]">
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="mt-4 space-y-3">
          {(p.config ?? []).map((f) => (
            <label key={f.key} className="field">
              <span>
                {f.label}
                {f.required && <span className="bad-text"> *</span>}
              </span>
              <input
                type={f.secret ? 'password' : f.type === 'number' ? 'number' : 'text'}
                autoComplete="off"
                value={values[f.key] ?? ''}
                placeholder={f.secret && p.values?.[f.key] ? `已设置（${p.values[f.key]}），留空保持不变` : ''}
                onChange={(e) => setValues({ ...values, [f.key]: e.target.value })}
              />
              {f.help && <small className="muted">{f.help}</small>}
            </label>
          ))}
          {err && <div className="error">{err}</div>}
        </div>
        <div className="mt-5 flex justify-end gap-2">
          <button type="button" className="btn" onClick={onClose}>
            取消
          </button>
          <button type="button" className="btn btn-primary" disabled={busy} onClick={submit}>
            {busy ? '保存中…' : '保存并立即生效'}
          </button>
        </div>
      </div>
    </div>
  )
}
