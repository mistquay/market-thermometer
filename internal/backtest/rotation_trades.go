package backtest

// RotationTrade aggregates a continuous holding period for one asset.
type RotationTrade struct {
	Code string `json:"code"`
	CustomTrade
}

type rotationTradeState struct {
	from                       string
	start, buys                int
	qtyBought, qtySold         float64
	cost, proceeds, grossSales float64
}

func (a *rotationAsset) recordTrade(date string, day int, nextShares, fee float64) *RotationTrade {
	delta := nextShares - a.shares
	t := &a.trade
	if delta > 0 {
		if t.cost == 0 {
			t.from, t.start = date, day
		}
		t.buys++
		t.qtyBought += delta
		t.cost += delta*a.last + fee
		return nil
	}
	if t.cost == 0 {
		return nil
	}
	t.qtySold -= delta
	t.grossSales -= delta * a.last
	t.proceeds += -delta*a.last - fee
	if nextShares != 0 {
		return nil
	}
	closed := t.round(a.code, date, day, a.last, 0, false)
	*t = rotationTradeState{}
	return &closed
}

func (t rotationTradeState) round(code, date string, day int, last, remaining float64, open bool) RotationTrade {
	price, reason := last, "期末按最近收盘价估值"
	if !open {
		price, reason = t.grossSales/t.qtySold, "轮动调仓清仓"
	}
	return RotationTrade{Code: code, CustomTrade: CustomTrade{
		BuyDate: t.from, BuyPrice: t.cost / t.qtyBought, BuyWhy: "轮动调仓建仓",
		SellDate: date, SellPrice: price, SellWhy: reason, HoldDays: day - t.start,
		Ret: (t.proceeds+remaining*last)/t.cost - 1, Open: open, Tranches: t.buys,
	}}
}
