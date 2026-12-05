package web

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"market-thermometer/internal/store"
)

// ---- P9-A4：normalizeListJSON 热路径（不含 nil 切片可能的类型零拷贝），输出与旧实现逐字节一致 ----

// legacyNormalize 是 P9-A4 之前的实现，作为对拍基准。
func legacyNormalize(value reflect.Value) reflect.Value {
	return legacyNormalizeDepth(value, 0)
}

func legacyNormalizeDepth(value reflect.Value, depth int) reflect.Value {
	if !value.IsValid() {
		return value
	}
	if preservesJSONEncoding(value.Type()) || depth >= normalizeJSONMaxDepth {
		return value
	}
	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return value
		}
		element := legacyNormalizeDepth(value.Elem(), depth+1)
		out := reflect.New(value.Type()).Elem()
		out.Set(element)
		return out
	case reflect.Pointer:
		if value.IsNil() {
			return value
		}
		out := reflect.New(value.Type().Elem())
		out.Elem().Set(legacyNormalizeDepth(value.Elem(), depth+1))
		return out
	case reflect.Slice:
		if value.IsNil() {
			return reflect.MakeSlice(value.Type(), 0, 0)
		}
		if !legacySliceNeeds(value.Type().Elem()) {
			return value
		}
		out := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		for i := 0; i < value.Len(); i++ {
			out.Index(i).Set(legacyNormalizeDepth(value.Index(i), depth+1))
		}
		return out
	case reflect.Map:
		if value.IsNil() {
			return value
		}
		out := reflect.MakeMapWithSize(value.Type(), value.Len())
		iter := value.MapRange()
		for iter.Next() {
			out.SetMapIndex(iter.Key(), legacyNormalizeDepth(iter.Value(), depth+1))
		}
		return out
	case reflect.Struct:
		out := reflect.New(value.Type()).Elem()
		out.Set(value)
		for i := 0; i < value.NumField(); i++ {
			if !out.Field(i).CanSet() || value.Type().Field(i).PkgPath != "" {
				continue
			}
			out.Field(i).Set(legacyNormalizeDepth(value.Field(i), depth+1))
		}
		return out
	case reflect.Array:
		out := reflect.New(value.Type()).Elem()
		for i := 0; i < value.Len(); i++ {
			out.Index(i).Set(legacyNormalizeDepth(value.Index(i), depth+1))
		}
		return out
	default:
		return value
	}
}

func legacySliceNeeds(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Slice, reflect.Map, reflect.Pointer, reflect.Interface, reflect.Struct:
		return true
	case reflect.Array:
		return legacySliceNeeds(t.Elem())
	default:
		return false
	}
}

type p9Leaf struct {
	Name string
	Tags []string
	Meta map[string][]int
	At   time.Time
	Raw  []byte
	Ptr  *float64
}

type p9Node struct {
	Value    int
	Children []*p9Node
	Next     *p9Node
	Any      any
	hidden   []int
}

type p9Plain struct {
	A *float64
	B map[string]float64
	C [2]int
}

func TestNormalizeListJSONMatchesLegacyOutput(t *testing.T) {
	v := 1.5
	fixtures := []any{
		nil,
		[]int(nil),
		[]p9Leaf{{Name: "a"}, {Name: "b", Tags: []string{"x"}, Meta: map[string][]int{"k": nil}}},
		&p9Leaf{Ptr: &v},
		map[string]any{"list": []string(nil), "nested": map[string][]p9Leaf{"z": nil}},
		p9Node{Value: 1, Children: []*p9Node{{Value: 2}}, Next: &p9Node{Any: []int(nil)}},
		[]p9Plain{{A: &v}, {B: map[string]float64{"x": 1}}},
		[]store.ScreenerRow{{Code: "600000", PETTM: &v}},
		struct{ Items []any }{Items: []any{[]int(nil), nil, p9Leaf{}}},
	}
	for i, fixture := range fixtures {
		want, err := json.Marshal(func() any {
			out := legacyNormalize(reflect.ValueOf(fixture))
			if !out.IsValid() {
				return nil
			}
			return out.Interface()
		}())
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(normalizeListJSON(fixture))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Fatalf("fixture %d: got %s, want %s", i, got, want)
		}
	}
}

func TestNormalizeListJSONSkipsCopyForPlainRows(t *testing.T) {
	v := 1.0
	rows := make([]store.ScreenerRow, 7000)
	for i := range rows {
		rows[i] = store.ScreenerRow{Code: "600000", PETTM: &v, Ret20: &v}
	}
	out, ok := normalizeListJSON(rows).([]store.ScreenerRow)
	if !ok || len(out) != len(rows) {
		t.Fatalf("normalized type/len mismatch")
	}
	if &out[0] != &rows[0] {
		t.Fatal("不可能含 nil 切片的大列表不应被深拷贝")
	}
	if allocs := testing.AllocsPerRun(5, func() { _ = normalizeListJSON(rows) }); allocs > 2 {
		t.Fatalf("热路径分配次数 %v 过多", allocs)
	}
}

func BenchmarkNormalizeListJSONScreenerRows(b *testing.B) {
	v := 1.0
	rows := make([]store.ScreenerRow, 7000)
	for i := range rows {
		rows[i] = store.ScreenerRow{Code: "600000", PETTM: &v, PB: &v, Ret20: &v, Ret60: &v}
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = normalizeListJSON(rows)
	}
}
