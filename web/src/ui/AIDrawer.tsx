import { useEffect, useState } from 'react'
import { Maximize2, RotateCcw, Sparkles, X } from 'lucide-react'
import { api } from '../api'
import { aiPageContext, describeAIContext, noteTarget, quickPrompts, type AIPageContext } from '../aiChat.mjs'
import { AIComposer, AIMessages, AINotConfiguredHint, saveAINote } from './AIChatView'
import { useAIChat, type ChatMessage } from './useAIChat'
import { useToast } from './Feedback'

// P10-C1：顶栏「AI 副驾」快捷抽屉（按需懒加载）。打开时感知当前页面上下文（看盘代码、模拟盘账户、加密交易对），
// 只在发送提问时建立一次 fetch 流，关闭即中止；不保持任何常驻连接。

export default function AIDrawer({ onClose }: { onClose: () => void }) {
  const toast = useToast()
  const [ctx, setCtx] = useState<AIPageContext>(() => aiPageContext(location.hash))
  const [configured, setConfigured] = useState<boolean | null>(null)
  const chat = useAIChat()

  useEffect(() => {
    const onHash = () => setCtx(aiPageContext(location.hash))
    window.addEventListener('hashchange', onHash)
    api.aiConfig().then((r) => setConfigured(r.effectiveConfigured), () => setConfigured(null))
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  const contextText = describeAIContext(ctx)
  const send = (text: string) => void chat.send(text, aiPageContext(location.hash))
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

  return (
    <div className="flex max-h-[calc(100vh-5.5rem)] min-h-0 flex-col">
      <div className="mb-2 flex shrink-0 items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <Sparkles className="h-4 w-4 text-[var(--accent)]" />
          <strong className="text-[14px]">AI 副驾</strong>
          {contextText && <span className="chip truncate text-[11px]" title="当前页面上下文会随提问一起发送">{contextText}</span>}
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {chat.messages.length > 0 && (
            <button type="button" className="btn btn-ghost h-7 px-2 text-xs" title="开始新对话" aria-label="开始新对话" onClick={chat.reset} disabled={chat.busy}>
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
        {(configured === false || chat.notConfigured) && <div className="mb-2"><AINotConfiguredHint message={chat.notConfigured} compact /></div>}
        {chat.messages.length === 0 ? (
          <div className="flex flex-col gap-1.5 py-1">
            <div className="text-xs text-[var(--ink-3)]">针对当前页面快速提问：</div>
            {quickPrompts(ctx).map((prompt) => (
              <button key={prompt} type="button" disabled={chat.busy || configured === false}
                className="rounded-lg border border-[var(--line)] bg-[var(--bg-subtle)] px-2.5 py-1.5 text-left text-[12.5px] text-[var(--ink-2)] hover:border-[var(--accent)] disabled:opacity-50"
                onClick={() => send(prompt)}>
                {prompt}
              </button>
            ))}
          </div>
        ) : (
          <AIMessages messages={chat.messages} onSaveNote={(m, i) => void saveMessage(m, i)} />
        )}
      </div>

      <div className="mt-2 shrink-0 border-t border-[var(--line)] pt-2">
        <AIComposer busy={chat.busy} disabled={configured === false} onSend={send} onStop={chat.stop} autoFocus placeholder="问问当前页面…（Enter 发送）" />
      </div>
    </div>
  )
}
