package tencent

import "strings"

// 成交量单位口径参考 simonlin1212/a-stock-data (Apache-2.0) SKILL.md §1.2「volume 单位」实测结论：
// 腾讯 K 线（日/周/月/分钟，复权与否）与行情快照 qt.gtimg.cn 的成交量对科创板（688/689）
// 返回「股」，其余沪深主板、创业板、B 股、ETF（含科创板 ETF 588）、LOF、REITs 返回「手」（1 手 = 100 股/份）。
// 本仓库成交量统一口径为「股」（datasource.StockExt.Volume、web IntradayBar.V、LiveQuote.Volume）。
// 2026-12-05 本机温和探活复核：688981 行情 f6=58225089 ≈ 成交额 7517558702 ÷ 价格 129.25（股），
// 600519 行情 f6=57515 ≈ 8658151399 ÷ 1513 ÷ 100（手）；688981 m5 单根量 2814647（股）。
// 已知未覆盖：可转债 1 手 = 10 张（本仓库不经腾讯拉取可转债）。

// IsSharesVolumeCode 判断腾讯对该代码返回的成交量是否已经是「股」（科创板 688/689）。
// code 可带 sh/sz 前缀。
func IsSharesVolumeCode(code string) bool {
	code = strings.ToLower(strings.TrimSpace(code))
	code = strings.TrimPrefix(strings.TrimPrefix(code, "sh"), "sz")
	return len(code) == 6 && (strings.HasPrefix(code, "688") || strings.HasPrefix(code, "689"))
}

// VolumeToShares 把腾讯返回的成交量统一换算为「股」：科创板原样返回，其余按 1 手 = 100 股换算。
func VolumeToShares(code string, v float64) float64 {
	if IsSharesVolumeCode(code) {
		return v
	}
	return v * 100
}
