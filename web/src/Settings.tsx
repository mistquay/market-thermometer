import { useCallback, useEffect, useState } from 'react'
import { Bell, Bot, Clock, Coins, Database, FileCheck2, Newspaper, Plus, RefreshCw, Save, Send, SlidersHorizontal, Trash2, UserRound, type LucideIcon } from 'lucide-react'
import { api, ApiError, type AIConfigResp, type AppConfig, type AppConfigResp, type AppConfigSaveResp, type AuditEntry, type NotifyChannel, type NotifyKind, type NotifyState } from './api'
import { PERP_VENUES, mergeConfigSection, readPerpForm, saveResultMessage, validatePerpForm, withCryptoPerp, type PerpForm } from './settingsConfig'
import { ConfigPanel } from './ConfigPanel'
import AISettingsTab from './AISettingsTab'
import { withSavedAI } from './aiSettings'
import { defaultNewsPush, readNewsPush, withNewsPush, type NewsPushSettings } from './newsLogic'
import { useConfirm, useToast } from './ui/Feedback'
import { onTabListKeyDown } from './ui/tabKeys'
import WorkspaceTransfer from './WorkspaceTransfer'
import { setCryptoPalette, useCryptoPalette } from './marketPalette'
import { setDensity, useDensity } from './density'
import { DENSITIES, DENSITY_LABEL } from './densityMode'
import { isSettingsHash, parseSettingsTab, settingsTabHash, SETTINGS_TAB_LABEL, SETTINGS_TABS, type SettingsTab } from './settingsTab'
import { ModuleSwitches } from './ModuleSwitches'

// V16：设置页四组（方案第 5 节）。图标与一句话说明这一组管什么。
const TAB_ICON: Record<SettingsTab, LucideIcon> = { notify: Bell, data: Database, ai: Bot, account: UserRound }
const TAB_HINT: Record<SettingsTab, string> = {
  notify: '推送到机器人的信号提醒、收盘简报、突发新闻与运维告警，以及接收通知的机器人渠道。',
  data: '每日自动同步时间、新闻采集源、加密行情来源、网络代理与本地存储。',
  ai: 'AI 副驾使用的模型、密钥与连接测试。',
  account: '功能模块开关、界面偏好、登录密码、投研工作区导入导出与操作日志。',
}

type Draft = { id: number; kind: string; name: string; config: Record<string, string>; masked: Record<string, string>; enabled: boolean }

const ACTION_LABEL: Record<string, string> = {
  'pm.halt': 'PM 全局熔断',
  'pm.order': 'PM 下单',
  'pm.account.params': 'PM 账户风控',
  'params.save': '温度计参数保存',
  'sim.order': 'A 股模拟委托',
  'notify.settings': '推送与自动同步设置',
  'notify.channel': '推送机器人变更',
  'plugin.install': '安装插件',
  'plugin.uninstall': '卸载插件',
  'plugin.config': '插件配置变更',
  'plugin.source.add': '添加插件源',
  'plugin.source.remove': '移除插件源',
  'metric.route': '切换指标数据源',
  'ui.modules': '功能模块开关',
  'config.save': '网络与基础配置',
  'config.reset': '重置系统配置',
  'events.sync': '同步事件日历',
  'ai.config': 'AI 投研配置',
  'ai.test': 'AI 连接测试',
  'auth.setup': '初始化口令',
  'auth.password': '修改登录密码',
  'storage.compact': '三库空间瘦身整理',
  'storage.prune_tick': '清理高频盘口历史',
  'storage.backup_meta': '导出个人配置库备份',
  'storage.cleanup_backups': '清理旧迁移备份',
  'storage.export_parquet': '导出 Parquet 投研快照',
  'storage.import_parquet': '导入 Parquet 投研快照',
  'storage.delete_snapshot': '删除本地快照包',
  'workspace.import': '合并恢复投研工作区',
}

// T2：新闻采集源列表（与后端内置源一致）。sources=null 时按后端默认启用集合显示；
// 金十与通达信盘中异动默认不勾选。保存写入显式列表，沿用整份配置保存流程。
const NEWS_SOURCE_CHOICES: { key: string; label: string; defaultOn: boolean; desc?: string }[] = [
  { key: 'eastmoney_101', label: '东方财富 7×24（宏观）', defaultOn: true },
  { key: 'eastmoney_102', label: '东方财富 7×24（个股/板块）', defaultOn: true },
  { key: 'sina_724', label: '新浪 7×24', defaultOn: true },
  { key: 'wallstreetcn', label: '华尔街见闻', defaultOn: true },
  { key: 'ths_724', label: '同花顺', defaultOn: true },
  { key: 'eastmoney_notice', label: '东方财富公告', defaultOn: true },
  { key: 'cls_telegraph', label: '财联社电报', defaultOn: true, desc: '本地签名零 Key；每 60 秒轮询' },
  { key: 'cninfo_notice', label: '巨潮公告（沪深北）', defaultOn: false, desc: '东方财富公告的补充源，每 2 分钟轮询，默认关闭' },
  { key: 'okx_announce', label: 'OKX 公告', defaultOn: true },
  { key: 'coindesk_rss', label: 'CoinDesk', defaultOn: true },
  { key: 'cointelegraph_rss', label: 'Cointelegraph', defaultOn: true },
  { key: 'jin10', label: '金十', defaultOn: false, desc: '请求头可能失效，默认关闭；过滤 VIP 锁定条目' },
  { key: 'tdx_unusual', label: '通达信盘中异动', defaultOn: false, desc: '交易时段每分钟采集一次，重要度 1，不参与推送' },
]
const newsSourceFlags = (sources: string[] | null | undefined): Record<string, boolean> =>
  Object.fromEntries(NEWS_SOURCE_CHOICES.map((s) => [s.key, sources ? sources.includes(s.key) : s.defaultOn]))

