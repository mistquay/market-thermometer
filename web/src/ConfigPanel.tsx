import { fmtNumber } from './fmt'
import { useCallback, useEffect, useState } from 'react'
import { Archive, CheckCircle2, Database, Download, Globe, HardDriveDownload, KeyRound, PackagePlus, Save, Sparkles, Trash2, Wifi } from 'lucide-react'
import { api, ApiError, type AppConfig, type AppConfigResp, type AppConfigSaveResp, type EngineStats } from './api'
import { saveResultMessage, withNetworkDraft, type NetworkDraft } from './settingsConfig'
import { useConfirm, useToast } from './ui/Feedback'

const inputCls =
  'h-8.5 rounded-lg border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-3 text-xs mono text-[var(--ink)] focus:border-[var(--accent)] focus:outline-none'

function formatBytes(n?: number) {
  if (!n || n <= 0) return '0 MB'
  if (n >= 1024 * 1024 * 1024) return `${fmtNumber(n / (1024 * 1024 * 1024),2)} GB`
  if (n >= 1024 * 1024) return `${fmtNumber(n / (1024 * 1024),1)} MB`
  return `${fmtNumber(n / 1024,0)} KB`
}

function networkDraft(cfg: AppConfig): NetworkDraft {
  return { httpProxy: cfg.httpProxy ?? '', listen: cfg.listen ?? '', backfillStart: cfg.backfillStart ?? '', allowedHosts: cfg.allowedHosts?.join(', ') ?? '' }
}

/**
 * P9-B3：系统配置面板。AppConfig 由 Settings 统一托管并下发（resp），本面板只编辑网络与基础字段的草稿，
 * 保存时以最新共享快照合并草稿，保存结果经 onConfigSaved 回写父级，避免跨卡片整份 PUT 互相覆盖。
 */
export type ConfigSection = 'network' | 'password' | 'storage'

