package job

// HasSubscribers 判断主题当前是否有客户端订阅（V8 首页 home / myday 主题只在有人看时才轮询上游）。
func (h *LiveQuoteHub) HasSubscribers(topic string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	t := h.topics[topic]
	return t != nil && len(t.clients) > 0
}
