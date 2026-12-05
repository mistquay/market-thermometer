// P9-B1：全局 SSE 单连接多路复用总线的纯逻辑（不依赖 DOM，便于 node --test）。
// 所有订阅者的主题按引用计数合并为 1 条 EventSource(/api/stream?mux=1&topics=...)；
// 服务端 mux 模式把每条事件包装为 { topic, data }，这里按 topic 精确路由给订阅者。

export const DEFAULT_DEBOUNCE_MS = 80
export const OFFLINE_AFTER_FAILURES = 3
export const BACKOFF_BASE_MS = 1000
export const BACKOFF_MAX_MS = 30000

/** 把字符串（可逗号分隔）或数组规整为去重、排序、非空的主题列表。 */
export function normalizeTopics(input) {
  const list = Array.isArray(input) ? input : typeof input === 'string' ? input.split(',') : []
  return [...new Set(list.map(topic => String(topic).trim()).filter(Boolean))].sort()
}

/** 合并后的推流地址；mux=1 让服务端为每条事件附带来源主题。 */
export function buildStreamURL(topics) {
  return `/api/stream?mux=1&topics=${encodeURIComponent(normalizeTopics(topics).join(','))}`
}

/** 第 attempt 次失败后的重连等待（指数退避，封顶 BACKOFF_MAX_MS）。 */
export function nextBackoff(attempt, base = BACKOFF_BASE_MS, max = BACKOFF_MAX_MS) {
  return Math.min(base * 2 ** Math.max(0, attempt), max)
}

/** 连续失败次数到达阈值视为离线（降级轮询），之前为重连中。 */
export function statusAfterFailure(failures) {
  return failures >= OFFLINE_AFTER_FAILURES ? 'offline' : 'reconnecting'
}

/** 解析 mux 事件；兼容无包装的旧格式（topic 为空字符串）。 */
export function parseEnvelope(raw) {
  const value = JSON.parse(raw)
  if (value && typeof value === 'object' && typeof value.topic === 'string' && 'data' in value) return { topic: value.topic, data: value.data }
  return { topic: '', data: value }
}

/**
 * createStreamHub 创建总线实例。env：
 * - createEventSource(url) => { addEventListener, close, onopen, onerror } | null（null 表示环境不支持，直接离线）
 * - setTimeout / clearTimeout
 * - isHidden() 当前标签页是否在后台
 * - debounceMs 订阅集合变化后重建连接的防抖
 */
