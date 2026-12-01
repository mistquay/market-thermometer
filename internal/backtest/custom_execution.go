package backtest

import (
	"math"

	"market-thermometer/internal/sim"
)

const defaultStockCapital = 1_000_000

type customOrder struct {
	side      string
	target    float64
	reason    string
	placedIdx int
}

func (s CustomSpec) startingCapital() float64 {
	if s.Target.Kind != "stock" {
		return 1
	}
	if s.InitialCash > 0 {
		return s.InitialCash
	}
	return defaultStockCapital
}

func (s CustomSpec) executionLot(point CustomSeriesPoint) float64 {
	if s.Target.Kind != "stock" || (s.RoundLots != nil && !*s.RoundLots) || point.Close <= 0 {
		return 0
	}
	return 100 * point.executionPrice() / point.Close
}

func (p CustomSeriesPoint) executionPrice() float64 {
	if p.RawClose > 0 {
		return p.RawClose
	}
	return p.Close
}

func (s CustomSpec) stockOrderBlocked(points []CustomSeriesPoint, i int, side string) bool {
	if s.Target.Kind != "stock" {
		return false
	}
	p := points[i]
	if p.Close <= 0 || (p.VolumeKnown && p.Volume <= 0) {
		return true
	}
	if i == 0 {
		return false
	}
	name := s.ExecutionName
	if name == "" {
		name = s.Target.Name
	}
	tolerance := math.Abs(p.Close) * 1e-9
	atClose := (side == sim.Buy && p.High <= p.Close+tolerance) || (side == sim.Sell && (p.Low <= 0 || p.Low >= p.Close-tolerance))
	return atClose && sim.AtPriceLimit(s.Target.Code, name, side, points[i-1].executionPrice(), p.executionPrice(), p.Mult)
}
