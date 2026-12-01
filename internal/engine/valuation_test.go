package engine

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"market-thermometer/internal/indicator"
	"market-thermometer/internal/market"
)

func TestValuationModes(t *testing.T) {
	p := DefaultParams()
	explicit := p
	explicit.ValuationMode = ValuationERP
	if explicit.Version() != p.Version() {
		t.Fatal("explicit ERP changed the default parameter version")
	}
	b, err := json.Marshal(p)
	if err != nil || strings.Contains(string(b), "valuationMode") {
		t.Fatalf("legacy JSON shape changed: %s (%v)", b, err)
	}
	series := synthetic(400)
	p.ValuationWindow, p.ValuationMinW = 60, 20
	baseline := Compute(series, p)
	explicitDays := Compute(series, withValuationMode(p, ValuationERP))
	pe := indicator.Shift(series.Series[market.RolePE], 1)
	y10 := indicator.Shift(series.Series[market.RoleBondY10], 1)
	legacyERP := make([]float64, len(pe))
	for i := range pe {
		legacyERP[i] = math.NaN()
		if pe[i] > 0 {
			legacyERP[i] = 1/pe[i] - y10[i]/100
		}
	}
	legacyPct := indicator.RollingPct(legacyERP, p.ValuationWindow, p.ValuationMinW)
	for i := range baseline {
		d, want := baseline[i], 100-legacyPct[i]
		if math.Float64bits(d.ERP) != math.Float64bits(legacyERP[i]) || math.Float64bits(d.V) != math.Float64bits(want) || math.Float64bits(explicitDays[i].V) != math.Float64bits(d.V) || explicitDays[i].Tier != d.Tier {
			t.Fatalf("legacy ERP changed at row %d: %v", i, d)
		}
	}
	peDays := Compute(series, withValuationMode(p, ValuationPE))
	blended := Compute(series, withValuationMode(p, ValuationBlend))
	neutral := Compute(series, withValuationMode(p, ValuationNeutral))
	for i, expected := range indicator.RollingPct(pe, p.ValuationWindow, p.ValuationMinW) {
		if want := (baseline[i].V + expected) / 2; !math.IsNaN(want) && math.Abs(blended[i].V-want) > 1e-10 {
			t.Fatalf("blend day %d = %v, want %v", i, blended[i].V, want)
		}
		if math.IsNaN(peDays[i].V) != math.IsNaN(expected) || (!math.IsNaN(expected) && peDays[i].V != expected) {
			t.Fatalf("PE day %d = %v, want %v", i, peDays[i].V, expected)
		}
		if neutral[i].Tier != TierFair || neutral[i].V != 50 || math.Float64bits(neutral[i].ERP) != math.Float64bits(baseline[i].ERP) {
			t.Fatalf("neutral day %d: %v", i, neutral[i])
		}
	}
	delete(series.Series, market.RoleBondY10)
	last := Compute(series, withValuationMode(p, ValuationPE))[399]
	if math.IsNaN(last.V) || !math.IsNaN(last.ERP) {
		t.Fatalf("PE valuation should work without bond data: %v", last)
	}
	p.Signal.TopOnlyExpensive = true
	if withValuationMode(p, ValuationNeutral).SignalRules().TopOnlyExpensive || !p.SignalRules().TopOnlyExpensive {
		t.Fatal("neutral mode failed to remove the expensive-tier restriction")
	}
	for _, mode := range []string{"", ValuationERP, ValuationPE, ValuationBlend, ValuationNeutral, "unknown"} {
		p.ValuationMode = mode
		if err := p.Validate(); (err != nil) != (mode == "unknown") {
			t.Fatalf("mode %q: %v", mode, err)
		}
	}
}

func withValuationMode(p Params, mode string) Params {
	p.ValuationMode = mode
	return p
}
