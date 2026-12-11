import { useEffect, useRef, useState } from 'react'
import { Maximize2, RotateCcw, Sparkles, X } from 'lucide-react'
import { AI_DRAWER_SESSION_KEY, aiContextLabel, aiPageContext, noteTarget, quickPrompts, type AIPageContext } from '../aiChat'
import { readStorage, removeStorage, writeStorage } from '../safeStorage'
import { AIComposer, AIMessages, AINotConfiguredHint, saveAINote } from './AIChatView'
import { useAIChat, type ChatMessage } from './useAIChat'
import { useAIConfigState } from './useAIConfig'
import { useToast } from './Feedback'

// P10-C1：顶栏「AI 副驾」快捷抽屉（按需懒加载）。打开时感知当前页面上下文（看盘代码、模拟盘账户、加密交易对），
// 只在发送提问时建立一次 fetch 流；不保持任何常驻连接。
// v4 P13：
//   - 模型配置状态返回前不显示可点的快捷提问（先是占位条），没配置时首屏写“还没配置 AI 模型”，快捷提问改成不可点的示例；
//   - 抽屉第一次打开后由外壳保持挂载：切页面、关了再开都是同一个会话（会话号存 sessionStorage，刷新页面后接着聊）；
//   - ask：⌘K“问 AI …”带来的问题，模型已配置时带当前页面上下文直接发送。

