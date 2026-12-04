package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"market-thermometer/internal/store"
)

// stream 提供认证后的 SSE 实时事件流（每 2.5s 推送任务状态、PM 盘口/影子信号与 HITL/套利计数），替代前端轮询。
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	topics := r.URL.Query().Get("topics")
	if topics != "" && topics != "pm" {
		s.streamLive(w, r, topics)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	send := func() bool {
		payload := map[string]any{"at": s.now().UTC().Format(time.RFC3339)}
		if topics == "" && s.runner != nil {
			payload["job"] = s.runner.Current()
		}
		if s.opt.PM.Configured() {
			payload["pmSync"] = s.opt.PM.Status()
		}
		if s.opt.PMShadow != nil {
			payload["pmShadow"] = s.opt.PMShadow.Status()
		}
		if s.opt.PMBook != nil {
			payload["pmBook"] = s.opt.PMBook.Status()
		}
		if s.opt.PMArb != nil {
			if snap, hist := s.opt.PMArb.Last(); snap != nil {
				payload["arbPositive"] = snap.PositiveCount
				payload["arbHistory"] = len(hist)
			}
		}
		if props, err := s.currentPMProposals(r.Context(), s.now()); err == nil {
			pending := 0
			for _, pr := range props {
				if pr.Status == "pending" {
					pending++
				}
			}
			payload["pendingProposals"] = pending
		}
		b, err := json.Marshal(normalizeListJSON(payload))
		if err != nil {
			return false
		}
		controller := http.NewResponseController(w)
		if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: tick\ndata: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !send() {
		return
	}
	t := time.NewTicker(2500 * time.Millisecond)
	defer t.Stop()
	sessionCheck := time.NewTicker(s.sessionCheckInterval)
	defer sessionCheck.Stop()
	session, _ := r.Cookie(sessionCookie)
	for {
		select {
		case <-r.Context().Done():
			return
		case <-sessionCheck.C:
			if !s.streamSessionValid(r.Context(), session) {
				return
			}
		case <-t.C:
			if !send() {
				return
			}
		}
	}
}

func (s *Server) streamLive(w http.ResponseWriter, r *http.Request, raw string) {
	topics := strings.Split(raw, ",")
	symbols := s.opt.Crypto.Symbols()
	slices.Sort(topics)
	topics = slices.Compact(topics)
	cryptoConfigured := s.opt.Crypto.Configured()
	allCrypto := true
	for _, topic := range topics {
		parts := strings.Split(topic, ":")
		validNews := topic == "news" || topic == "news:important"
		validCrypto := len(parts) == 2 && parts[0] == "crypto" && cryptoConfigured && slices.Contains(symbols, parts[1])
		// X3 新主题 crypto:VENUE:MARKET:SYM；旧 crypto:SYM 仍兼容（首选交易所现货）。
		if len(parts) == 4 && parts[0] == "crypto" && (parts[1] == "auto" || parts[1] == "okx" || parts[1] == "binance") {
			switch parts[2] {
			case "spot":
				validCrypto = cryptoConfigured && slices.Contains(symbols, parts[3])
			case "perp":
				validCrypto = slices.Contains(s.opt.Crypto.PerpSymbols(), parts[3]) || (cryptoConfigured && slices.Contains(symbols, parts[3]))
			}
		}
		// X4 强平主题 crypto:liq:VENUE:SYM（永续启用且品种已配置）。
		if len(parts) == 4 && parts[0] == "crypto" && parts[1] == "liq" && (parts[2] == "okx" || parts[2] == "binance") {
			validCrypto = s.opt.Crypto.PerpConfig().Enabled && slices.Contains(s.opt.Crypto.PerpSymbols(), parts[3])
		}
		allCrypto = allCrypto && validCrypto
		validStock := len(parts) == 3 && parts[0] == "quote" && (parts[1] == store.SecStock || parts[1] == store.SecFund) && reFundCode.MatchString(parts[2])
		if !validCrypto && !validStock && !validNews && topic != "alerts" {
			writeErr(w, http.StatusBadRequest, "无效的行情主题")
			return
		}
	}
	nonMixedNews := true
	for _, topic := range topics {
		if topic != "news" && topic != "news:important" {
			nonMixedNews = false
			break
		}
	}
	mixedCount := 0
	for _, topic := range topics {
		if topic != "news" && topic != "news:important" {
			mixedCount++
		}
	}
	if mixedCount > 16 && !allCrypto && !nonMixedNews {
		writeErr(w, http.StatusBadRequest, "最多订阅 16 个混合行情主题")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	events, unsubscribe := s.liveQuotes.Subscribe(topics...)
	defer unsubscribe()
	controller := http.NewResponseController(w)
	send := func(event string) bool {
		_ = controller.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprint(w, event); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send(": connected\n\n") {
		return
	}
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	sessionCheck := time.NewTicker(s.sessionCheckInterval)
	defer sessionCheck.Stop()
	session, _ := r.Cookie(sessionCookie)
	for {
		select {
		case <-r.Context().Done():
			return
		case <-sessionCheck.C:
			if !s.streamSessionValid(r.Context(), session) {
				return
			}
		case <-heartbeat.C:
			if !send(": heartbeat\n\n") {
				return
			}
		case event, open := <-events:
			if !open {
				return
			}
			if data, err := json.Marshal(normalizeListJSON(event.Data)); err == nil {
				if !send(fmt.Sprintf("event: %s\ndata: %s\n\n", event.Type, data)) {
					return
				}
			}
		}
	}
}

func (s *Server) streamSessionValid(ctx context.Context, session *http.Cookie) bool {
	if session == nil || session.Value == "" {
		return false
	}
	valid, err := s.store.ValidSession(ctx, session.Value, s.now())
	return err == nil && valid
}

// pmEventMarkers 返回某个 Polymarket 事件的策略影子信号与模拟盘成交标记，用于叠加在价格走势图上。
func (s *Server) pmEventMarkers(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if !rePMSlug.MatchString(slug) {
		writeErr(w, http.StatusBadRequest, "事件 slug 无效")
		return
	}
	sigs, err := s.store.PMSignalsBySlug(r.Context(), slug)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	orders, err := s.store.PMOrdersBySlug(r.Context(), slug)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"signals": sigs, "orders": orders})
}

// securityFills 返回某只 A 股 / 场内基金跨模拟账户的已成交记录，用于行情页买卖点复盘叠加。
func (s *Server) securityFills(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if len(code) != 6 {
		writeErr(w, http.StatusBadRequest, "证券代码无效")
		return
	}
	fills, err := s.store.SimFillsByCode(r.Context(), code)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, fills)
}
