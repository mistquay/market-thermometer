import { AIInsightCard } from './AIInsight'

// v4 P13：术语浮层里的“用当前这只举个例子”（懒加载，只有点了才拉解读卡与接口）。
// 走 P2 的解读接口 kind=term_example：事实包由服务端读这只的行情与估值，没配模型时显示规则摘要。
export default function TermExample({ subject, label }: { subject: string; label: string }) {
  const code = subject.split(':')[1] ?? ''
  return <AIInsightCard kind="term_example" subject={subject} title={`用 ${code} 举例：${label}`} className="border-t border-[var(--line)] px-3.5 py-3" />
}
