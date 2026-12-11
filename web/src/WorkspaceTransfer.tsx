import { useState, type ChangeEvent } from 'react'
import { Download, Upload } from 'lucide-react'
import { api, type WorkspaceGroup, type WorkspaceImportReport } from './api'
import { useConfirm, useToast } from './ui/Feedback'
import { ErrorState } from './ui/StateViews'

const groups: { key: WorkspaceGroup; label: string }[] = [
  { key: 'strategies', label: '单标的策略' }, { key: 'rotations', label: '轮动策略' }, { key: 'params', label: '风格参数集' },
  { key: 'portfolios', label: '投资组合' }, { key: 'watchlist', label: '自选清单' }, { key: 'presets', label: '选股预设' },
  { key: 'alerts', label: '盯盘告警' }, { key: 'notes', label: '研究笔记' },
]

export default function WorkspaceTransfer({ onRestored }: { onRestored: () => void }) {
  const [file, setFile] = useState<{ name: string; data: unknown }>()
  const [selection, setSelection] = useState<WorkspaceGroup[]>([])
  const [preview, setPreview] = useState<WorkspaceImportReport>()
  const [merged, setMerged] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const toast = useToast(), confirm = useConfirm()

  const chooseFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const selected = event.target.files?.[0]
    setFile(undefined); setPreview(undefined); setMerged(false); setError('')
    if (!selected) return
    if (selected.size > 5 * 1024 * 1024) { setError('请选择不超过 5 MB 的 JSON 备份文件。'); return }
    setBusy(true)
    try {
      const data: unknown = JSON.parse(await selected.text())
      if (typeof data !== 'object' || data === null || !('schemaVersion' in data) || data.schemaVersion !== 1) {
        throw new Error('请选择版本 1 的投研工作区 JSON 备份。')
      }
      setFile({ name: selected.name, data })
      setSelection(groups.map(({ key }) => key))
    } catch (e) { setError(e instanceof SyntaxError ? '备份文件包含无效 JSON。' : e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }

  const restore = async (mode: 'preview' | 'merge') => {
    if (!file || !selection.length || busy) return
    if (mode === 'merge' && (!preview || !await confirm({ title: '合并恢复投研工作区', message: `按预览范围导入「${file.name}」，目标库已有的同一资产将跳过。`, confirmText: '确认合并' }))) return
    setError('')
    setBusy(true)
    try {
      const result = await api.importWorkspace(mode, file.data, selection, mode === 'merge' ? preview?.confirm : undefined)
      setPreview(result)
      setMerged(mode === 'merge')
      if (mode === 'merge') { toast.success('投研工作区已合并'); onRestored() }
    } catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }

  return <section className="panel overflow-hidden" aria-label="投研工作区备份">
    <div className="panel-head flex-wrap border-b border-[var(--line)]">
      <h2 className="m-0 text-base font-semibold">投研工作区备份</h2>
      <a href="/api/workspace/export" download="market-thermometer-workspace.json" className="btn ml-auto no-underline"><Download className="h-3.5 w-3.5" aria-hidden />导出投研工作区</a>
    </div>
    <div className="grid gap-3 p-4 text-sm">
      <p className="muted m-0 text-xs">JSON 备份包含可选恢复的策略、参数集、组合、自选、预设、告警及笔记。账号、系统连接配置与密钥由各工作区单独维护。</p>
      <label className="grid max-w-lg gap-1">
        <span className="inline-flex items-center gap-1.5"><Upload className="h-3.5 w-3.5" aria-hidden />选择 JSON 备份</span>
        <input type="file" accept="application/json,.json" disabled={busy} onChange={chooseFile} />
      </label>
      {file && <>
        <fieldset className="m-0 flex min-w-0 flex-wrap gap-x-4 gap-y-2 border-0 p-0 text-xs" disabled={busy}>
          <legend className="mb-2 font-medium">恢复范围</legend>
          {groups.map(({ key, label }) => <label key={key} className="flex items-center gap-1.5">
            <input type="checkbox" checked={selection.includes(key)} onChange={(e) => {
              const checked = e.target.checked
              setSelection((old) => checked ? [...old, key] : old.filter((part) => part !== key))
              setPreview(undefined)
              setMerged(false)
            }} />{label}
          </label>)}
        </fieldset>
        <div className="flex flex-wrap gap-2">
          <button type="button" className="btn" disabled={busy || !selection.length} onClick={() => void restore('preview')}>预览恢复</button>
          <button type="button" className="btn btn-primary" disabled={busy || !preview || merged} onClick={() => void restore('merge')}>合并恢复</button>
        </div>
      </>}
      {error && <ErrorState error={error} />}
      {preview && <div className="table-scroll"><table className="table static text-xs">
        <caption className="text-left text-xs">{merged ? '合并结果' : '恢复预览'}</caption>
        <thead><tr><th>资产类别</th><th className="num">{merged ? '已新增' : '将新增'}</th><th className="num">跳过</th></tr></thead>
        <tbody>{groups.map(({ key, label }) => {
          const row = preview.groups[key]
          return row && <tr key={key}><th scope="row">{label}</th><td className="num mono">{row.added}</td><td className="num mono">{row.skipped}{row.unlinked ? `（${row.unlinked} 条缺少绑定组合）` : ''}</td></tr>
        })}</tbody>
      </table></div>}
    </div>
  </section>
}
