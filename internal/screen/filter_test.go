package screen

import (
	"encoding/json"
	"math"
	"net/url"
	"testing"
)

func TestFromQueryMatchesScreenerParams(t *testing.T) {
	q, _ := url.ParseQuery("kind=all&q=+银行+&peMax=20&pePctMax=30.5&mvMin=50&amtMin=abc&aboveMa200=1&watched=1&industry=880471&board=&industryPePctMax=40&ret20Min=-5")
	f := FromQuery(q)
	if f.Kind != "all" || f.Q != "银行" || f.AboveMA200 != "1" || !f.Watched || f.Industry != "880471" || f.Board != "" {
		t.Fatalf("strings: %+v", f)
	}
	for name, got := range map[string]*float64{"peMax": f.PEMax, "pePctMax": f.PEPctMax, "mvMin": f.MVMin, "industryPePctMax": f.IndustryPEPctMax, "ret20Min": f.Ret20Min} {
		if got == nil {
			t.Errorf("%s not parsed", name)
		}
	}
	if *f.PEPctMax != 30.5 || *f.Ret20Min != -5 {
		t.Errorf("values: pePct=%v ret20=%v", *f.PEPctMax, *f.Ret20Min)
	}
	if f.AmtMin != nil || f.PEMin != nil {
		t.Errorf("unparseable / absent numbers must stay unset: amt=%v peMin=%v", f.AmtMin, f.PEMin)
	}
	if !f.Active() || !f.UsesCurrentState() {
		t.Error("filter with conditions should be active and flag current-state conditions")
	}
}

func TestActiveAndValidate(t *testing.T) {
	var nilFilter *Filter
	if nilFilter.Active() || (&Filter{Kind: "stock"}).Active() {
		t.Error("kind alone is not a condition")
	}
	if (&Filter{PEMax: new(20.0)}).UsesCurrentState() {
		t.Error("valuation conditions are point-in-time")
	}
	for _, f := range []Filter{
		{Kind: "bond"},
		{AboveMA200: "yes"},
		{PEMax: new(math.NaN())},
		{MVMin: new(math.Inf(1))},
		{Q: string(make([]rune, 41))},
	} {
		if f.Validate() == nil {
			t.Errorf("accepted %+v", f)
		}
	}
	f := Filter{Industry: " 银行 ", Q: " 600 "}
	if err := f.Validate(); err != nil || f.Industry != "银行" || f.Q != "600" {
		t.Fatalf("trim: %+v %v", f, err)
	}
	// JSON 键名与选股页查询参数一致，未设置的条件不输出。
	b, _ := json.Marshal(Filter{PEPctMax: new(30.0), AboveMA200: "0"})
	if string(b) != `{"pePctMax":30,"aboveMa200":"0"}` {
		t.Fatalf("json: %s", b)
	}
}
