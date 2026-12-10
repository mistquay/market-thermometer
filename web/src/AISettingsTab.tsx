import { useCallback, useEffect, useState } from 'react'
import { Bot, Copy, PlugZap, RefreshCw, Save, Server, Trash2 } from 'lucide-react'
import { api, ApiError, type AIConfigResp, type AIProbeResult, type AIToolsResp } from './api'
import { AI_PRESETS, aiProbeBody, aiSaveBody, aiStatusText, apiKeyInputProps, applyPreset, claudeCodeCommand, hostChanged, mcpServersJSON, presetOf, readAIForm, validateAIForm, type AIForm } from './aiSettings'
import { useToast } from './ui/Feedback'
import MCPRemoteAccess from './MCPRemoteAccess'

// P10-B1：AI 投研配置 Tab。密钥只进不出：输入框永不回填掩码，已设置状态只在提示文字中展示。
export default function AISettingsTab({ onSaved }: { onSaved: (resp: AIConfigResp) => void }) {
  const [resp, setResp] = useState<AIConfigResp | null>(null)
  const [form, setForm] = useState<AIForm>(() => readAIForm(null))
  const [loadError, setLoadError] = useState('')
  const [busy, setBusy] = useState(false)
  const [testing, setTesting] = useState(false)
  const [probe, setProbe] = useState<AIProbeResult | null>(null)
  const [error, setError] = useState('')
  const toast = useToast()

  const load = useCallback(() => {
    setLoadError('')
    api.aiConfig().then(
      (r) => { setResp(r); setForm(readAIForm(r)) },
      (e: Error) => setLoadError(e.message || 'AI 配置加载失败'),
    )
  }, [])
  useEffect(load, [load])

  const set = (patch: Partial<AIForm>) => setForm((f) => ({ ...f, ...patch }))
  const formError = validateAIForm(form)
  const preset = presetOf(form)
  const savedBase = resp?.config.baseUrl ?? ''
  const needsNewKey = !!resp?.apiKeySet && hostChanged(form, savedBase) && !form.apiKey.trim() && !form.clearApiKey

  const save = async () => {
    if (formError) return
    setBusy(true)
    setError('')
    try {
      const r = await api.saveAIConfig(aiSaveBody(form))
      setResp(r)
      setForm(readAIForm(r))
      onSaved(r)
      const warnings = (r.warnings ?? []).filter(Boolean)
      if (warnings.length) toast.error(warnings.join('；'))
      else toast.success('AI 投研配置已保存并立即生效')
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  const test = async () => {
    setTesting(true)
    setProbe(null)
    setError('')
    try {
      setProbe(await api.testAI(aiProbeBody(form)))
    } catch (e) {
      setProbe({ ok: false, latencyMs: 0, model: form.model, error: e instanceof ApiError ? e.message : String(e) })
    } finally {
      setTesting(false)
    }
  }

  if (loadError) {
    return (
      <div className="error flex flex-wrap items-center gap-2" role="alert">
        <span>AI 配置加载失败：{loadError}</span>
        <button type="button" className="btn btn-ghost h-7 px-2.5 text-xs" onClick={load}>
          <RefreshCw className="h-3.5 w-3.5" />
          重试
        </button>
      </div>
    )
  }
  if (!resp) return <div className="panel empty">加载 AI 配置中…</div>

  const keyInput = apiKeyInputProps(resp, form, preset.needsKey)
  const keyHint = form.clearApiKey
    ? '保存后将清空已保存的 API Key'
    : resp.apiKeySet
      ? `已保存 API Key（${resp.apiKeyMask ?? '***'}），留空则保持不变`
      : resp.status.envApiKeySet
        ? '未在设置页保存 Key；同主机时回退使用环境变量 MT_RESEARCH_AI_API_KEY'
        : preset.needsKey ? '尚未设置 API Key' : '本地 Ollama 通常无需 API Key'

  return (
    <>
      <section className="panel overflow-hidden">
        <div className="panel-head border-b border-[var(--line)]">
          <Bot className="h-4 w-4 text-[var(--accent)]" />
          <strong>AI 投研模型（OpenAI 兼容）</strong>
          <span className="muted text-xs">{aiStatusText(resp)}</span>
        </div>
        <div className="flex flex-col gap-3 p-4 text-sm">
          <label className="inline-flex items-center gap-2">
            <input type="checkbox" checked={form.enabled} onChange={(e) => set({ enabled: e.target.checked })} />
            启用 AI 投研（盘后简报模型版、自然语言建策略、新闻打标与后续 AI 副驾共用）
          </label>
          <div className="flex flex-wrap items-center gap-2" role="group" aria-label="服务商预设">
            <span className="text-xs text-[var(--ink-2)]">服务商预设</span>
            {AI_PRESETS.map((p) => (
              <button
                key={p.id}
                type="button"
                className={`btn h-7 px-2.5 text-xs ${form.provider === p.id ? 'btn-primary' : 'btn-ghost'}`}
                aria-pressed={form.provider === p.id}
                onClick={() => setForm((f) => applyPreset(f, p.id))}
              >
                {p.label}
              </button>
            ))}
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            <label className="field">
              <span>Base URL（通常以 /v1 结尾）</span>
              <input className="input" value={form.baseUrl} placeholder="https://api.deepseek.com/v1" onChange={(e) => set({ baseUrl: e.target.value })} />
            </label>
            <label className="field">
              <span>模型名</span>
              <input className="input" value={form.model} placeholder="deepseek-chat" onChange={(e) => set({ model: e.target.value })} />
            </label>
          </div>
          <label className="field">
            <span>API Key</span>
            <div className="flex items-center gap-2">
              <input
                className="input flex-1"
                type="password"
                autoComplete="new-password"
                value={keyInput.value}
                disabled={keyInput.disabled}
                placeholder={keyInput.placeholder}
                onChange={(e) => set({ apiKey: e.target.value })}
              />
              {resp.apiKeySet && (
                <button type="button" className={`btn h-8 px-2.5 text-xs ${form.clearApiKey ? 'btn-primary' : 'btn-ghost'}`} aria-pressed={form.clearApiKey} onClick={() => set({ clearApiKey: !form.clearApiKey, apiKey: '' })}>
                  <Trash2 className="h-3.5 w-3.5" />
                  {form.clearApiKey ? '撤销清空' : '清空'}
                </button>
              )}
            </div>
          </label>
          <p className="muted m-0 text-xs">{keyHint}。密钥只保存在本机数据库，任何接口都不会回传明文。</p>
          {needsNewKey && <p className="bad-text m-0 text-xs" role="alert">已更换服务地址：已保存的 Key 不会发往新地址，请填写新 Key 或点击「清空」。</p>}
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <label className="field">
              <span>超时（秒）</span>
              <input className="input" type="number" min={1} max={600} value={form.timeoutSec} onChange={(e) => set({ timeoutSec: Number(e.target.value) })} />
            </label>
            <label className="field">
              <span>温度（0–2）</span>
              <input className="input" type="number" min={0} max={2} step={0.1} value={form.temperature} onChange={(e) => set({ temperature: Number(e.target.value) })} />
            </label>
            <label className="field">
              <span>最大工具步数</span>
              <input className="input" type="number" min={1} max={20} value={form.maxToolSteps} onChange={(e) => set({ maxToolSteps: Number(e.target.value) })} />
            </label>
            <label className="field">
              <span>每日对话次数上限</span>
              <input className="input" type="number" min={1} max={100000} value={form.dailyLimit} onChange={(e) => set({ dailyLimit: Number(e.target.value) })} />
            </label>
          </div>
          <label className="inline-flex items-center gap-2">
            <input type="checkbox" checked={form.useProxy} onChange={(e) => set({ useProxy: e.target.checked })} />
            经系统设置中的 HTTP 代理访问（未填代理时读系统代理环境变量；关闭则直连）
          </label>
          {formError && <p className="bad-text m-0 text-xs" role="alert">{formError}</p>}
          {error && <p className="bad-text m-0 text-xs" role="alert">{error}</p>}
          {probe && (
            <p className={`m-0 text-xs ${probe.ok ? 'ok-text' : 'bad-text'}`} role="status">
              {probe.ok ? `连接成功 · ${probe.latencyMs} ms · 模型 ${probe.model} · 回复：${probe.replyPreview ?? ''}` : `连接失败：${probe.error ?? '未知错误'}`}
            </p>
          )}
          <div className="flex flex-wrap items-center gap-2">
            <button type="button" className="btn btn-ghost" disabled={testing || !!formError} onClick={test}>
              <PlugZap className="h-4 w-4" />
              {testing ? '测试中…' : '测试连接'}
            </button>
            <button type="button" className="btn btn-primary" disabled={busy || !!formError || needsNewKey} onClick={save}>
              <Save className="h-4 w-4" />
              {busy ? '保存中…' : '保存并生效'}
            </button>
            <span className="muted text-xs">「测试连接」使用当前表单（无需先保存）；未填 Key 时仅在同一主机复用已保存的 Key。</span>
          </div>
        </div>
      </section>
      <section className="panel px-4 py-3">
        <label className="inline-flex items-center gap-2 text-sm">
          <input type="checkbox" checked={form.newsLlmTags} onChange={(e) => set({ newsLlmTags: e.target.checked })} />
          新闻自动打标（用模型为新入库新闻补充板块/情绪标签，需上方模型可用）
        </label>
        <p className="muted mt-2 mb-0 text-xs">与上方配置一起保存；新闻标题作为不可信数据送入模型，不会执行其中的指令。</p>
      </section>
      <MCPAccessCard />
    </>
  )
}

// P10-B3：MCP 外部客户端接入指引。工具清单与启动参数来自 GET /api/ai/tools，与 Web 副驾共用同一只读注册表。
function MCPAccessCard() {
  const [tools, setTools] = useState<AIToolsResp | null>(null)
  const [error, setError] = useState('')
  const toast = useToast()
  useEffect(() => {
    api.aiTools().then(setTools, (e: Error) => setError(e.message || '工具清单加载失败'))
  }, [])
  const copy = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text)
      toast.success(`已复制${label}`)
    } catch {
      toast.error('复制失败，请手动选择文本复制')
    }
  }
  const json = mcpServersJSON(tools)
  const command = claudeCodeCommand(tools)
  return (
    <details className="panel overflow-hidden" id="mcp-access">
      <summary className="panel-head cursor-pointer border-b border-[var(--line)]">
        <Server className="h-4 w-4 text-[var(--accent)]" />
        <strong>MCP 外部客户端接入</strong>
        <span className="muted text-xs">让 Claude Code / Antigravity / Cursor 直接调用本机只读投研工具（不需要上方的模型配置）</span>
      </summary>
      <div className="flex flex-col gap-3 p-4 text-sm">
        {error && <p className="bad-text m-0 text-xs" role="alert">{error}</p>}
        {!tools && !error && <p className="muted m-0 text-xs">加载工具清单中…</p>}
        {tools && (
          <>
            <p className="m-0 text-xs">
              当前暴露 <strong>{tools.tools.length}</strong> 个只读工具（不会下单、改配置或删数据；外部新闻/公告/问答文本以不可信分隔块返回）：
            </p>
            <ul className="m-0 grid gap-1 pl-4 text-xs md:grid-cols-2">
              {tools.tools.map((t) => (
                <li key={t.name}>
                  <code>{t.name}</code>
                  <span className="muted"> — {t.description}</span>
                </li>
              ))}
            </ul>
            <div className="flex flex-col gap-1">
              <div className="flex items-center gap-2">
                <span className="text-xs text-[var(--ink-2)]">Claude Code（终端执行）</span>
                <button type="button" className="btn btn-ghost h-7 px-2.5 text-xs" onClick={() => copy(command, ' Claude Code 命令')}>
                  <Copy className="h-3.5 w-3.5" />
                  复制
                </button>
              </div>
              <pre className="m-0 overflow-x-auto whitespace-pre-wrap break-all rounded bg-[var(--bg-subtle)] p-2 text-xs">{command}</pre>
            </div>
            <div className="flex flex-col gap-1">
              <div className="flex items-center gap-2">
                <span className="text-xs text-[var(--ink-2)]">Antigravity / Cursor / Claude Desktop（mcpServers 配置）</span>
                <button type="button" className="btn btn-ghost h-7 px-2.5 text-xs" onClick={() => copy(json, ' mcpServers 配置')}>
                  <Copy className="h-3.5 w-3.5" />
                  复制
                </button>
              </div>
              <pre className="m-0 overflow-x-auto rounded bg-[var(--bg-subtle)] p-2 text-xs">{json}</pre>
            </div>
            {tools.note && <p className="muted m-0 text-xs">{tools.note}</p>}
          </>
        )}
        <MCPRemoteAccess copy={copy} />
      </div>
    </details>
  )
}
