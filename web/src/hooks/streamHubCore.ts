// P9-B1：全局 SSE 单连接多路复用总线的纯逻辑（不依赖 DOM，便于 node --test）。
// 所有订阅者的主题按引用计数合并为 1 条 EventSource(/api/stream?mux=1&topics=...)；
// 服务端 mux 模式把每条事件包装为 { topic, data }，这里按 topic 精确路由给订阅者。

export type StreamStatus = 'idle' | 'connecting' | 'connected' | 'reconnecting' | 'offline'
export type StreamHandler = (data: unknown, topic: string) => void
export type StreamSource = {
  addEventListener(type: string, listener: (message: { data: string; target?: unknown }) => void): void
  close(): void
  onopen: ((event?: unknown) => void) | null
  onerror: ((event?: unknown) => void) | null
}
export type StreamHubEnv = {
  createEventSource: ((url: string) => StreamSource | null) | null
  setTimeout: (fn: () => void, ms: number) => unknown
  clearTimeout: (id: unknown) => void
  isHidden?: () => boolean
  debounceMs?: number
  /**
   * v4 P1：在已建立的连接内改订阅（POST /api/stream/topics）。返回 true 表示服务端已换成新主题集合；
   * false 或异常时退回断开重连。不提供（或服务端没发 hello）时总是重连。
   */
  updateTopics?: (id: string, topics: string[]) => Promise<boolean>
}
export type StreamSubscription = {
  topics: string | string[]
  handlers?: Record<string, StreamHandler>
  onReconnect?: (info: { first: boolean }) => void
  onResume?: (info: { connected: boolean }) => void
}
export type StreamHub = {
  subscribe(subscription: StreamSubscription): () => void
  handleVisibility(): void
  getStatus(): StreamStatus
  subscribeStatus(listener: (status: StreamStatus) => void): () => void
  debug(): { topics: string[]; refs: Record<string, number>; opens: number; failures: number; subscribers: number; connections: number; updates: number }
  reset(): void
}
type Subscriber = {
  topics: Set<string>
  handlers: Record<string, StreamHandler>
  onReconnect?: (info: { first: boolean }) => void
  onResume?: (info: { connected: boolean }) => void
  opened: boolean
}

export const DEFAULT_DEBOUNCE_MS: number = 80
export const OFFLINE_AFTER_FAILURES: number = 3
export const BACKOFF_BASE_MS: number = 1000
export const BACKOFF_MAX_MS: number = 30000
/** v4 P1：连上后等 hello 的最长时间；超过仍没有（旧服务端）就按旧办法重连改订阅。 */
export const HELLO_WAIT_MS: number = 1000

/** 把字符串（可逗号分隔）或数组规整为去重、排序、非空的主题列表。 */
export function normalizeTopics(input: string | string[] | null | undefined): string[] {
  const list: unknown[] = Array.isArray(input) ? input : typeof input === 'string' ? input.split(',') : []
  return [...new Set(list.map(topic => String(topic).trim()).filter(Boolean))].sort()
}

/**
 * 合并后的推流地址；mux=1 让服务端为每条事件附带来源主题。
 * V10：delta=1 让行情快照只推变化的字段（事件名 quote，每个连接第一帧带 full:true），由 quoteStore 合并。
 */
export function buildStreamURL(topics: string | string[]): string {
  return `/api/stream?mux=1&delta=1&topics=${encodeURIComponent(normalizeTopics(topics).join(','))}`
}

/** 第 attempt 次失败后的重连等待（指数退避，封顶 BACKOFF_MAX_MS）。 */
export function nextBackoff(attempt: number, base: number = BACKOFF_BASE_MS, max: number = BACKOFF_MAX_MS): number {
  return Math.min(base * 2 ** Math.max(0, attempt), max)
}

/** 连续失败次数到达阈值视为离线（降级轮询），之前为重连中。 */
export function statusAfterFailure(failures: number): StreamStatus {
  return failures >= OFFLINE_AFTER_FAILURES ? 'offline' : 'reconnecting'
}