export default function AIDrawer({ onClose, open = true, ask }: { onClose: () => void; open?: boolean; ask?: { question: string; seq: number } | null }) {
  const toast = useToast()
  const [ctx, setCtx] = useState<AIPageContext>(() => aiPageContext(location.hash))
  const config = useAIConfigState(open)
  const chat = useAIChat({ onSaved: (id) => { writeStorage(AI_DRAWER_SESSION_KEY, String(id), 'session') } })
  const { load, send: sendChat, busy } = chat
  const root = useRef<HTMLDivElement>(null)
  const [pending, setPending] = useState('')

  useEffect(() => {
    const onHash = () => setCtx(aiPageContext(location.hash))
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  // 刷新页面后接着上一次的抽屉会话。
  useEffect(() => {
    const id = Number(readStorage(AI_DRAWER_SESSION_KEY, 'session'))
    if (Number.isInteger(id) && id > 0) void load(id)
  }, [load])

  // 接不上的旧会话（已在工作台删掉等）不再反复去取。
  useEffect(() => { if (chat.loadError) removeStorage(AI_DRAWER_SESSION_KEY, 'session') }, [chat.loadError])

  // 重新打开、配置确认可用时把焦点放回输入框。
  useEffect(() => {
    if (open && config !== 'loading' && config !== 'no') root.current?.querySelector<HTMLTextAreaElement>('textarea')?.focus({ preventScroll: true })
  }, [open, config])

  // ⌘K 带来的问题：配置确认后再发（读取中先等着，没配置就留在提示里）。
  const handled = useRef(0)
  useEffect(() => {
    if (!ask || ask.seq === handled.current) return
    if (config === 'loading' || busy) return
    handled.current = ask.seq
    if (config === 'no') {
      setPending(ask.question)
      return
    }
    setPending('')
    void sendChat(ask.question, aiPageContext(location.hash))
  }, [ask, config, busy, sendChat])

  const contextText = aiContextLabel(ctx)
  const send = (text: string) => void sendChat(text, aiPageContext(location.hash))
  const reset = () => {
    removeStorage(AI_DRAWER_SESSION_KEY, 'session')
    chat.reset()
  }
  const saveMessage = async (message: ChatMessage, index: number) => {
    const question = chat.messages[index - 1]?.content ?? 'AI 副驾'
    try {
      await saveAINote(`AI：${question}`, message.content, noteTarget(ctx))
      toast.success('已存入研究笔记')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }
  const fullHref = chat.sessionId ? `#/ai?session=${chat.sessionId}` : '#/ai'
  const notConfigured = config === 'no' || Boolean(chat.notConfigured)

  return (
    <div ref={root} className="flex max-h-[calc(100vh-5.5rem)] min-h-0 flex-col">
      <div className="mb-2 flex shrink-0 items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <Sparkles className="h-4 w-4 text-[var(--accent)]" />
          <strong className="text-[13px]">AI 副驾</strong>
          {contextText && <span className="chip truncate text-[11px]" title="当前页面上下文会随提问一起发送">{contextText}</span>}
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {chat.messages.length > 0 && (
            <button type="button" className="btn btn-ghost h-7 px-2 text-xs" title="开始新对话" aria-label="开始新对话" onClick={reset} disabled={chat.busy}>
              <RotateCcw className="h-3.5 w-3.5" />
            </button>
          )}
          <a href={fullHref} className="btn btn-ghost h-7 gap-1 px-2 text-xs no-underline" title="在全屏工作台继续" onClick={onClose}>
            <Maximize2 className="h-3.5 w-3.5" />全屏
          </a>
          <button type="button" className="btn btn-ghost h-7 px-2 text-xs" aria-label="关闭 AI 副驾" onClick={onClose}>
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto pr-1">
        {notConfigured && <div className="mb-2"><AINotConfiguredHint message={chat.notConfigured || '还没配置 AI 模型：在“系统设置 → AI”里填 OpenAI 兼容的接口地址、模型 id 和密钥后就能对话。各页面的规则摘要不受影响。'} compact /></div>}
        {pending && notConfigured && <p className="mb-2 text-xs text-[var(--ink-3)]">配置好以后可以再问：“{pending}”</p>}
        {chat.loadError && chat.messages.length === 0 && <p className="mb-2 text-xs text-[var(--ink-3)]">上次的对话没有接上，可以直接开始新的提问。</p>}
        {chat.messages.length === 0 ? (
          <div className="flex flex-col gap-1.5 py-1" aria-busy={config === 'loading' || undefined}>
            {config === 'loading' ? (
              <>
                <div className="text-xs text-[var(--ink-3)]">正在检查 AI 模型配置…</div>
                {[0, 1, 2].map((i) => <div key={i} className="h-8 animate-pulse rounded-lg bg-[var(--panel-2)]" aria-hidden />)}
              </>
            ) : notConfigured ? (
              <>
                <div className="text-xs text-[var(--ink-3)]">配置后可以这样问（当前页面会自动带上）：</div>
                {quickPrompts(ctx).map((prompt) => (
                  <div key={prompt} className="rounded-lg border border-dashed border-[var(--line)] px-2.5 py-1.5 text-sm text-[var(--ink-3)]">{prompt}</div>
                ))}
              </>
            ) : (
              <>
                <div className="text-xs text-[var(--ink-3)]">针对当前页面快速提问：</div>
                {quickPrompts(ctx).map((prompt) => (
                  <button key={prompt} type="button" disabled={chat.busy}
                    className="rounded-lg border border-[var(--line)] bg-[var(--bg-subtle)] px-2.5 py-1.5 text-left text-sm text-[var(--ink-2)] hover:border-[var(--accent)] disabled:opacity-50"
                    onClick={() => send(prompt)}>
                    {prompt}
                  </button>
                ))}
              </>
            )}
          </div>
        ) : (
          <AIMessages messages={chat.messages} onSaveNote={(m, i) => void saveMessage(m, i)} />
        )}
      </div>

      <div className="mt-2 shrink-0 border-t border-[var(--line)] pt-2">
        <AIComposer busy={chat.busy} disabled={config === 'no' || config === 'loading'} onSend={send} onStop={chat.stop} autoFocus
          placeholder={config === 'no' ? '配置 AI 模型后可以提问' : '问问当前页面…（Enter 发送）'} />
      </div>
    </div>
  )
}
