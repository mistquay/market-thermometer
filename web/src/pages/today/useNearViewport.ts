import { useEffect, useState, type RefObject } from 'react'

/**
 * v4 P8：首页第三行起的区块懒加载。元素进入视口（含 margin 的提前量）后返回 true，之后一直为 true；
 * 浏览器不支持 IntersectionObserver 时直接 true。enabled=false 时先不观察（等首屏 bundle 回来再说）。
 */
export function useNearViewport(ref: RefObject<Element | null>, enabled = true, margin = '240px'): boolean {
  const [near, setNear] = useState(() => typeof IntersectionObserver === 'undefined')
  useEffect(() => {
    const el = ref.current
    if (near || !enabled || !el) return
    const io = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) {
        setNear(true)
        io.disconnect()
      }
    }, { rootMargin: margin })
    io.observe(el)
    return () => io.disconnect()
  }, [ref, enabled, margin, near])
  return near
}