export function ConfigPanel({ resp, onConfigSaved, onSaved, sections }: {
  resp: AppConfigResp
  onConfigSaved: (r: AppConfigSaveResp) => void
  onSaved?: () => void
  /** V16：设置页分组后只渲染其中几块（数据与网络：network + storage；账户：password）。缺省全部渲染。 */
  sections?: ConfigSection[]
}) {
  const show = (section: ConfigSection) => !sections || sections.includes(section)
  const [draft, setDraft] = useState<NetworkDraft>(() => networkDraft(resp.config))
  const [eng, setEng] = useState<EngineStats | null>(resp.engineStats ?? null)
  const [tickBooks, setTickBooks] = useState(0)
  const [migrationBackups, setMigrationBackups] = useState<{ name: string; bytes: number }[]>([])
  const [busy, setBusy] = useState(false)
  const [govBusy, setGovBusy] = useState('')
  const [snapLabel, setSnapLabel] = useState('')
  const [testingProxy, setTestingProxy] = useState(false)
  const [proxyResult, setProxyResult] = useState<{ ok: boolean; text: string } | null>(null)
  const [error, setError] = useState('')
  const toast = useToast()
  const confirm = useConfirm()

  // 密码修改
  const [oldPw, setOldPw] = useState('')
  const [newPw, setNewPw] = useState('')
  const [confirmPw, setConfirmPw] = useState('')
  const [pwBusy, setPwBusy] = useState(false)

  // 元数据库备份：需再次输入管理员口令；默认剔除密钥，勾选「包含密钥」需二次确认
  const [backupOpen, setBackupOpen] = useState(false)
  const [backupPw, setBackupPw] = useState('')
  const [backupSecrets, setBackupSecrets] = useState(false)
  const [backupBusy, setBackupBusy] = useState(false)

  const downloadBackup = async () => {
    if (!backupPw || backupBusy) return
    if (backupSecrets) {
      const ok = await confirm({
        title: '导出包含密钥的完整备份',
        message: '该文件将包含 AI 密钥、推送渠道 Webhook / Token、代理凭据与登录会话等敏感信息，任何拿到文件的人都可以使用它们。请只保存在可信位置，确认继续？',
        confirmText: '确认导出',
        danger: true,
      })
      if (!ok) return
    }
    const password = backupPw
    setBackupPw('')
    setBackupBusy(true)
    try {
      const { blob, fileName } = await api.backupMeta(password, backupSecrets)
      const a = document.createElement('a')
      a.href = URL.createObjectURL(blob)
      a.download = fileName
      a.click()
      setTimeout(() => URL.revokeObjectURL(a.href), 1000)
      toast.success(backupSecrets ? '已导出包含密钥的完整备份' : '已导出备份（不含密钥）')
      setBackupOpen(false)
      setBackupSecrets(false)
    } catch (e) {
      toast.error(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBackupBusy(false)
    }
  }

  const load = useCallback(() => {
    api.storageState().then(
      (st) => {
        setEng(st.engineStats)
        setTickBooks(st.tickStats?.books ?? 0)
        setMigrationBackups(st.migrationBackups ?? [])
      },
      () => {},
    )
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const saveNetwork = async () => {
    const listen = draft.listen.trim()
    const host = listen.slice(0, listen.lastIndexOf(':')).toLowerCase()
    const loopback = host === 'localhost' || host === 'localhost.' || host === '[::1]' || /^127(?:\.\d{1,3}){3}$/.test(host)
    const confirmPublic = listen !== (resp.config.listen ?? resp.defaults.listen) && listen.includes(':') && !loopback
    if (confirmPublic && !(await confirm({
      title: '确认开放网络访问',
      message: `监听地址 ${listen} 将在重启后允许其他设备访问。请仅在受信任的网络中使用。`,
      confirmText: '确认保存',
      danger: true,
    }))) return
    setBusy(true)
    setError('')
    try {
      const r = await api.saveAppConfig(withNetworkDraft(resp.config, draft), confirmPublic)
      setDraft(networkDraft(r.config))
      onConfigSaved(r)
      const message = saveResultMessage(r, '网络与基础设置已保存')
      toast[message.level](message.text)
      onSaved?.()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  const testProxy = async () => {
    setTestingProxy(true)
    setProxyResult(null)
    try {
      const r = await api.testProxy(draft.httpProxy)
      if (r.ok) {
        setProxyResult({ ok: true, text: `连通正常（HTTP ${r.status} · ${r.elapsedMs}ms）` })
      } else {
        setProxyResult({ ok: false, text: `连接失败：${r.error}` })
      }
    } catch (e) {
      setProxyResult({ ok: false, text: e instanceof ApiError ? e.message : String(e) })
    } finally {
      setTestingProxy(false)
    }
  }

  const changePassword = async () => {
    setError('')
    if (newPw.trim().length < 8) return setError('新密码长度至少需要 8 位')
    if (newPw !== confirmPw) return setError('两次输入的新密码不一致')
    setPwBusy(true)
    try {
      await api.changePassword(oldPw, newPw)
      setOldPw('')
      setNewPw('')
      setConfirmPw('')
      toast.success('登录密码已更新')
      onSaved?.()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setPwBusy(false)
    }
  }

  const compactAll = async () => {
    setGovBusy('compact')
    setError('')
    try {
      const res = await api.compactStorage()
      setEng(res.engineStats)
      const savedTxt = res.report.savedBytes > 1024 * 100 ? `释放 ${formatBytes(res.report.savedBytes)}` : '空间已处于最紧凑状态'
      toast.success(`三库整理完成（${savedTxt} · ${res.report.elapsedMs}ms）`)
      onSaved?.()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setGovBusy('')
    }
  }

  const cleanupBackups = async () => {
    const names = migrationBackups.map(({ name }) => name)
    const ok = await confirm({
      title: '清理旧迁移备份',
      message: `删除以下 ${names.length} 个文件？${names.join('、')}`,
      confirmText: '删除备份',
      danger: true,
    })
    if (!ok) return
    setGovBusy('backups')
    setError('')
    try {
      const res = await api.cleanupMigrationBackups(names)
      if (res.deleted.length) toast.success(`已清理 ${res.deleted.length} 个备份，释放 ${formatBytes(res.bytes)}`)
      if (res.failed.length) setError(`无法删除 ${res.failed.join('、')}`)
      load()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setGovBusy('')
    }
  }

  const pruneTick = async (keepDays: number) => {
    const ok = await confirm({
      title: '清理高频盘口历史',
      message:
        keepDays <= 0
          ? '确认清空高频盘口专用库（tick.duckdb）中的全部历史快照吗？A 股日线与投研主库完全不受影响。'
          : `确认清理高频盘口库中 ${keepDays} 天以前的历史盘口数据吗？`,
      confirmText: '确认清理',
      danger: keepDays <= 0,
    })
    if (!ok) return
    setGovBusy('prune')
    setError('')
    try {
      const res = await api.pruneTickHistory(keepDays)
      setEng(res.engineStats)
      setTickBooks(res.tickStats?.books ?? 0)
      toast.success(`已清理 ${res.deleted.toLocaleString()} 条过期高频盘口快照`)
      onSaved?.()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setGovBusy('')
    }
  }

  const exportParquet = async () => {
    setGovBusy('export')
    setError('')
    try {
      const res = await api.exportParquetSnapshot(snapLabel.trim())
      setEng(res.engineStats)
      setSnapLabel('')
      toast.success(`已导出压缩 Parquet 快照包「${res.snapshot.name}」（${formatBytes(res.snapshot.bytes)}）`)
      onSaved?.()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setGovBusy('')
    }
  }

  const importParquet = async (name: string) => {
    const ok = await confirm({
      title: '恢复导入 Parquet 投研数据包',
      message: `确认从快照包「${name}」增量合并导入时序数据到投研主库吗？（已有相同日期记录自动跳过，不会覆盖破坏现有数据）`,
      confirmText: '开始极速导入',
    })
    if (!ok) return
    setGovBusy(`import:${name}`)
    setError('')
    try {
      const res = await api.importParquetSnapshot(name)
      setEng(res.engineStats)
      const total = Object.values(res.imported).reduce((a, b) => a + b, 0)
      toast.success(`快照导入完成，共扫描并补齐 ${total.toLocaleString()} 行历史记录`)
      onSaved?.()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setGovBusy('')
    }
  }

  const removeSnapshot = async (name: string) => {
    const ok = await confirm({
      title: '删除本地快照包',
      message: `确认删除本地快照目录「data/snapshots/${name}」吗？`,
      confirmText: '删除快照',
      danger: true,
    })
    if (!ok) return
    try {
      const res = await api.deleteSnapshot(name)
      setEng(res.engineStats)
      toast.success(`已删除快照包「${name}」`)
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    }
  }

  const snapshots = eng?.snapshots ?? []

  return (
    <div className="flex flex-col gap-4">
      {error && (
        <div className="error" role="alert">
          {error}
        </div>
      )}

      {show('network') && <>
      {/* 1. 网络代理与基础参数 */}
      <section className="panel overflow-hidden">
        <div className="panel-head border-b border-[var(--line)]">
          <Globe className="h-4 w-4 text-[var(--accent)]" />
          <strong>网络代理与服务基础设置</strong>
          <span className="muted text-xs">A 股数据源始终本机直连；代理仅用于 Telegram 推送及海外扩展插件，保存立即生效</span>
        </div>
        <div className="grid grid-cols-1 gap-4 p-5 md:grid-cols-3">
          <label className="flex flex-col gap-1.5 text-xs text-[var(--ink-2)]">
            <span className="font-medium text-[var(--ink)]">海外出站代理（可选）</span>
            <div className="flex gap-2">
              <input
                className={`${inputCls} flex-1`}
                placeholder="例如 http://127.0.0.1:7890"
                value={draft.httpProxy}
                onChange={(e) => setDraft({ ...draft, httpProxy: e.target.value })}
              />
              <button
                type="button"
                className="btn shrink-0 text-xs"
                disabled={testingProxy || !draft.httpProxy.trim()}
                onClick={testProxy}
              >
                <Wifi className="h-3.5 w-3.5" />
                {testingProxy ? '检测中…' : '测速'}
              </button>
            </div>
            {proxyResult ? (
              <small className={proxyResult.ok ? 'text-[var(--ok)]' : 'text-[var(--bad)]'}>{proxyResult.text}</small>
            ) : (
              <small className="text-[11px] text-[var(--ink-3)]">不使用海外插件或 Telegram 时留空即可</small>
            )}
          </label>

          <label className="flex flex-col gap-1.5 text-xs text-[var(--ink-2)]">
            <span className="font-medium text-[var(--ink)]">Web 访问地址与端口</span>
            <input
              className={inputCls}
              value={draft.listen}
              onChange={(e) => setDraft({ ...draft, listen: e.target.value })}
            />
            <small className="text-[11px] text-[var(--ink-3)]">默认 127.0.0.1:8080（仅本机可访问）</small>
          </label>

          <label className="flex flex-col gap-1.5 text-xs text-[var(--ink-2)]">
            <span className="font-medium text-[var(--ink)]">额外允许的主机名</span>
            <input className={inputCls} value={draft.allowedHosts} onChange={(e) => setDraft({ ...draft, allowedHosts: e.target.value })} />
            <small className="text-[11px] text-[var(--ink-3)]">填写反向代理使用的域名或 IP，多个地址用逗号分隔。</small>
          </label>

          <label className="flex flex-col gap-1.5 text-xs text-[var(--ink-2)]">
            <span className="font-medium text-[var(--ink)]">历史数据回填起点</span>
            <input
              type="date"
              className={inputCls}
              value={draft.backfillStart}
              onChange={(e) => setDraft({ ...draft, backfillStart: e.target.value })}
            />
            <small className="text-[11px] text-[var(--ink-3)]">全量回填时拉取该日期以来的历史数据</small>
          </label>
        </div>
        <div className="flex items-center justify-end border-t border-[var(--line)] bg-[var(--bg-subtle)] px-5 py-3">
          <button type="button" className="btn btn-primary" disabled={busy} onClick={saveNetwork}>
            <Save className="h-3.5 w-3.5" />
            {busy ? '保存中…' : '保存网络设置'}
          </button>
        </div>
      </section>
      </>}

      {show('password') && <>
      {/* 2. 管理员密码修改 */}
      <section className="panel overflow-hidden">
        <div className="panel-head border-b border-[var(--line)]">
          <KeyRound className="h-4 w-4 text-[var(--accent)]" />
          <strong>修改登录密码</strong>
          <span className="muted text-xs">密码经 bcrypt 加密存储在本地数据库</span>
        </div>
        <div className="flex flex-wrap items-end gap-3.5 p-5">
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>当前密码</span>
            <input type="password" className={`${inputCls} w-48`} value={oldPw} onChange={(e) => setOldPw(e.target.value)} />
          </label>
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>新密码（至少 8 位）</span>
            <input type="password" className={`${inputCls} w-48`} value={newPw} onChange={(e) => setNewPw(e.target.value)} />
          </label>
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>确认新密码</span>
            <input type="password" className={`${inputCls} w-48`} value={confirmPw} onChange={(e) => setConfirmPw(e.target.value)} />
          </label>
          <button type="button" className="btn btn-primary h-8.5" disabled={pwBusy || !newPw || !confirmPw} onClick={changePassword}>
            更新密码
          </button>
        </div>
      </section>
      </>}

      {show('storage') && <>
      {/* 3. 三库冷热物理分层与数据存储治理 */}
      <section className="panel overflow-hidden">
        <div className="panel-head flex-wrap border-b border-[var(--line)]">
          <Database className="h-4 w-4 text-[var(--accent)]" />
          <strong>三库冷热物理分层与存储治理</strong>
          <span className="tag tag-ok">
            <CheckCircle2 className="h-3 w-3" />
            SQLite 元数据 + 双 DuckDB 冷热隔离
          </span>
          <div className="ml-auto flex flex-wrap items-center gap-2">
            <button type="button" className="btn h-8 px-2.5 text-xs" aria-expanded={backupOpen} onClick={() => setBackupOpen((v) => !v)}>
              <Download className="h-3.5 w-3.5" />
              备份个人配置与笔记 (.db)
            </button>
            <button type="button" className="btn btn-primary h-8 px-3 text-xs" disabled={!!govBusy} onClick={compactAll}>
              <Sparkles className="h-3.5 w-3.5" />
              {govBusy === 'compact' ? '空间回收整理中…' : '一键空间瘦身整理'}
            </button>
          </div>
        </div>

        {backupOpen && (
          <form
            className="flex flex-wrap items-end gap-3.5 border-b border-[var(--line)] px-5 py-3 text-xs"
            onSubmit={(e) => {
              e.preventDefault()
              void downloadBackup()
            }}
          >
            <label className="flex flex-col gap-1 text-[var(--ink-2)]">
              <span>重新输入管理员口令</span>
              <input type="password" autoComplete="current-password" className={`${inputCls} w-48`} value={backupPw} disabled={backupBusy} onChange={(e) => setBackupPw(e.target.value)} />
            </label>
            <label className="flex items-center gap-1.5 text-[var(--ink-2)]">
              <input type="checkbox" checked={backupSecrets} disabled={backupBusy} onChange={(e) => setBackupSecrets(e.target.checked)} />
              包含密钥（AI Key、推送渠道、代理凭据）
            </label>
            <button type="submit" className="btn btn-primary h-8.5" disabled={backupBusy || !backupPw}>
              {backupBusy ? '生成备份中…' : '下载备份'}
            </button>
            <span className="basis-full text-[var(--ink-3)]">默认导出不含密钥，恢复后需重新填写 AI Key 与推送渠道。</span>
          </form>
        )}

        {migrationBackups.length > 0 && (
          <div className="flex flex-wrap items-center gap-3 border-b border-[var(--line)] px-5 py-3 text-xs">
            <div className="min-w-0 flex-1">
              <strong>旧迁移备份 · {formatBytes(migrationBackups.reduce((sum, item) => sum + item.bytes, 0))}</strong>
              <div className="mt-1 break-all text-[var(--ink-2)]">{migrationBackups.map(({ name }) => name).join('、')}</div>
            </div>
            <button type="button" className="btn h-8 px-2.5 text-xs" disabled={!!govBusy} onClick={cleanupBackups}>
              <Trash2 className="h-3.5 w-3.5" />
              {govBusy === 'backups' ? '清理中…' : '清理旧迁移备份'}
            </button>
          </div>
        )}

        <div className="grid grid-cols-1 gap-4 p-5 lg:grid-cols-3">
          <div className="flex flex-col justify-between rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4">
            <div>
              <div className="flex items-center justify-between">
                <strong className="text-xs font-semibold text-[var(--ink)]">{eng?.duckEngine || 'DuckDB 投研主库'}</strong>
                <span className="tag tag-cold mono">{formatBytes(eng?.duckBytes)}</span>
              </div>
              <div className="mt-1.5 break-all text-xs mono text-[var(--ink-2)]">{eng?.duckPath || 'data/market.duckdb'}</div>
              <div className="mt-1.5 text-[11px] leading-relaxed text-[var(--ink-3)]">
                专存 A 股千万级日线、历史 PE/PB/市值、宽基指标、公募基金与加密 K 线，列式高压缩、选股回测 50ms 级响应。
              </div>
            </div>
          </div>

          <div className="flex flex-col justify-between rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4">
            <div>
              <div className="flex items-center justify-between">
                <strong className="text-xs font-semibold text-[var(--ink)]">{eng?.tickEngine || 'DuckDB 高频盘口库'}</strong>
                <span className="tag tag-warn mono">{formatBytes(eng?.tickBytes)}</span>
              </div>
              <div className="mt-1.5 break-all text-xs mono text-[var(--ink-2)]">{eng?.tickPath || 'data/tick.duckdb'}</div>
              <div className="mt-1.5 text-[11px] leading-relaxed text-[var(--ink-3)]">
                物理隔离秒级订单簿与现货 Tick（当前 {tickBooks.toLocaleString()} 条盘口快照），独立写锁绝不阻塞主库选股与日线同步。
              </div>
            </div>
            <div className="mt-3 flex flex-wrap items-center gap-1.5 border-t border-[var(--line)] pt-2.5">
              <button type="button" className="btn btn-ghost h-7 px-2 text-[11px]" disabled={!!govBusy} onClick={() => pruneTick(30)}>
                清理 30 天前
              </button>
              <button type="button" className="btn btn-ghost h-7 px-2 text-[11px]" disabled={!!govBusy} onClick={() => pruneTick(7)}>
                清理 7 天前
              </button>
              <button
                type="button"
                className="btn btn-ghost h-7 px-2 text-[11px] text-[var(--bad)]"
                disabled={!!govBusy}
                onClick={() => pruneTick(0)}
              >
                清空高频库
              </button>
            </div>
          </div>

          <div className="flex flex-col justify-between rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4">
            <div>
              <div className="flex items-center justify-between">
                <strong className="text-xs font-semibold text-[var(--ink)]">{eng?.metaEngine || 'SQLite 个人资产库'}</strong>
                <span className="tag tag-muted mono">{formatBytes(eng?.metaBytes)}</span>
              </div>
              <div className="mt-1.5 break-all text-xs mono text-[var(--ink-2)]">{eng?.metaPath || resp.dbPath}</div>
              <div className="mt-1.5 text-[11px] leading-relaxed text-[var(--ink-3)]">
                仅保存系统设置、自选清单、选股预设、投资组合、模拟交割单与研究笔记，体积极小，点击右上角即可一键备份。
              </div>
            </div>
          </div>
        </div>

        {/* Parquet 快照包导出与极速迁移 */}
        <div className="border-t border-[var(--line)] bg-[var(--bg-subtle)]/40 p-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--ink)]">
                <Archive className="h-3.5 w-3.5 text-[var(--accent)]" />
                投研历史数据包快照（Parquet 极速导出 / 装机一键恢复）
              </div>
              <div className="mt-0.5 text-[11px] text-[var(--ink-2)]">
                将千万级日线与估值数据一键打包为高压缩 Parquet 快照（保存在 <code className="mono">data/snapshots/</code>），跨电脑迁移或重装恢复只需几秒钟。
              </div>
            </div>
            <div className="flex items-center gap-2">
              <input
                className={`${inputCls} w-44`}
                placeholder="快照英文备注（可选）"
                value={snapLabel}
                onChange={(e) => setSnapLabel(e.target.value.replace(/[^A-Za-z0-9._-]/g, ''))}
              />
              <button type="button" className="btn h-8.5 text-xs" disabled={!!govBusy} onClick={exportParquet}>
                <PackagePlus className="h-3.5 w-3.5" />
                {govBusy === 'export' ? '正在导出快照…' : '导出 Parquet 快照'}
              </button>
            </div>
          </div>

          {snapshots.length > 0 && (
            <div className="mt-3.5 overflow-hidden rounded-xl border border-[var(--line)] bg-[var(--panel)]">
              <table className="table static">
                <thead>
                  <tr>
                    <th>快照包名称</th>
                    <th>导出时间</th>
                    <th className="num">压缩体积</th>
                    <th>包含数据表行数</th>
                    <th className="num">操作</th>
                  </tr>
                </thead>
                <tbody>
                  {snapshots.map((sn) => (
                    <tr key={sn.name}>
                      <td className="mono font-medium text-[var(--ink)]">{sn.name}</td>
                      <td className="mono muted small">{sn.createdAt.slice(0, 19).replace('T', ' ')}</td>
                      <td className="num mono small">{formatBytes(sn.bytes)}</td>
                      <td className="muted small">
                        {Object.entries(sn.tables ?? {})
                          .map(([k, v]) => `${k}: ${v.toLocaleString()}`)
                          .join(' · ') || '—'}
                      </td>
                      <td className="num nowrap">
                        <div className="inline-flex items-center gap-1.5">
                          <button
                            type="button"
                            className="btn h-7 px-2.5 text-xs"
                            disabled={!!govBusy}
                            onClick={() => importParquet(sn.name)}
                          >
                            <HardDriveDownload className="h-3 w-3" />
                            {govBusy === `import:${sn.name}` ? '导入中…' : '恢复导入'}
                          </button>
                          <button
                            type="button"
                            className="btn btn-ghost h-7 px-2 text-xs text-[var(--bad)]"
                            disabled={!!govBusy}
                            aria-label={`删除快照 ${sn.name}`}
                            title="删除快照"
                            onClick={() => removeSnapshot(sn.name)}
                          >
                            <Trash2 className="h-3 w-3" />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </section>
      </>}
    </div>
  )
}
