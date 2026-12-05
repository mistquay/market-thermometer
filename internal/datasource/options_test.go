package datasource

import (
	"encoding/json"
	"testing"
)

func TestOptIntAcceptsJSONNumbers(t *testing.T) {
	var decoded map[string]any
	if err := json.Unmarshal([]byte(`{"a":8,"b":"12","c":1.9}`), &decoded); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		in   any
		want int
		ok   bool
	}{
		{int(3), 3, true}, {int64(4), 4, true}, {int32(5), 5, true}, {uint(6), 6, true},
		{float64(7), 7, true}, {decoded["a"], 8, true}, {json.Number("9"), 9, true},
		{decoded["b"], 12, true}, {decoded["c"], 0, false}, {nil, 0, false}, {"x", 0, false},
	}
	for _, c := range cases {
		got, ok := OptInt(c.in)
		if got != c.want || ok != c.ok {
			t.Fatalf("OptInt(%#v) = %d,%v; want %d,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}
