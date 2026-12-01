package web

import (
	"database/sql"
	"encoding/json"
	"errors"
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
		writeErr(w, http.StatusBadRequest, err.Error())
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
