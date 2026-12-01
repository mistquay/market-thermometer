package job

import (
	"context"
	"math"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/perf"
	"market-thermometer/internal/store"
)

func LoadBondRiskFree(ctx context.Context, st *store.Store, hub *ds.Hub) ([]perf.BondYield, error) {
	coverage, err := st.Coverage(ctx)
	if err != nil {
		return nil, err
	}
	var route []string
	if hub != nil {
		route = hub.Route(ds.CNBondY10)
	}
	points, _, err := LoadMetricRange(ctx, st, ds.CNBondY10, route, coverage, "", "")
	if err != nil {
		return nil, err
	}
	var yields []perf.BondYield
	for _, p := range points {
		if !math.IsNaN(p.Value) && !math.IsInf(p.Value, 0) {
			yields = append(yields, perf.BondYield{Date: p.Date, Rate: p.Value / 100})
		}
	}
	return yields, nil
}
