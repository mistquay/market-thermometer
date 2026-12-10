import { useEffect } from 'react'
import { NewsList, useNews } from '../../newsStore'

/**
 * V7 过渡版资讯页（#/news）：一级导航“资讯”的落点，复用顶栏快讯抽屉的列表与筛选。
 * V11 会按方案第 9 节重写为“左筛选、中列表、右详情”的完整资讯页与分级通知。
 */
export default function NewsPage() {
  const { setDrawerOpen } = useNews()
  // 停留在资讯页期间新到的快讯不累计未读（与抽屉打开时一致）。
  useEffect(() => {
    setDrawerOpen(true)
    return () => setDrawerOpen(false)
  }, [setDrawerOpen])
  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1 className="m-0">资讯</h1>
          <p className="muted m-0 mt-1 text-xs">7×24 快讯与公告，重要与突发标红；点标题展开全文，关联证券可直接跳到看盘。</p>
        </div>
      </div>
      <section className="panel p-4" aria-label="资讯列表" data-ux-block="news-panel">
        <NewsList />
      </section>
    </div>
  )
}
