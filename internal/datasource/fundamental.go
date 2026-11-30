package datasource

// Fundamental 使用报告期和披露日分开标识，百分比字段的单位为百分点。
type Fundamental struct {
	Code, ReportDate, Published                        string
	ROE, ProfitYoY, RevenueYoY, DivYieldTTM, DebtRatio *float64
}

type CashDividend struct {
	Code, ExDate, ReportDate string
	CashPerShare             float64
}
