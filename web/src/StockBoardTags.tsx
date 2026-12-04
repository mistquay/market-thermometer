import { useEffect, useState } from 'react'
import { api, type StockBoards } from './api'
import { useLatest } from './hooks/useLatest'
import { splitBoardTags } from './tdxView.mjs'

// T1：个股标题附近的行业/概念标签（GET /api/stocks/{code}/boards，数据来自通达信板块同步）。
// 主行业 1 个 + 概念最多 5 个，超出显示「+N」（悬停列出全部）；纯文本、不可点击。
// 切换个股只发一次请求并取消上一个未完成请求；失败或无数据静默不显示，不阻塞看盘页。
export function StockBoardTags({ code }: { code: string }) {
  const [boards, setBoards] = useState<StockBoards | null>(null)
  const latest = useLatest()
  useEffect(() => {
    setBoards(null)
    const task = latest.start()
    api.stockBoards(code, task.signal).then(
      (r) => { if (task.current()) setBoards(r) },
      () => {},
    )
  }, [code, latest])
  if (!boards || (!boards.industry && boards.concepts.length === 0)) return null
  const tags = splitBoardTags(boards.concepts.map((c) => c.name), 5)
  return (
    <>
      {boards.industry && <span className="tag tag-muted" title={`主行业 ${boards.industry.code}（通达信）`}>{boards.industry.name}</span>}
      {tags.visible.map((name, index) => <span key={`${name}-${index}`} className="tag tag-muted">{name}</span>)}
      {tags.extraCount > 0 && <span className="tag tag-muted" title={tags.extraTitle}>{tags.extraLabel}</span>}
    </>
  )
}