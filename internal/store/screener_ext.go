package store

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
)

const screenerPresetSchema = `
CREATE TABLE IF NOT EXISTS screener_preset (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  name         TEXT NOT NULL UNIQUE,
  filters_json TEXT NOT NULL,
  created_at   TEXT NOT NULL
);
`

// ScreenerPreset 是用户收藏在本地的自定义选股筛选方案。
type ScreenerPreset struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	FiltersJSON string `json:"filtersJson"`
	CreatedAt   string `json:"createdAt"`
}

func (s *Store) migrateScreenerPresets() error {
	_, err := s.db.Exec(screenerPresetSchema)
	return err
}

func (s *Store) ScreenerPresets(ctx context.Context) ([]ScreenerPreset, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, filters_json, created_at FROM screener_preset ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScreenerPreset{}
	for rows.Next() {
		var p ScreenerPreset
		if err := rows.Scan(&p.ID, &p.Name, &p.FiltersJSON, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SaveScreenerPreset(ctx context.Context, name, filtersJSON string, now time.Time) (ScreenerPreset, error) {
	nowStr := ts(now)
	_, err := s.db.ExecContext(ctx, `INSERT INTO screener_preset(name, filters_json, created_at)
		VALUES(?,?,?)
		ON CONFLICT(name) DO UPDATE SET filters_json=excluded.filters_json, created_at=excluded.created_at`,
		name, filtersJSON, nowStr)
	if err != nil {
		return ScreenerPreset{}, err
	}
	var out ScreenerPreset
	err = s.db.QueryRowContext(ctx, `SELECT id, name, filters_json, created_at FROM screener_preset WHERE name=?`, name).
		Scan(&out.ID, &out.Name, &out.FiltersJSON, &out.CreatedAt)
	return out, err
}

func (s *Store) DeleteScreenerPreset(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM screener_preset WHERE id=?`, id)
	return err
}

// ScreenerHorizonStat 是历史截面选股在未来 N 个交易日的等权组合表现统计。
type ScreenerHorizonStat struct {
	Days      int      `json:"days"`
	Sample    int      `json:"sample"`
	AvgRet    *float64 `json:"avgRet"`
	MedianRet *float64 `json:"medianRet"`
	WinRate   *float64 `json:"winRate"`
	BenchRet  *float64 `json:"benchRet"`
	Alpha     *float64 `json:"alpha"`
}

// ScreenerBacktestSummary 是历史截面选股的后验回测评估汇总。
type ScreenerBacktestSummary struct {
	AsOf     string                `json:"asOf"`
	Horizons []ScreenerHorizonStat `json:"horizons"`
}

// FillScreenerForwardReturns 为历史截面选中的股票批量计算后验 20 / 60 / 120 个交易日真实复权收益率及沪深300超额收益。
func (s *Store) FillScreenerForwardReturns(ctx context.Context, asOf string, rows []ScreenerRow) (*ScreenerBacktestSummary, error) {
	if asOf == "" || len(rows) == 0 {
		return &ScreenerBacktestSummary{AsOf: asOf}, nil
	}
	asOfInt := dateInt(asOf)
	codes := make([]string, len(rows))
	idxMap := make(map[string]int, len(rows))
	placeholders := make([]string, len(rows))
	args := make([]any, 0, len(rows)+1)
	args = append(args, asOfInt)
	for i, r := range rows {
		codes[i] = r.Code
		idxMap[r.Code] = i
		placeholders[i] = "?"
		args = append(args, r.Code)
	}

	q := fmt.Sprintf(`
		SELECT code, d, close, mult FROM (
			SELECT code, d, close, mult, ROW_NUMBER() OVER (PARTITION BY code ORDER BY d ASC) AS rn
			FROM stock_bar
			WHERE d >= ? AND code IN (%s)
		) t WHERE rn <= 125 ORDER BY code, d ASC`, strings.Join(placeholders, ","))

	bRows, err := s.duck.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	type barPt struct{ c, m float64 }
	byCode := make(map[string][]barPt, len(rows))
	for bRows.Next() {
		var code string
		var d int
		var bp barPt
		if err := bRows.Scan(&code, &d, &bp.c, &bp.m); err != nil {
			bRows.Close()
			return nil, err
		}
		byCode[code] = append(byCode[code], bp)
	}
	bRows.Close()

	rets20 := make([]float64, 0, len(rows))
	rets60 := make([]float64, 0, len(rows))
	rets120 := make([]float64, 0, len(rows))

	for code, buf := range byCode {
		idx, ok := idxMap[code]
		if !ok || len(buf) < 2 {
			continue
		}
		hfq := make([]float64, len(buf))
		hfq[0] = buf[0].c
		for i := 1; i < len(buf); i++ {
			if buf[i-1].c > 0 && buf[i].m > 0 {
				hfq[i] = hfq[i-1] * buf[i].c * buf[i].m / buf[i-1].c
			} else {
				hfq[i] = hfq[i-1]
			}
		}
		base := hfq[0]
		if base <= 0 {
			continue
		}
		if len(hfq) > 20 {
			v := round4(hfq[20]/base - 1)
			rows[idx].Ret20Fwd = &v
			rets20 = append(rets20, v)
		}
		if len(hfq) > 60 {
			v := round4(hfq[60]/base - 1)
			rows[idx].Ret60Fwd = &v
			rets60 = append(rets60, v)
		}
		if len(hfq) > 120 {
			v := round4(hfq[120]/base - 1)
			rows[idx].Ret120Fwd = &v
			rets120 = append(rets120, v)
		}
	}

	// 计算同期沪深300基准收益
	var benchPts []ds.Point
	for _, src := range []string{"csindex", "eastmoney"} {
		if pts, err := s.Series(ctx, ds.CNHS300Close, src, asOf, "9999-12-31"); err == nil && len(pts) > len(benchPts) {
			benchPts = pts
		}
	}
	benchAt := func(step int) *float64 {
		if len(benchPts) <= step || benchPts[0].Value <= 0 {
			return nil
		}
		v := round4(benchPts[step].Value/benchPts[0].Value - 1)
		return &v
	}

	summarize := func(days int, xs []float64, bench *float64) ScreenerHorizonStat {
		st := ScreenerHorizonStat{Days: days, Sample: len(xs), BenchRet: bench}
		if len(xs) == 0 {
			return st
		}
		sorted := append([]float64(nil), xs...)
		sort.Float64s(sorted)
		sum, wins := 0.0, 0
		for _, v := range sorted {
			sum += v
			if v > 0 {
				wins++
			}
		}
		avg := round4(sum / float64(len(sorted)))
		med := sorted[len(sorted)/2]
		if len(sorted)%2 == 0 {
			med = round4((sorted[len(sorted)/2-1] + sorted[len(sorted)/2]) / 2)
		} else {
			med = round4(med)
		}
		wr := math.Round(float64(wins)/float64(len(sorted))*1000) / 10
		st.AvgRet = &avg
		st.MedianRet = &med
		st.WinRate = &wr
		if bench != nil {
			al := round4(avg - *bench)
			st.Alpha = &al
		}
		return st
	}

	return &ScreenerBacktestSummary{
		AsOf: asOf,
		Horizons: []ScreenerHorizonStat{
			summarize(20, rets20, benchAt(20)),
			summarize(60, rets60, benchAt(60)),
			summarize(120, rets120, benchAt(120)),
		},
	}, nil
}

// SectorETFRow 是基于本地场内 ETF 日线计算的行业/主题热度与趋势快照。
type SectorETFRow struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Category  string   `json:"category"`
	Date      string   `json:"date"`
	Close     float64  `json:"close"`
	Ret5D     *float64 `json:"ret5d"`
	Ret20D    *float64 `json:"ret20d"`
	Ret60D    *float64 `json:"ret60d"`
	Ret250D   *float64 `json:"ret250d"`
	DistMA200 *float64 `json:"distMa200"`
	Temp      float64  `json:"temp"`   // 0–100° 综合冷热度（近 3 年价格分位 60% + 短期动量分位 40%）
	Status    string   `json:"status"` // cold | cool | warm | hot
}

var curatedSectorETFs = []struct {
	Code, Name, Category string
}{
	{"512480", "半导体ETF", "硬科技"},
	{"159995", "芯片ETF", "硬科技"},
	{"515880", "通信ETF", "算力通信"},
	{"512760", "半导体设备/芯片", "硬科技"},
	{"512010", "医药ETF", "医药医疗"},
	{"512170", "医疗ETF", "医药医疗"},
	{"159928", "消费ETF", "必选消费"},
	{"512690", "酒ETF", "食品饮料"},
	{"515080", "中证红利ETF", "高股息防御"},
	{"510880", "红利ETF", "高股息防御"},
	{"512800", "银行ETF", "大金融"},
	{"512880", "证券ETF", "大金融"},
	{"515790", "光伏ETF", "新能源"},
	{"515030", "新能源车ETF", "新能源"},
	{"512660", "军工ETF", "高端制造"},
	{"512400", "有色金属ETF", "周期资源"},
	{"515220", "煤炭ETF", "周期资源"},
	{"518880", "黄金ETF", "大宗商品"},
	{"513180", "恒生科技ETF", "港股科技"},
	{"513100", "纳指ETF", "海外宽基"},
}

// SectorETFRadar 扫描本地 DuckDB 场内行业/主题 ETF 日线，输出零网络依赖的板块冷热温度榜。
func (s *Store) SectorETFRadar(ctx context.Context) ([]SectorETFRow, string, error) {
	type target struct{ code, name, cat string }
	targets := make([]target, 0, len(curatedSectorETFs))
	seen := map[string]bool{}
	for _, c := range curatedSectorETFs {
		targets = append(targets, target{c.Code, c.Name, c.Category})
		seen[c.Code] = true
	}

	// 补充本地证券名称（如果用户库里有更准确的名称或自选的场内 ETF）
	nameMap := map[string]string{}
	if nRows, err := s.db.QueryContext(ctx, `SELECT code, name FROM security_name WHERE kind='fund'`); err == nil {
		for nRows.Next() {
			var c, n string
			if nRows.Scan(&c, &n) == nil && n != "" {
				nameMap[c] = n
			}
		}
		nRows.Close()
	}

	placeholders := make([]string, len(targets))
	args := make([]any, len(targets))
	for i, t := range targets {
		placeholders[i] = "?"
		args[i] = t.code
	}

	q := fmt.Sprintf(`
		SELECT code, d, close, mult FROM (
			SELECT code, d, close, mult, ROW_NUMBER() OVER (PARTITION BY code ORDER BY d DESC) AS rn
			FROM stock_bar
			WHERE code IN (%s)
		) t WHERE rn <= 750 ORDER BY code, d ASC`, strings.Join(placeholders, ","))

	rows, err := s.duck.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, "", err
	}
	type barPt struct {
		d    int
		c, m float64
	}
	byCode := map[string][]barPt{}
	maxDateInt := 0
	for rows.Next() {
		var code string
		var bp barPt
		if err := rows.Scan(&code, &bp.d, &bp.c, &bp.m); err != nil {
			rows.Close()
			return nil, "", err
		}
		byCode[code] = append(byCode[code], bp)
		if bp.d > maxDateInt {
			maxDateInt = bp.d
		}
	}
	rows.Close()

	// 若预设行业 ETF 在本地命中不足 5 只（例如测试小样本库），自动回退扫描本地已有的全部场内基金前 16 只
	if len(byCode) < 5 {
		fbRows, err := s.db.QueryContext(ctx, `SELECT code FROM stock_list WHERE kind='fund' AND delisted=0 ORDER BY last_date DESC, code ASC LIMIT 16`)
		if err == nil {
			var extra []string
			for fbRows.Next() {
				var c string
				if fbRows.Scan(&c) == nil && !seen[c] {
					seen[c] = true
					extra = append(extra, c)
					targets = append(targets, target{c, nameMap[c], "场内ETF"})
				}
			}
			fbRows.Close()
			if len(extra) > 0 {
				ph := make([]string, len(extra))
				ea := make([]any, len(extra))
				for i, c := range extra {
					ph[i], ea[i] = "?", c
				}
				eq := fmt.Sprintf(`
					SELECT code, d, close, mult FROM (
						SELECT code, d, close, mult, ROW_NUMBER() OVER (PARTITION BY code ORDER BY d DESC) AS rn
						FROM stock_bar WHERE code IN (%s)
					) t WHERE rn <= 750 ORDER BY code, d ASC`, strings.Join(ph, ","))
				if er, err := s.duck.QueryContext(ctx, eq, ea...); err == nil {
					for er.Next() {
						var code string
						var bp barPt
						if er.Scan(&code, &bp.d, &bp.c, &bp.m) == nil {
							byCode[code] = append(byCode[code], bp)
							if bp.d > maxDateInt {
								maxDateInt = bp.d
							}
						}
					}
					er.Close()
				}
			}
		}
	}

	out := make([]SectorETFRow, 0, len(targets))
	seenCatDedupe := map[string]int{}
	for _, t := range targets {
		buf := byCode[t.code]
		n := len(buf)
		if n < 25 {
			continue
		}
		// 同一细分行业最多展示 2 只代表性 ETF，保持榜单清爽多元
		if t.cat != "场内ETF" && seenCatDedupe[t.cat] >= 2 {
			continue
		}
		seenCatDedupe[t.cat]++

		hfq := make([]float64, n)
		hfq[0] = buf[0].c
		for i := 1; i < n; i++ {
			if buf[i-1].c > 0 && buf[i].m > 0 {
				hfq[i] = hfq[i-1] * buf[i].c * buf[i].m / buf[i-1].c
			} else {
				hfq[i] = hfq[i-1]
			}
		}
		lastH := hfq[n-1]
		retOf := func(back int) *float64 {
			if n <= back || hfq[n-1-back] <= 0 {
				return nil
			}
			v := round4(lastH/hfq[n-1-back] - 1)
			return &v
		}
		var dist200 *float64
		if n >= 200 {
			sum := 0.0
			for _, v := range hfq[n-200:] {
				sum += v
			}
			if ma := sum / 200; ma > 0 {
				d := round4(lastH/ma - 1)
				dist200 = &d
			}
		}

		// 近 3 年复权价格分位 (60%) + 近 20 日涨跌幅在自身历史中的分位 (40%)
		lePrice := 0
		for _, v := range hfq {
			if v <= lastH {
				lePrice++
			}
		}
		pricePct := float64(lePrice) / float64(n) * 100.0

		momPct := pricePct
		if n > 40 {
			curR20 := lastH/hfq[n-21] - 1
			leMom, cntMom := 0, 0
			for i := 20; i < n; i++ {
				if hfq[i-20] > 0 {
					cntMom++
					if hfq[i]/hfq[i-20]-1 <= curR20 {
						leMom++
					}
				}
			}
			if cntMom > 0 {
				momPct = float64(leMom) / float64(cntMom) * 100.0
			}
		}
		temp := math.Round((0.6*pricePct+0.4*momPct)*10) / 10
		status := "warm"
		switch {
		case temp <= 22:
			status = "cold"
		case temp <= 48:
			status = "cool"
		case temp >= 78:
			status = "hot"
		}

		dispName := t.name
		if dbN := nameMap[t.code]; dbN != "" && dispName == "" {
			dispName = dbN
		}
		if dispName == "" {
			dispName = t.code
		}
		out = append(out, SectorETFRow{
			Code:      t.code,
			Name:      dispName,
			Category:  t.cat,
			Date:      intDate(buf[n-1].d),
			Close:     buf[n-1].c,
			Ret5D:     retOf(5),
			Ret20D:    retOf(20),
			Ret60D:    retOf(60),
			Ret250D:   retOf(250),
			DistMA200: dist200,
			Temp:      temp,
			Status:    status,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Temp < out[j].Temp })
	asOf := ""
	if maxDateInt > 0 {
		asOf = intDate(maxDateInt)
	}
	return out, asOf, nil
}
