package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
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

// normalizeListJSON keeps list endpoints stable when an empty database query
// returns a nil Go slice. JSON clients should receive [] instead of null.
func normalizeListJSON(v any) any {
	normalized := normalizeJSONSlices(reflect.ValueOf(v))
	if !normalized.IsValid() {
		return nil
	}
	return normalized.Interface()
}

// normalizeJSONSlices recursively converts nil slices in response values to
// empty slices. This also covers slices nested in structs, maps, interfaces,
// and pointers, which a top-level list check cannot reach.
func normalizeJSONSlices(value reflect.Value) reflect.Value {
	if !value.IsValid() {
		return value
	}
	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return value
		}
		element := normalizeJSONSlices(value.Elem())
		out := reflect.New(value.Type()).Elem()
		out.Set(element)
		return out
	case reflect.Pointer:
		if value.IsNil() {
			return value
		}
		out := reflect.New(value.Type().Elem())
		out.Elem().Set(normalizeJSONSlices(value.Elem()))
		return out
	case reflect.Slice:
		if value.IsNil() {
			return reflect.MakeSlice(value.Type(), 0, 0)
		}
		out := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		for i := 0; i < value.Len(); i++ {
			out.Index(i).Set(normalizeJSONSlices(value.Index(i)))
		}
		return out
	case reflect.Map:
		if value.IsNil() {
			return value
		}
		out := reflect.MakeMapWithSize(value.Type(), value.Len())
		iter := value.MapRange()
		for iter.Next() {
			out.SetMapIndex(iter.Key(), normalizeJSONSlices(iter.Value()))
		}
		return out
	case reflect.Struct:
		out := reflect.New(value.Type()).Elem()
		out.Set(value)
		for i := 0; i < value.NumField(); i++ {
			if !out.Field(i).CanSet() || value.Type().Field(i).PkgPath != "" {
				continue
			}
			out.Field(i).Set(normalizeJSONSlices(value.Field(i)))
		}
		return out
	case reflect.Array:
		out := reflect.New(value.Type()).Elem()
		for i := 0; i < value.Len(); i++ {
			out.Index(i).Set(normalizeJSONSlices(value.Index(i)))
		}
		return out
	default:
		return value
	}
}
