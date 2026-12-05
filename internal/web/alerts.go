package web

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"

	"market-thermometer/internal/store"
)

func (s *Server) listPriceAlerts(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.PriceAlerts(r.Context(), false)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "告警规则读取失败")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) listAlertWatchStatuses(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.priceAlerts.WatchStatuses())
}

func (s *Server) savePriceAlert(w http.ResponseWriter, r *http.Request) {
	alert := store.PriceAlert{Enabled: true}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	if err := dec.Decode(&alert); err != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		writeErr(w, http.StatusBadRequest, "告警规则数据无效")
		return
	}
	alert.ID = 0
	if r.Method == http.MethodPut {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			writeErr(w, http.StatusBadRequest, "无效的告警 ID")
			return
		}
		alert.ID = id
	}
	if err := alert.Validate(); err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	if alert.Enabled && alert.Kind == "crypto" && !slices.Contains(s.opt.Crypto.Symbols(), alert.Code) {
		writeErr(w, http.StatusBadRequest, "请先在加密行情设置中添加这个交易对")
		return
	}
	saved, err := s.store.SavePriceAlert(r.Context(), alert, s.now())
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "告警不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "告警保存失败")
		return
	}
	s.priceAlerts.Reload()
	status := http.StatusOK
	if alert.ID == 0 {
		status = http.StatusCreated
	}
	writeJSON(w, status, saved)
}

func (s *Server) deletePriceAlert(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "无效的告警 ID")
		return
	}
	if err := s.store.DeletePriceAlert(r.Context(), id); errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "告警不存在")
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, "告警删除失败")
		return
	}
	s.priceAlerts.Reload()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) listPriceAlertLogs(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			writeErr(w, http.StatusBadRequest, "记录数量须为 1–200")
			return
		}
		limit = n
	}
	items, err := s.store.PriceAlertLogs(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "告警记录读取失败")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) listCompositeAlerts(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.CompositeAlerts(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	perpReady := s.opt.Crypto != nil && s.opt.Crypto.PerpConfigured()
	for i := range items {
		items[i].DailyNote = items[i].DailyEvaluationNote()
		if items[i].HasPerpMetric() && !perpReady {
			items[i].DailyNote = "永续合约同步未启用：该规则不会触发（在系统设置 → 加密永续合约中开启）"
		}
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) saveCompositeAlert(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ID              int64                  `json:"id"`
		Name            string                 `json:"name"`
		Logic           string                 `json:"logic"`
		Conditions      []store.AlertCondition `json:"conditions"`
		Enabled         *bool                  `json:"enabled"`
		CooldownMin     int                    `json:"cooldownMin"`
		MuteStart       string                 `json:"muteStart"`
		MuteEnd         string                 `json:"muteEnd"`
		LastTriggeredAt int64                  `json:"lastTriggeredAt"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&request); err != nil {
		writeErr(w, http.StatusBadRequest, "复合告警数据无效")
		return
	}
	if r.Method == http.MethodPut {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			writeErr(w, http.StatusBadRequest, "无效的复合告警 ID")
			return
		}
		request.ID = id
	}
	alert := store.CompositeAlert{ID: request.ID, Name: request.Name, Logic: request.Logic, Conditions: request.Conditions, CooldownMin: request.CooldownMin, MuteStart: request.MuteStart, MuteEnd: request.MuteEnd, LastTriggeredAt: request.LastTriggeredAt, EnabledSet: request.Enabled != nil}
	if request.Enabled != nil {
		alert.Enabled = *request.Enabled
	} else if r.Method == http.MethodPost {
		alert.Enabled = true
	}
	if r.Method == http.MethodPut {
		alert.ID = request.ID
	}
	saved, err := s.store.SaveCompositeAlert(r.Context(), alert, s.now())
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "复合告警不存在")
		return
	}
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	s.priceAlerts.Reload()
	action := "composite_alert.create"
	if alert.ID != 0 {
		action = "composite_alert.update"
	}
	s.audit(r.Context(), action, fmt.Sprint(saved.ID), map[string]any{"logic": saved.Logic, "conditions": len(saved.Conditions)})
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteCompositeAlert(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "无效的复合告警 ID")
		return
	}
	if err := s.store.DeleteCompositeAlert(r.Context(), id); err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	s.audit(r.Context(), "composite_alert.delete", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
