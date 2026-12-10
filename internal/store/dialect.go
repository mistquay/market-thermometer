package store

import "strings"

// 分析库 SQL 方言辅助函数：DuckDB 构建（CGO=1）原样输出 DuckDB 写法，
// 纯 Go SQLite 回退（CGO=0，发布版默认）输出语义等价的 SQLite 写法。
// 只在确实写不出两边通用的 SQL 时使用；DuckDB 分支必须保持与原 SQL 文本一致，结果逐位不变。

func duckDialect() bool { return AnalyticalEngine == "duckdb" }

// sqlGreatest 返回多参数取最大值；SQLite 的多参数 max() 即标量最大值。
// 注意：DuckDB greatest 忽略 NULL，SQLite max 遇 NULL 返回 NULL，调用方需保证参数非空。
func sqlGreatest(args ...string) string {
	fn := "greatest"
	if !duckDialect() {
		fn = "max"
	}
	return fn + "(" + strings.Join(args, ", ") + ")"
}

// sqlIsFinite 判断浮点数既非 NaN 也非 ±Inf。SQLite 把 NaN 存为 NULL，
// 有限值必然落在 ±DBL_MAX 之间，±Inf 与 NULL 都不满足 BETWEEN。
func sqlIsFinite(expr string) string {
	if duckDialect() {
		return "isfinite(" + expr + ")"
	}
	return "(" + expr + " BETWEEN -1.7976931348623157e308 AND 1.7976931348623157e308)"
}

// activeMarketStockPrefixes3 / activeMarketStockPrefixes2 与 activeMarketStockCode 正则保持一致。
const (
	activeMarketStockPrefixes3 = `'000','001','002','003','300','301','600','601','603','605','688','689','920'`
	activeMarketStockPrefixes2 = `'43','83','87','88'`
)

// sqlActiveMarketStock 判断 code 是否为参与市场行情统计的 A 股代码（6 位纯数字 + 指定前缀）。
func sqlActiveMarketStock(code string) string {
	if duckDialect() {
		return `regexp_full_match(` + code + `, ` + activeMarketStockCode + `)`
	}
	return `(length(` + code + `)=6 AND ltrim(` + code + `,'0123456789')='' AND (substr(` + code + `,1,3) IN (` +
		activeMarketStockPrefixes3 + `) OR substr(` + code + `,1,2) IN (` + activeMarketStockPrefixes2 + `)))`
}

// sqlStddevSampOver 返回窗口内样本标准差（n<2 时为 NULL）。over 为完整的 "OVER (...)" 子句。
// SQLite 没有 STDDEV_SAMP，用 Σx²、Σx、n 计算并在开方前夹到 0，避免浮点抵消出现负数。
func sqlStddevSampOver(expr, over string) string {
	if duckDialect() {
		return "STDDEV_SAMP(" + expr + ")\n\t\t\t\t" + over
	}
	x := "(" + expr + ")"
	n := "COUNT(" + x + ") " + over
	sum := "SUM(" + x + ") " + over
	sumSq := "SUM(" + x + "*" + x + ") " + over
	return "(CASE WHEN " + n + " > 1 THEN SQRT(MAX(0.0, (" + sumSq + " - " + sum + " * " + sum + " / " + n +
		") / (" + n + " - 1.0))) END)"
}

// sqlVarPopFilter 返回带 FILTER 的总体方差聚合；filter 为 FILTER 内的条件（不含 WHERE）。
// SQLite 用 E[x²]-E[x]² 计算，调用方负责把可能的微小负数夹到 0。
func sqlVarPopFilter(expr, filter string) string {
	f := " FILTER (WHERE " + filter + ")"
	if duckDialect() {
		return "VAR_POP(" + expr + ")" + f
	}
	x := "(" + expr + ")"
	return "(AVG(" + x + "*" + x + ")" + f + " - AVG(" + x + ")" + f + " * AVG(" + x + ")" + f + ")"
}
