package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

const workspaceRequestLimit = 5 << 20

func (s *Server) exportWorkspace(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	backup, err := s.store.ExportWorkspace(r.Context(), now)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "投研工作区导出失败")
		return
	}
	name := "market-thermometer-workspace-" + now.In(ds.Shanghai).Format(time.DateOnly) + ".json"
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	writeJSON(w, http.StatusOK, backup)
}

func (s *Server) importWorkspace(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > workspaceRequestLimit {
		writeErr(w, http.StatusBadRequest, "工作区 JSON 请求须不超过 5 MB")
		return
	}
	var req struct {
		Mode      string                `json:"mode"`
		Selection []string              `json:"selection"`
		Workspace store.WorkspaceBackup `json:"workspace"`
		Confirm   string                `json:"confirm"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, workspaceRequestLimit))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&req)
	if err == nil {
		if extra := decoder.Decode(new(json.RawMessage)); extra != io.EOF {
			err = extra
			if err == nil {
				err = errors.New("multiple JSON values")
			}
		}
	}
	if err != nil {
		var oversize *http.MaxBytesError
		if errors.As(err, &oversize) {
			writeErr(w, http.StatusBadRequest, "工作区 JSON 请求须不超过 5 MB")
		} else {
			writeErr(w, http.StatusBadRequest, "工作区 JSON 格式或字段无效")
		}
		return
	}
	if req.Mode != "preview" && req.Mode != "merge" {
		writeErr(w, http.StatusBadRequest, "恢复模式须为 preview 或 merge")
		return
	}
	preview := req.Mode == "preview"
	result, err := s.store.RestoreWorkspace(r.Context(), req.Workspace, req.Selection, preview, req.Confirm, s.now())
	var invalid *store.WorkspaceValidationError
	switch {
	case errors.As(err, &invalid):
		writeErr(w, http.StatusBadRequest, invalid.Error())
	case errors.Is(err, store.ErrWorkspaceConfirmation):
		writeErr(w, http.StatusConflict, err.Error())
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "工作区恢复失败")
	default:
		if !preview {
			changes := map[string]any{}
			for key, count := range result.Groups {
				changes[key] = count
			}
			s.audit(r.Context(), "workspace.import", "v1", changes)
			if result.Groups["alerts"].Added > 0 {
				s.priceAlerts.Reload()
			}
		}
		writeJSON(w, http.StatusOK, result)
	}
}
