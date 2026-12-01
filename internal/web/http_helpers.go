package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// decodeJSON applies one request-size limit and rejects unknown fields or a
// second JSON value so handlers do not each implement subtly different rules.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	if limit <= 0 {
		limit = 1 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(dst)
	if err == nil {
		if extra := decoder.Decode(new(json.RawMessage)); extra != io.EOF {
			err = extra
			if err == nil {
				err = errors.New("multiple JSON values")
			}
		}
	}
	if err == nil {
		return true
	}
	if _, ok := err.(*http.MaxBytesError); ok {
		writeErr(w, http.StatusBadRequest, "请求体超过大小限制")
	} else {
		writeErr(w, http.StatusBadRequest, "JSON 格式或字段无效")
	}
	return false
}