/** 解析 mux 事件；兼容无包装的旧格式（topic 为空字符串）。 */
export function parseEnvelope(raw: string): { topic: string; data: unknown } {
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
export function createStreamHub(env: StreamHubEnv): StreamHub {
  const debounceMs = env.debounceMs ?? DEFAULT_DEBOUNCE_MS
  const subscribers = new Set<Subscriber>()
  const refs = new Map<string, number>() // topic -> 引用计数
  const statusListeners = new Set<(status: StreamStatus) => void>()
  let status: StreamStatus = 'idle'
  let source: StreamSource | null = null
  let sourceKey = ''
  let listened = new Set<string>()
  let rebuildTimer: unknown = null
  let retryTimer: unknown = null
  let failures = 0
  let opens = 0
  let connId = '' // 当前连接的 id（服务端 hello 帧给出）；为空表示只能重连改订阅
  let updating = false
  let updates = 0
  let sourceOpen = false // 当前连接已收到响应头（onopen）
  let awaitingHello = false // 已连上、还在等 hello：期间的订阅变化先不重连

  const desiredKey = () => [...refs.keys()].sort().join(',')

  const setStatus = (next: StreamStatus) => {
    if (status === next) return
    status = next
    for (const listener of [...statusListeners]) listener(next)
  }

  const dispatch = (type: string, raw: string) => {
    let envelope: { topic: string; data: unknown }
    try { envelope = parseEnvelope(raw) } catch { return }
    for (const sub of [...subscribers]) {
      if (!subscribers.has(sub)) continue
      if (envelope.topic && !sub.topics.has(envelope.topic)) continue
      const handler = sub.handlers[type]
      if (typeof handler !== 'function') continue
      try { handler(envelope.data, envelope.topic) } catch { /* 单个订阅者异常不影响其他订阅者 */ }
    }
  }

  const listen = (type: string) => {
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
    connId = ''
    sourceOpen = false
    awaitingHello = false
  }

  // v4 P1：连接内改订阅。成功后只给新加入的订阅者回调 onReconnect({ first: true })，已在线的订阅者不受影响（不必补拉）；
  // 失败（旧服务端、连接已断、主题无效）退回断开重连。进行中再有变化，完成后按最新的主题集合再改一次。
  const updateInPlace = async (key: string) => {
    const es = source
    const id = connId
    updating = true
    let ok = false
    try { ok = await env.updateTopics!(id, key.split(',')) } catch { ok = false }
    updating = false
    if (source !== es) return // 期间连接已重建
    if (!ok) { open(); return }
    updates += 1
    sourceKey = key
    for (const sub of [...subscribers]) {
      if (!subscribers.has(sub) || sub.opened) continue
      sub.opened = true
      try { sub.onReconnect?.({ first: true }) } catch { /* ignore */ }
    }
    if (desiredKey() !== sourceKey) scheduleRebuild()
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
    // 服务端在 mux 连接建立后推一次 hello（连接 id），之后可以用 updateTopics 在连接内改订阅。
    es.addEventListener('hello', message => {
      if (source !== es || (message?.target !== undefined && message.target !== es)) return
      try {
        const id = (parseEnvelope(message.data).data as { id?: unknown } | null)?.id
        if (typeof id === 'string' && id) connId = id
      } catch { /* 无效的 hello 当作不支持，照旧重连 */ }
      awaitingHello = false
      if (desiredKey() !== sourceKey) scheduleRebuild() // 建连到 hello 之间订阅变了
    })
    es.onopen = () => {
      if (source !== es) return
      failures = 0
      opens += 1
      sourceOpen = true
      setStatus('connected')
      // 连上后最多等 HELLO_WAIT_MS 的 hello；等不到（旧服务端）且订阅已变，就按旧办法重连。
      if (env.updateTopics && !connId) {
        awaitingHello = true
        env.setTimeout(() => {
          if (source !== es || !awaitingHello) return
          awaitingHello = false
          if (desiredKey() !== sourceKey) scheduleRebuild()
        }, HELLO_WAIT_MS)
      }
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
      if (updating) return // 改订阅完成后会按最新集合再检查
      const key = desiredKey()
      if (key === sourceKey && (source || retryTimer !== null)) return // 主题集合没变（如切页瞬间退订又订阅）
      if (key && source && env.updateTopics) {
        // 连接还在建立（例如 HTTP/1.1 下排队）或刚连上还没收到 hello：先不重连，连上并收到 hello 后再在连接内改。
        if (!sourceOpen || awaitingHello) return
        if (status === 'connected' && connId) { void updateInPlace(key); return }
      }
      open()
    }, debounceMs)
  }

  return {
    /**
     * 订阅一组主题。handlers 以事件名为键：(data, topic) => void。
     * onReconnect({ first }) 在每次连接（含因订阅集合变化而重建）成功后回调，供增量补拉；
     * onResume({ connected }) 在标签页切回前台时回调。返回退订函数。
     */
    subscribe({ topics, handlers = {}, onReconnect, onResume }: StreamSubscription) {
      const list = normalizeTopics(topics)
      const sub: Subscriber = { topics: new Set(list), handlers, onReconnect, onResume, opened: false }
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
    subscribeStatus(listener: (status: StreamStatus) => void) {
      statusListeners.add(listener)
      return () => { statusListeners.delete(listener) }
    },
    /** 调试/测试用：当前连接合并的主题、引用计数与累计打开次数。 */
    debug: () => ({ topics: source && sourceKey ? sourceKey.split(',') : [], refs: Object.fromEntries(refs), opens, failures, subscribers: subscribers.size, connections: source ? 1 : 0, updates }),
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
      updates = 0
      setStatus('idle')
    },
  }
}
