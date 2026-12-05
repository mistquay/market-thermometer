package web

import (
	"encoding"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"sync"
)

var (
	jsonMarshalerType = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	textMarshalerType = reflect.TypeOf((*encoding.TextMarshaler)(nil)).Elem()
)

const normalizeJSONMaxDepth = 64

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
	return normalizeJSONSlicesDepth(value, 0)
}

func normalizeJSONSlicesDepth(value reflect.Value, depth int) reflect.Value {
	if !value.IsValid() {
		return value
	}
	if depth >= normalizeJSONMaxDepth || !typeMayHoldNilSlice(value.Type()) {
		return value
	}
	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return value
		}
		element := normalizeJSONSlicesDepth(value.Elem(), depth+1)
		out := reflect.New(value.Type()).Elem()
		out.Set(element)
		return out
	case reflect.Pointer:
		if value.IsNil() {
			return value
		}
		out := reflect.New(value.Type().Elem())
		out.Elem().Set(normalizeJSONSlicesDepth(value.Elem(), depth+1))
		return out
	case reflect.Slice:
		if value.IsNil() {
			return reflect.MakeSlice(value.Type(), 0, 0)
		}
		if !typeMayHoldNilSlice(value.Type().Elem()) {
			return value // 元素类型不可能含 nil 切片：整个列表零拷贝原样返回
		}
		out := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		for i := 0; i < value.Len(); i++ {
			out.Index(i).Set(normalizeJSONSlicesDepth(value.Index(i), depth+1))
		}
		return out
	case reflect.Map:
		if value.IsNil() {
			return value
		}
		out := reflect.MakeMapWithSize(value.Type(), value.Len())
		iter := value.MapRange()
		for iter.Next() {
			out.SetMapIndex(iter.Key(), normalizeJSONSlicesDepth(iter.Value(), depth+1))
		}
		return out
	case reflect.Struct:
		out := reflect.New(value.Type()).Elem()
		out.Set(value)
		for i := 0; i < value.NumField(); i++ {
			if !out.Field(i).CanSet() || value.Type().Field(i).PkgPath != "" {
				continue
			}
			out.Field(i).Set(normalizeJSONSlicesDepth(value.Field(i), depth+1))
		}
		return out
	case reflect.Array:
		out := reflect.New(value.Type()).Elem()
		for i := 0; i < value.Len(); i++ {
			out.Index(i).Set(normalizeJSONSlicesDepth(value.Index(i), depth+1))
		}
		return out
	default:
		return value
	}
}

func preservesJSONEncoding(t reflect.Type) bool {
	if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 {
		return true
	}
	if t.Implements(jsonMarshalerType) || t.Implements(textMarshalerType) {
		return true
	}
	if t.Kind() == reflect.Pointer {
		return false
	}
	pointer := reflect.PointerTo(t)
	return pointer.Implements(jsonMarshalerType) || pointer.Implements(textMarshalerType)
}

// normalizeTypeCache 缓存「该类型的值是否可能含需要改写的 nil 切片」，避免对纯值结构体大列表逐元素反射深拷贝。
var normalizeTypeCache sync.Map // reflect.Type → bool

// typeMayHoldNilSlice 报告 t 的值经 normalizeJSONSlices 后是否可能发生变化：
// 自身是切片、interface（动态类型未知），或通过指针/数组/map 值/导出字段可达这样的类型。
// 保持 Marshaler/[]byte 原样编码、跳过未导出字段、不改写 nil map 的既有语义。
func typeMayHoldNilSlice(t reflect.Type) bool {
	if cached, ok := normalizeTypeCache.Load(t); ok {
		return cached.(bool)
	}
	needs := computeMayHoldNilSlice(t, map[reflect.Type]bool{})
	normalizeTypeCache.Store(t, needs)
	return needs
}

func computeMayHoldNilSlice(t reflect.Type, visiting map[reflect.Type]bool) bool {
	if preservesJSONEncoding(t) {
		return false
	}
	if visiting[t] {
		return true // 递归类型保守处理
	}
	visiting[t] = true
	defer delete(visiting, t)
	switch t.Kind() {
	case reflect.Slice, reflect.Interface:
		return true
	case reflect.Pointer, reflect.Array, reflect.Map:
		return computeMayHoldNilSlice(t.Elem(), visiting)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			if field.PkgPath != "" {
				continue
			}
			if computeMayHoldNilSlice(field.Type, visiting) {
				return true
			}
		}
	}
	return false
}