export function createStreamHub(env) {
  const debounceMs = env.debounceMs ?? DEFAULT_DEBOUNCE_MS
  const subscribers = new Set()
  const refs = new Map() // topic -> 引用计数
  const statusListeners = new Set()
  let status = 'idle'
  let source = null
  let sourceKey = ''
  let listened = new Set()
  let rebuildTimer = null
  let retryTimer = null
  let failures = 0
  let opens = 0

  const desiredKey = () => [...refs.keys()].sort().join(',')

  const setStatus = next => {
    if (status === next) return
    status = next
    for (const listener of [...statusListeners]) listener(next)
  }

  const dispatch = (type, raw) => {
    let envelope
    try { envelope = parseEnvelope(raw) } catch { return }
    for (const sub of [...subscribers]) {
      if (!subscribers.has(sub)) continue
      if (envelope.topic && !sub.topics.has(envelope.topic)) continue
      const handler = sub.handlers[type]
      if (typeof handler !== 'function') continue
      try { handler(envelope.data, envelope.topic) } catch { /* 单个订阅者异常不影响其他订阅者 */ }
    }
  }

  const listen = type => {
    if (!source || listened.has(type)) return
    listened.add(type)
    source.addEventListener(type, message => {
      if (message?.target !== undefined && message.target !== source) return
      dispatch(type, message.data)
    })
  }

  const closeSource = () => {
    if (source) {
      source.onopen = null
      source.onerror = null
      source.close()
    }
    source = null
    listened = new Set()
  }

  const clearRetry = () => {
    if (retryTimer !== null) env.clearTimeout(retryTimer)
    retryTimer = null
  }

  const open = () => {
    clearRetry()
    closeSource()
    const key = desiredKey()
    sourceKey = key
    if (!key) { failures = 0; setStatus('idle'); return }
    const es = env.createEventSource ? env.createEventSource(buildStreamURL(key)) : null
    if (!es) { setStatus('offline'); return }
    source = es
    setStatus(failures > 0 ? statusAfterFailure(failures) : 'connecting')
    for (const sub of subscribers) for (const type of Object.keys(sub.handlers)) listen(type)
    es.onopen = () => {
      if (source !== es) return
      failures = 0
      opens += 1
      setStatus('connected')
      for (const sub of [...subscribers]) {
        if (!subscribers.has(sub)) continue
        const first = !sub.opened
        sub.opened = true
        try { sub.onReconnect?.({ first }) } catch { /* ignore */ }
      }
    }
    es.onerror = () => {
      if (source !== es) return
      // 手动关闭并按指数退避重连，不依赖 EventSource 原生重连（429/401 时原生会直接放弃或形成风暴）。
      closeSource()
      const delay = nextBackoff(failures)
      failures += 1
      setStatus(statusAfterFailure(failures))
      retryTimer = env.setTimeout(() => { retryTimer = null; open() }, delay)
    }
  }

  const scheduleRebuild = () => {
    if (rebuildTimer !== null) env.clearTimeout(rebuildTimer)
    rebuildTimer = env.setTimeout(() => {
      rebuildTimer = null
      const key = desiredKey()
      if (key === sourceKey && (source || retryTimer !== null)) return // 主题集合没变（如切页瞬间退订又订阅）
      open()
    }, debounceMs)
  }

  return {
    /**
     * 订阅一组主题。handlers 以事件名为键：(data, topic) => void。
     * onReconnect({ first }) 在每次连接（含因订阅集合变化而重建）成功后回调，供增量补拉；
     * onResume({ connected }) 在标签页切回前台时回调。返回退订函数。
     */
    subscribe({ topics, handlers = {}, onReconnect, onResume }) {
      const list = normalizeTopics(topics)
      const sub = { topics: new Set(list), handlers, onReconnect, onResume, opened: false }
      subscribers.add(sub)
      let changed = false
      for (const topic of list) {
        const count = refs.get(topic) ?? 0
        refs.set(topic, count + 1)
        if (count === 0) changed = true
      }
      for (const type of Object.keys(handlers)) listen(type)
      if (changed || (!source && retryTimer === null)) scheduleRebuild()
      else if (status === 'connected') {
        // 加入一条已在线的连接：立即视为首次连接成功。
        sub.opened = true
        try { onReconnect?.({ first: true }) } catch { /* ignore */ }
      }
      let active = true
      return () => {
        if (!active) return
        active = false
        subscribers.delete(sub)
        let removed = false
        for (const topic of list) {
          const count = (refs.get(topic) ?? 0) - 1
          if (count <= 0) { refs.delete(topic); removed = true } else refs.set(topic, count)
        }
        if (removed) scheduleRebuild()
      }
    },
    /** 标签页可见性变化：切回前台且未连接时立即重连（重置退避），并通知订阅者补拉校验。 */
    handleVisibility() {
      if (env.isHidden?.()) return
      if (status !== 'connected' && desiredKey() && retryTimer !== null) {
        failures = Math.min(failures, OFFLINE_AFTER_FAILURES - 1)
        open()
      }
      const connected = status === 'connected'
      for (const sub of [...subscribers]) {
        try { sub.onResume?.({ connected }) } catch { /* ignore */ }
      }
    },
    getStatus: () => status,
    subscribeStatus(listener) {
      statusListeners.add(listener)
      return () => { statusListeners.delete(listener) }
    },
    /** 调试/测试用：当前连接合并的主题、引用计数与累计打开次数。 */
    debug: () => ({ topics: source && sourceKey ? sourceKey.split(',') : [], refs: Object.fromEntries(refs), opens, failures, subscribers: subscribers.size, connections: source ? 1 : 0 }),
    /** 关闭连接并清空全部订阅（测试与卸载用）。 */
    reset() {
      if (rebuildTimer !== null) env.clearTimeout(rebuildTimer)
      rebuildTimer = null
      clearRetry()
      closeSource()
      sourceKey = ''
      subscribers.clear()
      refs.clear()
      failures = 0
      setStatus('idle')
    },
  }
}