export default function Settings() {
  const [tab, setTabState] = useState<SettingsTab>(() => parseSettingsTab(location.hash))
  // WP-5 U1：已在设置页时点击 #/settings?tab=… 链接（如 AI 抽屉、命令面板）也要切换 tab。
  // V16：旧 tab 名（?tab=system / ?tab=audit）就地改写成新分组名，地址栏与当前分组一致（replaceState，不新增历史）。
  useEffect(() => {
    const canonicalize = () => {
      if (!isSettingsHash(location.hash)) return
      const next = parseSettingsTab(location.hash)
      setTabState(next)
      const hash = settingsTabHash(location.hash, next)
      if (hash !== location.hash) history.replaceState(history.state, '', hash)
    }
    canonicalize()
    window.addEventListener('hashchange', canonicalize)
    return () => window.removeEventListener('hashchange', canonicalize)
  }, [])
  // 切换 tab 时用 replaceState 写回 ?tab=，刷新后保留当前 tab，且不新增历史记录、不触发 hashchange。
  const setTab = (next: SettingsTab) => {
    setTabState(next)
    const hash = settingsTabHash(location.hash, next)
    if (hash !== location.hash) history.replaceState(history.state, '', hash)
  }
  const [state, setState] = useState<NotifyState | null>(null)
  const [audits, setAudits] = useState<AuditEntry[]>([])
  const [auditFilter, setAuditFilter] = useState('')
  const [schedStart, setSchedStart] = useState('17:30')
  const [schedDeadline, setSchedDeadline] = useState('22:00')
  const [draft, setDraft] = useState<Draft | null>(null)
  const [tests, setTests] = useState<Record<number, { busy: boolean; error?: string; ok?: boolean }>>({})
  const [dailyBusy, setDailyBusy] = useState(false)
  // P9-B3：AppConfig 单一状态源，ConfigPanel 与本页各卡片共享；每次保存都基于最新快照合并。
  const [cfgResp, setCfgResp] = useState<AppConfigResp | null>(null)
  const [cfgError, setCfgError] = useState('')
  const [cfgLoading, setCfgLoading] = useState(true)
  const appCfg: AppConfig | null = cfgResp?.config ?? null
  const [perpForm, setPerpForm] = useState<PerpForm>(() => readPerpForm(null))
  const [perpBusy, setPerpBusy] = useState(false)
  const [newsPush, setNewsPush] = useState<NewsPushSettings>(defaultNewsPush)
  const [newsPushBusy, setNewsPushBusy] = useState(false)
  const [newsSources, setNewsSources] = useState<Record<string, boolean>>({})
  const [newsSourcesBusy, setNewsSourcesBusy] = useState(false)
  const [cryptoPrimary, setCryptoPrimary] = useState('auto')
  const [cryptoPrimaryBusy, setCryptoPrimaryBusy] = useState(false)
  const [error, setError] = useState('')
  const confirm = useConfirm()
  const toast = useToast()
  const cryptoPalette = useCryptoPalette()
  const density = useDensity()

  const load = useCallback(() => {
    api.notify().then(
      (s) => {
        setState(s)
        setSchedStart(s.scheduleStart || '17:30')
        setSchedDeadline(s.scheduleDeadline || '22:00')
      },
      (e) => setError(e.message),
    )
  }, [])
  const loadAudits = useCallback(() => {
    api.audits(auditFilter, 100).then(setAudits, () => {})
  }, [auditFilter])

  useEffect(load, [load])
  useEffect(loadAudits, [loadAudits])
  const syncDrafts = useCallback((cfg: AppConfig) => {
    setNewsPush(readNewsPush(cfg))
    setNewsSources(newsSourceFlags(cfg.news.sources))
    setCryptoPrimary(cfg.crypto.primary ?? 'auto')
    setPerpForm(readPerpForm(cfg))
  }, [])
  const loadConfig = useCallback(() => {
    setCfgLoading(true)
    setCfgError('')
    api.appConfig().then(
      (r) => { setCfgResp(r); syncDrafts(r.config) },
      (e: Error) => setCfgError(e.message || '系统配置加载失败'),
    ).finally(() => setCfgLoading(false))
  }, [syncDrafts])
  useEffect(loadConfig, [loadConfig])
  // 保存成功后把服务端规范化后的配置写回共享状态（只更新 config，其余元数据保留）。
  const applySaved = useCallback((r: AppConfigSaveResp) => {
    setCfgResp((current) => (current ? { ...current, config: r.config } : current))
  }, [])
  // P10-B1：AI Tab 经 /api/ai/config 保存后写回共享快照，防止其他卡片用旧快照整份 PUT 回滚 AI 设置。
  const applyAISaved = useCallback((r: AIConfigResp) => {
    setCfgResp((current) => (current ? { ...current, config: withSavedAI(current.config, r), aiStatus: r.status } : current))
    loadAudits()
  }, [loadAudits])
  const notifySaved = (r: AppConfigSaveResp, okText: string) => {
    applySaved(r)
    const message = saveResultMessage(r, okText)
    toast[message.level](message.text)
    loadAudits()
  }

  async function run(f: () => Promise<unknown>) {
    setError('')
    try {
      await f()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    }
  }

  if (!state) return <div className="page">{error && <div className="error" role="alert">{error}</div>}</div>

  const kindOf = (name: string) => state.kinds.find((k) => k.name === name)

  const startAdd = () => {
    const k = state.kinds[0]
    if (!k) return
    setDraft({ id: 0, kind: k.name, name: '', config: {}, masked: {}, enabled: true })
  }
  const startEdit = (c: NotifyChannel) => {
    const k = kindOf(c.kind)
    const config: Record<string, string> = {}
    for (const f of k?.fields ?? []) if (!f.secret) config[f.key] = c.config[f.key] ?? ''
    setDraft({ id: c.id, kind: c.kind, name: c.name, config, masked: c.config, enabled: c.enabled })
  }
  const save = () =>
    run(async () => {
      if (!draft) return
      await api.saveChannel(draft.id, { kind: draft.kind, name: draft.name, config: draft.config, enabled: draft.enabled })
      setDraft(null)
      toast.success('推送机器人已保存')
      load()
    })
  const remove = (c: NotifyChannel) =>
    run(async () => {
      const ok = await confirm({
        title: '删除推送机器人',
        message: `确认删除「${c.name}」吗？`,
        confirmText: '删除',
        danger: true,
      })
      if (!ok) return
      await api.deleteChannel(c.id)
      toast.success(`已删除「${c.name}」`)
      load()
    })
  const test = async (c: NotifyChannel) => {
    setTests((t) => ({ ...t, [c.id]: { busy: true } }))
    try {
      const r = await api.testChannel(c.id)
      setTests((t) => ({ ...t, [c.id]: { busy: false, ok: !r.error, error: r.error } }))
    } catch (e) {
      setTests((t) => ({ ...t, [c.id]: { busy: false, error: e instanceof Error ? e.message : String(e) } }))
    }
  }
  const toggle = (body: Parameters<typeof api.saveNotifySettings>[0]) =>
    run(async () => {
      if (body.signals) {
        const ok = await confirm({
          title: '开启择时信号推送',
          message: '开启后，每个交易日收盘自动同步完成后，若触发进入底部观察区、顶部警戒区或正式买卖信号，将自动发送到你的机器人。确定开启？',
          confirmText: '确认开启',
        })
        if (!ok) return
      }
      setState(await api.saveNotifySettings(body))
      toast.success('推送设置已更新')
      loadAudits()
    })

  const sendDailyPreview = async () => {
    setDailyBusy(true)
    setError('')
    try {
      const res = await api.sendDailyTest()
      const failed = res.results.filter((r) => r.error)
      if (failed.length === 0) {
        toast.success(`已向 ${res.results.length} 个机器人发送今日收盘简报`)
      } else {
        setError(failed.map((f) => `${f.name}：${f.error}`).join('；'))
      }
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setDailyBusy(false)
    }
  }
  const saveSchedule = () =>
    run(async () => {
      setState(await api.saveNotifySettings({ scheduleStart: schedStart, scheduleDeadline: schedDeadline }))
      toast.success('每日自动同步时间已更新')
      loadAudits()
    })
  const saveNewsPush = () =>
    run(async () => {
      if (!appCfg) return
      setNewsPushBusy(true)
      try {
        const r = await api.saveAppConfig(withNewsPush(appCfg, newsPush))
        setNewsPush(readNewsPush(r.config))
        notifySaved(r, '新闻推送设置已保存并立即生效')
      } finally {
        setNewsPushBusy(false)
      }
    })

  // T2：新闻源开关（news.sources），沿用整份配置保存流程，其他配置项原样保留。
  const saveNewsSources = () =>
    run(async () => {
      if (!appCfg) return
      setNewsSourcesBusy(true)
      try {
        const sources = NEWS_SOURCE_CHOICES.filter((s) => newsSources[s.key]).map((s) => s.key)
        const r = await api.saveAppConfig(mergeConfigSection(appCfg, { news: { ...appCfg.news, sources } }))
        setNewsSources(newsSourceFlags(r.config.news.sources))
        notifySaved(r, '新闻源设置已保存并立即生效')
      } finally {
        setNewsSourcesBusy(false)
      }
    })

  // X3：加密默认交易所（crypto.primary），沿用整份配置保存流程，其余配置项原样保留。
  const saveCryptoPrimary = () =>
    run(async () => {
      if (!appCfg) return
      setCryptoPrimaryBusy(true)
      try {
        const r = await api.saveAppConfig(mergeConfigSection(appCfg, { crypto: { ...appCfg.crypto, primary: cryptoPrimary } }))
        setCryptoPrimary(r.config.crypto.primary ?? 'auto')
        notifySaved(r, '加密默认交易所已保存并立即生效')
      } finally {
        setCryptoPrimaryBusy(false)
      }
    })

  // P9-B3：加密永续合约（crypto.perp）可视化配置，保存后由后端 ReconfigurePerp 热生效。
  const perpError = validatePerpForm(perpForm)
  const savePerp = () =>
    run(async () => {
      if (!appCfg || perpError) return
      setPerpBusy(true)
      try {
        const r = await api.saveAppConfig(withCryptoPerp(appCfg, perpForm))
        setPerpForm(readPerpForm(r.config))
        notifySaved(r, perpForm.enabled ? '永续合约已启用并立即生效' : '永续合约已关闭')
      } finally {
        setPerpBusy(false)
      }
    })

  const editingKind = draft ? kindOf(draft.kind) : undefined

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1 className="m-0">系统设置</h1>
          <p className="sub mt-1">按通知、数据与网络、AI、账户四组管理。功能模块开关在「账户」；插件安装在「系统 → 插件」，数据同步与修复在「系统 → 数据健康」。</p>
        </div>
      </div>

      {error && <div className="error" role="alert">{error}</div>}
      {cfgError && (
        <div className="error flex flex-wrap items-center gap-2" role="alert">
          <span>系统配置加载失败：{cfgError}。依赖配置的保存按钮已暂停，以免用不完整的配置覆盖服务端。</span>
          <button type="button" className="btn btn-ghost h-7 px-2.5 text-xs" disabled={cfgLoading} onClick={loadConfig}>
            <RefreshCw className={`h-3.5 w-3.5 ${cfgLoading ? 'animate-spin' : ''}`} />
            重试
          </button>
        </div>
      )}

      <div className="tabs-bar" role="tablist" aria-label="系统设置分类" onKeyDown={(e) => onTabListKeyDown(e)}>
        {SETTINGS_TABS.map((key) => {
          const Icon = TAB_ICON[key]
          return (
            <button key={key} type="button" role="tab" aria-selected={tab === key} tabIndex={tab === key ? 0 : -1} className={`tab-btn ${tab === key ? 'on' : ''}`}
              title={TAB_HINT[key]} data-ux-block="settings-group" data-group={key} onClick={() => setTab(key)}>
              <Icon className="h-4 w-4" aria-hidden />
              {SETTINGS_TAB_LABEL[key]}
            </button>
          )
        })}
      </div>
      <p className="muted m-0 -mt-1 text-xs">{TAB_HINT[tab]}</p>

      {tab === 'notify' && (
        <>
          <section className="panel overflow-hidden">
            <div className="panel-head border-b border-[var(--line)]">
              <Bell className="h-4 w-4 text-[var(--accent)]" />
              <strong>自动消息通知开关</strong>
              <span className="muted text-xs">先在下方添加机器人，再按需打开通知开关</span>
            </div>
            <div className="divide-y divide-[var(--line)]">
              <label className="flex cursor-pointer items-start justify-between gap-4 px-5 py-4 transition-colors hover:bg-[var(--bg-subtle)]">
                <div>
                  <div className="text-sm font-medium text-[var(--ink)]">盘后择时信号提醒</div>
                  <div className="mt-0.5 text-xs text-[var(--ink-2)]">
                    {state.signals
                      ? `已开启：自动推送 ${state.since || '开启后'} 新出现的底部观察区、顶部警戒区、正式买卖信号及估值档切换`
                      : '每个交易日收盘同步完成后，当市场出现重要冷热信号或估值档位变化时发送提醒'}
                  </div>
                </div>
                <input
                  type="checkbox"
                  className="mt-1 h-4 w-4 accent-[var(--accent)]"
                  checked={state.signals}
                  onChange={(e) => toggle({ signals: e.target.checked })}
                />
              </label>

              <div className="flex flex-wrap items-start justify-between gap-4 px-5 py-4 transition-colors hover:bg-[var(--bg-subtle)]">
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-medium text-[var(--ink)]">每日盘后收盘简报</span>
                    <span className="tag tag-cold">新增推荐</span>
                  </div>
                  <div className="mt-0.5 text-xs text-[var(--ink-2)]">
                    每个交易日盘后自动汇总大盘收盘涨跌、市场温度、估值水位、模型参考总仓位及自选股表现卡片
                  </div>
                </div>
                <div className="flex items-center gap-3">
                  <button
                    type="button"
                    className="btn h-7.5 px-2.5 text-xs"
                    disabled={dailyBusy || state.channels.filter((c) => c.enabled).length === 0}
                    onClick={sendDailyPreview}
                    title="立即向已启用的机器人试推一份最新收盘简报"
                  >
                    <Send className="h-3 w-3" />
                    {dailyBusy ? '发送中…' : '立即试推简报'}
                  </button>
                  <input
                    type="checkbox"
                    className="h-4 w-4 cursor-pointer accent-[var(--accent)]"
                    checked={!!state.daily}
                    onChange={(e) => toggle({ daily: e.target.checked })}
                  />
                </div>
              </div>

              <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3 px-5 py-4">
                <div className="min-w-0 flex-1">
                  <div className="text-sm font-medium text-[var(--ink)]">盘后投研简报归档与推送</div>
                  <div className="mt-0.5 text-xs text-[var(--ink-2)]">收盘巡检后保存大盘温度、估值、自选异动和策略信号，并推送到启用的机器人。</div>
                </div>
                <div className="grid gap-2 text-xs">
                  <label className="flex items-center gap-2"><input type="checkbox" checked={!!state.dailyBrief} onChange={(e) => toggle({ dailyBrief: e.target.checked })} />每日发送投研简报</label>
                  <label className="flex items-center gap-2"><input type="checkbox" checked={!!state.dailyBriefModel} disabled={!state.dailyBrief} onChange={(e) => toggle({ dailyBriefModel: e.target.checked })} />用已配置模型整理自动简报</label>
                </div>
              </div>

              <label className="flex cursor-pointer items-start justify-between gap-4 px-5 py-4 transition-colors hover:bg-[var(--bg-subtle)]">
                <div>
                  <div className="text-sm font-medium text-[var(--ink)]">每周五市场温度周报</div>
                  <div className="mt-0.5 text-xs text-[var(--ink-2)]">
                    每周五收盘后汇总一周指数涨跌、温度区间变化与估值水平
                  </div>
                </div>
                <input
                  type="checkbox"
                  className="mt-1 h-4 w-4 accent-[var(--accent)]"
                  checked={state.weekly}
                  onChange={(e) => toggle({ weekly: e.target.checked })}
                />
              </label>

              <label className="flex cursor-pointer items-start justify-between gap-4 px-5 py-4 transition-colors hover:bg-[var(--bg-subtle)]">
                <div>
                  <div className="text-sm font-medium text-[var(--ink)]">异常与中断告警</div>
                  <div className="mt-0.5 text-xs text-[var(--ink-2)]">
                    当数据同步连续失败或实时采集断流时发送通知（30 分钟内同类告警自动去重）
                  </div>
                </div>
                <input
                  type="checkbox"
                  className="mt-1 h-4 w-4 accent-[var(--accent)]"
                  checked={state.opsAlerts}
                  onChange={(e) => toggle({ opsAlerts: e.target.checked })}
                />
              </label>
            </div>
          </section>

          <section className="panel overflow-hidden">
            <div className="panel-head border-b border-[var(--line)]">
              <Bell className="h-4 w-4 text-[var(--accent)]" />
              <strong>新闻突发推送</strong>
              <span className="muted text-xs">默认关闭；只推标题、来源、时间与链接，不推正文</span>
            </div>
            <div className="grid gap-4 px-5 py-4">
              <label className="flex cursor-pointer items-start justify-between gap-4">
                <div>
                  <div className="text-sm font-medium text-[var(--ink)]">突发新闻推送到机器人</div>
                  <div className="mt-0.5 text-xs text-[var(--ink-2)]">
                    重要度达到全局阈值，或达到自选/持仓阈值且关联自选或持仓时推送；同一簇只推一次，每渠道 10 分钟最多 5 条，超出合并为一条摘要；静默时段内不推也不补推。
                  </div>
                </div>
                <input
                  type="checkbox"
                  className="mt-1 h-4 w-4 accent-[var(--accent)]"
                  checked={newsPush.enabled}
                  onChange={(e) => setNewsPush({ ...newsPush, enabled: e.target.checked })}
                />
              </label>
              <div className="flex flex-wrap items-center gap-x-6 gap-y-3 text-xs text-[var(--ink-2)]">
                <label className="flex items-center gap-2">
                  全局重要度阈值
                  <select className="input h-7" value={newsPush.minImportance} onChange={(e) => setNewsPush({ ...newsPush, minImportance: Number(e.target.value) })}>
                    <option value={1}>≥ 1</option>
                    <option value={2}>≥ 2</option>
                    <option value={3}>≥ 3</option>
                  </select>
                </label>
                <label className="flex items-center gap-2">
                  自选/持仓重要度阈值
                  <select className="input h-7" value={newsPush.watchedMinImportance} onChange={(e) => setNewsPush({ ...newsPush, watchedMinImportance: Number(e.target.value) })}>
                    <option value={1}>≥ 1</option>
                    <option value={2}>≥ 2</option>
                    <option value={3}>≥ 3</option>
                  </select>
                </label>
                <label className="flex items-center gap-2">
                  静默开始
                  <input type="time" className="input h-7" value={newsPush.quietStart} onChange={(e) => setNewsPush({ ...newsPush, quietStart: e.target.value })} />
                </label>
                <label className="flex items-center gap-2">
                  静默结束
                  <input type="time" className="input h-7" value={newsPush.quietEnd} onChange={(e) => setNewsPush({ ...newsPush, quietEnd: e.target.value })} />
                </label>
                <span className="muted">静默时间按北京时间，两项都填写才生效，留空表示不设静默时段。</span>
              </div>
              <div className="flex items-center gap-3">
                <button type="button" className="btn h-7.5 px-2.5 text-xs" disabled={newsPushBusy || !appCfg} onClick={saveNewsPush}>
                  <Save className="h-3 w-3" />
                  {newsPushBusy ? '保存中…' : '保存新闻推送设置'}
                </button>
                <span className="muted text-xs">保存后立即生效，无需重启。</span>
              </div>
            </div>
          </section>

          <section className="panel overflow-hidden">
            <div className="panel-head border-b border-[var(--line)]">
              <strong>接收通知的机器人渠道</strong>
              <span className="muted text-xs">支持钉钉、飞书、企业微信直连，Telegram 自动使用网络设置中的海外代理</span>
              {state.kinds.length > 0 ? (
                <button className="btn btn-primary" style={{ marginLeft: 'auto' }} onClick={startAdd} disabled={!!draft}>
                  <Plus className="h-3.5 w-3.5" />
                  添加机器人
                </button>
              ) : (
                <a href="#/plugins" className="btn btn-ghost text-xs no-underline" style={{ marginLeft: 'auto' }}>
                  去插件市场启用推送插件 →
                </a>
              )}
            </div>

            {state.channels.length === 0 ? (
              <div className="empty">还没有添加通知机器人，点击右上角「添加机器人」即可配置。</div>
            ) : (
              <table className="table static">
                <thead>
                  <tr>
                    <th>名称</th>
                    <th>平台</th>
                    <th>配置摘要</th>
                    <th>状态</th>
                    <th></th>
                  </tr>
                </thead>
                <tbody>
                  {state.channels.map((c) => {
                    const t = tests[c.id]
                    return (
                      <tr key={c.id}>
                        <td className="font-medium text-[var(--ink)]">{c.name}</td>
                        <td className="muted">{c.kindLabel}</td>
                        <td className="mono muted small">
                          {(kindOf(c.kind)?.fields ?? []).map((f) => (
                            <div key={f.key}>
                              {f.label}：{c.config[f.key] || '—'}
                            </div>
                          ))}
                        </td>
                        <td>
                          <span className={`tag ${c.enabled ? 'tag-ok' : 'tag-muted'}`}>{c.enabled ? '已启用' : '已停用'}</span>
                          {t && !t.busy && (t.ok ? <div className="ok-text small">测试发送成功</div> : <div className="bad-text small">{t.error}</div>)}
                        </td>
                        <td className="num nowrap">
                          <button className="btn btn-ghost" disabled={t?.busy} onClick={() => test(c)}>
                            <Send className="h-3.5 w-3.5" />
                            {t?.busy ? '发送中…' : '发测试消息'}
                          </button>
                          <button className="btn btn-ghost" disabled={!!draft} onClick={() => startEdit(c)}>
                            编辑
                          </button>
                          <button type="button" className="btn btn-ghost text-[var(--bad)]" aria-label={`删除通知渠道「${c.name}」`} title="删除通知渠道" onClick={() => remove(c)}>
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            )}

            {draft && (
              <div className="channel-form">
                <div className="form-grid">
                  <label className="field">
                    <span>通知平台</span>
                    <select value={draft.kind} disabled={draft.id !== 0} onChange={(e) => setDraft({ ...draft, kind: e.target.value, config: {}, masked: {} })}>
                      {state.kinds.map((k) => (
                        <option key={k.name} value={k.name}>
                          {k.label}
                        </option>
                      ))}
                    </select>
                  </label>
                  <label className="field">
                    <span>备注名称</span>
                    <input value={draft.name} placeholder={editingKind?.label} onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
                  </label>
                  {editingKind?.fields.map((f) => (
                    <ConfigField
                      key={f.key}
                      field={f}
                      value={draft.config[f.key] ?? ''}
                      masked={draft.masked[f.key]}
                      onChange={(v) => setDraft({ ...draft, config: { ...draft.config, [f.key]: v } })}
                    />
                  ))}
                </div>
                <div className="form-foot">
                  <label className="field-check">
                    <input type="checkbox" checked={draft.enabled} onChange={(e) => setDraft({ ...draft, enabled: e.target.checked })} />
                    启用该机器人
                  </label>
                  <span style={{ flex: 1 }} />
                  <button className="btn" onClick={() => setDraft(null)}>
                    取消
                  </button>
                  <button className="btn btn-primary" onClick={save}>
                    保存
                  </button>
                </div>
              </div>
            )}
          </section>

          {state.logs.length > 0 && (
            <section className="panel">
              <div className="panel-head">
                <strong>最近发送记录</strong>
              </div>
              <table className="table static">
                <thead>
                  <tr>
                    <th>时间</th>
                    <th>消息标题</th>
                    <th>发送结果</th>
                  </tr>
                </thead>
                <tbody>
                  {state.logs.map((l) => (
                    <tr key={l.key}>
                      <td className="mono nowrap">{new Date(l.sentAt).toLocaleString('zh-CN', { hour12: false })}</td>
                      <td>{l.title}</td>
                      <td className="muted small">{l.result}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </section>
          )}
        </>
      )}

      {tab === 'data' && <>
        <section className="panel overflow-hidden">
          <div className="panel-head border-b border-[var(--line)]">
            <Clock className="h-4 w-4 text-[var(--accent)]" />
            <strong>A 股交易日自动同步时段</strong>
            <span className="muted text-xs">每个工作日收盘后自动拉取最新行情并计算温度，若部分晚间指标未出炉会自动每 30 分钟补拉</span>
          </div>
          <div className="flex flex-wrap items-end gap-4 px-5 py-4">
            <label className="field">
              <span>首次同步时间（北京时间）</span>
              <input className="mono" value={schedStart} onChange={(e) => setSchedStart(e.target.value)} placeholder="17:30" />
            </label>
            <label className="field">
              <span>最晚重试截止时间</span>
              <input className="mono" value={schedDeadline} onChange={(e) => setSchedDeadline(e.target.value)} placeholder="22:00" />
            </label>
            <button className="btn btn-primary" onClick={saveSchedule}>
              保存时间
            </button>
          </div>
        </section>

        <section className="panel overflow-hidden">
          <div className="panel-head border-b border-[var(--line)]">
            <Newspaper className="h-4 w-4 text-[var(--accent)]" />
            <strong>新闻采集源</strong>
            <span className="muted text-xs">勾选的源参与快讯采集；保存沿用整份配置流程，其他配置项不变</span>
          </div>
          <div className="grid gap-3 px-5 py-4">
            {NEWS_SOURCE_CHOICES.map((s) => (
              <label key={s.key} className="flex cursor-pointer items-start justify-between gap-4">
                <div>
                  <div className="text-sm font-medium text-[var(--ink)]">{s.label}</div>
                  {s.desc && <div className="mt-0.5 text-xs text-[var(--ink-2)]">{s.desc}</div>}
                </div>
                <input type="checkbox" className="mt-1 h-4 w-4 accent-[var(--accent)]" checked={!!newsSources[s.key]} onChange={(e) => setNewsSources({ ...newsSources, [s.key]: e.target.checked })} />
              </label>
            ))}
            <div className="flex items-center gap-3">
              <button type="button" className="btn h-7.5 px-2.5 text-xs" disabled={newsSourcesBusy || !appCfg} onClick={saveNewsSources}>
                <Save className="h-3 w-3" />
                {newsSourcesBusy ? '保存中…' : '保存新闻源设置'}
              </button>
              <span className="muted text-xs">保存后立即生效，无需重启。</span>
            </div>
          </div>
        </section>

        <section className="panel px-4 py-3">
          <div className="flex flex-wrap items-end gap-3">
            <label className="field">
              <span>加密默认交易所</span>
              <select value={cryptoPrimary} onChange={(e) => setCryptoPrimary(e.target.value)}>
                <option value="auto">自动（按配置顺序）</option>
                <option value="okx">OKX</option>
                <option value="binance">币安</option>
              </select>
            </label>
            <button type="button" className="btn btn-primary" disabled={cryptoPrimaryBusy || !appCfg} onClick={saveCryptoPrimary}>
              {cryptoPrimaryBusy ? '保存中…' : '保存'}
            </button>
          </div>
          <p className="muted mt-2 mb-0 text-xs">决定「自动」模式与旧版实时主题的首选取价交易所；保存后热生效，无需重启。</p>
        </section>
        <section className="panel overflow-hidden" id="crypto-perp">
          <div className="panel-head border-b border-[var(--line)]">
            <Coins className="h-4 w-4 text-[var(--accent)]" />
            <strong>加密永续合约</strong>
            <span className="muted text-xs">资金费率、持仓量、基差与强平推流（只做行情分析，不下单）；保存后热生效</span>
          </div>
          <div className="flex flex-col gap-3 p-4 text-sm">
            <label className="inline-flex items-center gap-2">
              <input type="checkbox" checked={perpForm.enabled} onChange={(e) => setPerpForm({ ...perpForm, enabled: e.target.checked })} />
              启用永续合约行情与同步
            </label>
            <fieldset className="flex flex-wrap items-center gap-3 border-0 p-0" disabled={!perpForm.enabled}>
              <legend className="mb-1 text-xs text-[var(--ink-2)]">交易所（按顺序回退）</legend>
              {PERP_VENUES.map((venue) => (
                <label key={venue} className="inline-flex items-center gap-1.5">
                  <input
                    type="checkbox"
                    checked={perpForm.venues.includes(venue)}
                    onChange={(e) => setPerpForm({ ...perpForm, venues: e.target.checked ? [...perpForm.venues, venue] : perpForm.venues.filter((v) => v !== venue) })}
                  />
                  {venue === 'okx' ? 'OKX' : '币安（合约 REST 需配置加密代理）'}
                </label>
              ))}
            </fieldset>
            <label className="field">
              <span>监控品种（逗号分隔，统一写法如 BTCUSDT）</span>
              <input className="input" value={perpForm.symbolsText} disabled={!perpForm.enabled} onChange={(e) => setPerpForm({ ...perpForm, symbolsText: e.target.value })} />
            </label>
            {perpForm.enabled && perpError && <p className="bad-text m-0 text-xs" role="alert">{perpError}</p>}
            <div className="flex items-center gap-2">
              <button type="button" className="btn btn-primary" disabled={perpBusy || !appCfg || !!perpError} onClick={savePerp}>
                {perpBusy ? '保存中…' : '保存永续设置'}
              </button>
              {perpForm.enabled && <a className="btn btn-ghost text-xs no-underline" href="#/crypto">去加密行情查看永续指标</a>}
            </div>
          </div>
        </section>
        {cfgResp ? <ConfigPanel sections={['network', 'storage']} resp={cfgResp} onConfigSaved={applySaved} onSaved={loadAudits} /> : !cfgError && <div className="panel empty">加载设置中…</div>}
      </>}

      {tab === 'ai' && <AISettingsTab onSaved={applyAISaved} />}

      {tab === 'account' && <>
        <ModuleSwitches />
        <section className="panel overflow-hidden" aria-label="界面偏好">
          <div className="panel-head border-b border-[var(--line)]">
            <SlidersHorizontal className="h-4 w-4 text-[var(--accent)]" />
            <strong>界面偏好</strong>
            <span className="muted text-xs">只保存在本浏览器</span>
          </div>
          <div className="border-b border-[var(--line)] px-4 py-3">
            <div className="flex flex-wrap items-center gap-3 text-sm">
              <span id="density-label">界面密度</span>
              <div className="seg" role="radiogroup" aria-labelledby="density-label">
                {DENSITIES.map((d) => (
                  <button key={d} type="button" role="radio" aria-checked={density === d} className={density === d ? 'on' : ''} onClick={() => setDensity(d)}>
                    {DENSITY_LABEL[d]}
                  </button>
                ))}
              </div>
            </div>
            <p className="muted mt-2 mb-0 text-xs">紧凑档把表格行高从 42px 收到 32px、字号 13px，适合大屏多看几行。</p>
          </div>
          <div className="px-4 py-3">
            <label className="inline-flex items-center gap-2 text-sm">
              <input type="checkbox" checked={cryptoPalette === 'cn'} onChange={(e) => setCryptoPalette(e.target.checked ? 'cn' : 'us')} />
              加密货币也使用红涨绿跌
            </label>
          </div>
        </section>
        {cfgResp ? <ConfigPanel sections={['password']} resp={cfgResp} onConfigSaved={applySaved} onSaved={loadAudits} /> : !cfgError && <div className="panel empty">加载设置中…</div>}
        <WorkspaceTransfer onRestored={loadAudits} />
        <section className="panel">
          <div className="panel-head">
            <FileCheck2 className="h-4 w-4 text-[var(--accent)]" />
            <strong>系统关键操作记录</strong>
            <select
              style={{ marginLeft: 'auto' }}
              className="h-8 rounded-lg border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 text-xs text-[var(--ink)]"
              value={auditFilter}
              onChange={(e) => setAuditFilter(e.target.value)}
            >
              <option value="">全部类型</option>
              <option value="plugin">插件与模块（plugin.* / ui.*）</option>
              <option value="config">基础设置（config.*）</option>
              <option value="auth">密码与登录（auth.*）</option>
              <option value="params">温度计参数</option>
              <option value="notify">通知设置</option>
            </select>
          </div>
          {audits.length === 0 ? (
            <div className="empty">暂无操作记录。</div>
          ) : (
            <div className="scroll-y">
              <table className="table static">
                <thead>
                  <tr>
                    <th>时间</th>
                    <th>动作</th>
                    <th>目标</th>
                    <th>变更详情</th>
                  </tr>
                </thead>
                <tbody>
                  {audits.map((a) => (
                    <tr key={a.id}>
                      <td className="mono nowrap small">{new Date(a.at).toLocaleString('zh-CN', { hour12: false })}</td>
                      <td>
                        <span className="tag tag-muted">{ACTION_LABEL[a.action] ?? a.action}</span>
                      </td>
                      <td className="mono small">{a.target || '—'}</td>
                      <td className="mono muted small">{JSON.stringify(a.detail)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </>}
    </div>
  )
}

function ConfigField({
  field,
  value,
  masked,
  onChange,
}: {
  field: NotifyKind['fields'][number]
  value: string
  masked?: string
  onChange: (v: string) => void
}) {
  const placeholder = field.secret && masked ? `已保存（${masked}），留空保持不变` : ''
  return (
    <label className={`field ${field.key === 'webhook' ? 'span-2' : ''}`}>
      <span>
        {field.label}
        {field.required && <span className="bad-text"> *</span>}
      </span>
      <input
        type={field.secret ? 'password' : 'text'}
        autoComplete="off"
        value={value}
        placeholder={placeholder}
        onChange={(e) => onChange(e.target.value)}
      />
      {field.help && !(field.secret && masked) && <small className="muted">{field.help}</small>}
    </label>
  )
}
