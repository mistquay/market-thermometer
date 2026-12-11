import { useCallback, useEffect, useState } from 'react'
import { Download, MessageSquarePlus, NotebookPen, Sparkles, Trash2 } from 'lucide-react'
import { api, type AISessionInfo } from './api'
import { PRESET_CARDS, conversationMarkdown, noteTarget } from './aiChat'
import { AIComposer, AIMessages, AINotConfiguredHint, saveAINote } from './ui/AIChatView'
import { useAIChat, type ChatMessage } from './ui/useAIChat'
import { useConfirm, useToast } from './ui/Feedback'
import { AIInsightCard } from './ui/AIInsight'

// P10-C1：全屏「AI 投研副驾」工作台（#/ai，可带 ?session=ID 打开指定会话）。

function hashSession(): number {
  const id = Number(new URLSearchParams(location.hash.split('?')[1] ?? '').get('session'))
  return Number.isInteger(id) && id > 0 ? id : 0
}

function downloadText(filename: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/markdown;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export default function AICopilot() {
  const toast = useToast()
  const confirm = useConfirm()
  const [sessions, setSessions] = useState<AISessionInfo[]>([])
  const [listError, setListError] = useState('')
  const [configured, setConfigured] = useState<boolean | null>(null)
  const refreshList = useCallback(() => {
    api.aiSessions().then((r) => { setSessions(r.items ?? []); setListError('') }, (err: Error) => setListError(err.message))
  }, [])
  const chat = useAIChat({ onSaved: refreshList })
  const { load, reset } = chat

  useEffect(() => {
    refreshList()
    api.aiConfig().then((r) => setConfigured(r.effectiveConfigured), () => setConfigured(null))
  }, [refreshList])

  useEffect(() => {
    const open = () => {
      const id = hashSession()
      if (id) void load(id)
    }
    open()
    window.addEventListener('hashchange', open)
    return () => window.removeEventListener('hashchange', open)
  }, [load])

  const current = sessions.find((s) => s.id === chat.sessionId)
  const title = current?.title ?? (chat.messages[0]?.content.slice(0, 30) || 'AI 投研对话')

  const openSession = (id: number) => {
    if (id === chat.sessionId) return
    history.replaceState(history.state, '', `#/ai?session=${id}`)
    void load(id)
  }
  const newChat = () => {
    history.replaceState(history.state, '', '#/ai')
    reset()
  }
  const remove = async (item: AISessionInfo) => {
    const ok = await confirm({ title: '删除会话', message: `确认删除「${item.title}」及其全部消息？删除后不可恢复。`, confirmText: '删除', danger: true })
    if (!ok) return
    try {
      await api.deleteAISession(item.id)
      if (item.id === chat.sessionId) newChat()
      refreshList()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }
  const saveMessage = async (message: ChatMessage, index: number) => {
    const question = chat.messages[index - 1]?.role === 'user' ? chat.messages[index - 1].content : title
    try {
      await saveAINote(`AI：${question}`, message.content, noteTarget(current?.context))
      toast.success('已存入研究笔记')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }
  const finished = chat.messages.filter((m) => !m.streaming && !m.error && !m.stopped && m.content)
  const exportMarkdown = () => downloadText(`ai-${chat.sessionId ?? 'chat'}.md`, conversationMarkdown(title, finished, new Date().toLocaleString('zh-CN')))
  const saveConversation = async () => {
    try {
      await saveAINote(`AI 对话：${title}`, conversationMarkdown(title, finished), noteTarget(current?.context))
      toast.success('整段对话已存入研究笔记')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }
  const empty = chat.messages.length === 0

  return (
    <div className="grid gap-4 lg:grid-cols-[240px_minmax(0,1fr)]">
      <aside className="panel flex max-h-[calc(100vh-9rem)] flex-col p-3">
        <button type="button" className="btn btn-primary mb-3 h-8 gap-1.5 text-xs" onClick={newChat}>
          <MessageSquarePlus className="h-3.5 w-3.5" />新建对话
        </button>
        <div className="mb-1.5 text-[11px] font-semibold tracking-wider text-[var(--ink-3)]">历史会话</div>
        {listError && <div className="text-xs text-[var(--bad)]">{listError}</div>}
        <div className="-mx-1 flex-1 overflow-y-auto">
          {sessions.length === 0 && !listError && <div className="px-1 py-2 text-xs text-[var(--ink-3)]">暂无会话</div>}
          {sessions.map((item) => (
            <div key={item.id} className={`group flex items-center gap-1 rounded-lg px-1 ${item.id === chat.sessionId ? 'bg-[var(--accent-soft)]' : 'hover:bg-[var(--panel-2)]'}`}>
              <button type="button" className="min-w-0 flex-1 truncate py-1.5 pl-1.5 text-left text-[13px] text-[var(--ink-2)]" title={item.title} onClick={() => openSession(item.id)}>
                {item.title}
              </button>
              <button type="button" className="rounded p-1 text-[var(--ink-3)] opacity-60 hover:text-[var(--bad)] group-hover:opacity-100" aria-label={`删除会话 ${item.title}`} onClick={() => void remove(item)}>
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </div>
          ))}
        </div>
      </aside>

      <section className="panel flex min-h-[calc(100vh-9rem)] min-w-0 flex-col p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2 border-b border-[var(--line)] pb-3">
          <div className="flex min-w-0 items-center gap-2">
            <Sparkles className="h-4 w-4 text-[var(--accent)]" />
            <h2 className="truncate text-[13px] font-semibold">{empty ? 'AI 投研副驾' : title}</h2>
          </div>
          {!empty && (
            <div className="flex gap-1.5">
              <button type="button" className="btn btn-ghost h-7 gap-1 px-2 text-xs" disabled={!finished.length || chat.busy} onClick={exportMarkdown}>
                <Download className="h-3.5 w-3.5" />导出 Markdown
              </button>
              <button type="button" className="btn btn-ghost h-7 gap-1 px-2 text-xs" disabled={!finished.length || chat.busy} onClick={() => void saveConversation()}>
                <NotebookPen className="h-3.5 w-3.5" />整段存入笔记
              </button>
            </div>
          )}
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto pr-1">
          {/* v4 P2 示范位置：今日市场一句话（没配模型时显示规则摘要） */}
          <div className="mb-3"><AIInsightCard kind="market_brief" subject="cn" title="今日市场一句话" className="rounded-lg border border-[var(--line)] bg-[var(--bg-subtle)] p-3" /></div>
          {(configured === false || chat.notConfigured) && <div className="mb-3"><AINotConfiguredHint message={chat.notConfigured} /></div>}
          {chat.loadError && <div className="mb-3 text-sm text-[var(--bad)]">{chat.loadError}</div>}
          {empty ? (
            <div className="py-4">
              <p className="mb-3 text-[13px] text-[var(--ink-3)]">
                副驾只通过只读工具查询本地数据（大盘温度、估值、个股档案、新闻事件、研报问答、选股、组合与模拟盘、加密衍生品、宏观、回测试算与研究笔记），不会下单或修改任何配置。
              </p>
              <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
                {PRESET_CARDS.map((card) => (
                  <button key={card.title} type="button" disabled={chat.busy || configured === false}
                    className="rounded-lg border border-[var(--line)] bg-[var(--bg-subtle)] p-3 text-left transition-colors hover:border-[var(--accent)] disabled:opacity-50"
                    onClick={() => void chat.send(card.prompt, { page: 'ai' })}>
                    <div className="text-[13px] font-medium text-[var(--ink)]">{card.title}</div>
                    <div className="mt-1 line-clamp-2 text-xs text-[var(--ink-3)]">{card.prompt}</div>
                  </button>
                ))}
              </div>
            </div>
          ) : (
            <AIMessages messages={chat.messages} onSaveNote={(m, i) => void saveMessage(m, i)} />
          )}
        </div>

        <div className="mt-3 border-t border-[var(--line)] pt-3">
          <AIComposer busy={chat.busy} disabled={configured === false} onSend={(text) => void chat.send(text, chat.sessionId ? undefined : { page: 'ai' })} onStop={chat.stop} autoFocus />
          <div className="mt-1.5 text-[11px] text-[var(--ink-3)]">AI 回答基于本地数据生成，可能有误，不构成投资建议。</div>
        </div>
      </section>
    </div>
  )
}
