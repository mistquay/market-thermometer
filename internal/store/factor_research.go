package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"sort"
	"time"
)

type FactorResearch struct {
	AsOf    string                 `json:"asOf"`
	From    string                 `json:"from"`
	To      string                 `json:"to"`
	Samples int                    `json:"samples"`
	Factors []FactorResearchFactor `json:"factors"`
}
type FactorResearchFactor struct {
	Key         string    `json:"key"`
	Label       string    `json:"label"`
	Months      int       `json:"months"`
	RankIC      float64   `json:"rankIc"`
	IR          float64   `json:"ir"`
	Turnover    float64   `json:"turnover"`
	Quintiles   []float64 `json:"quintiles"`
	Decay       []float64 `json:"decay"`
	SampleCount int       `json:"sampleCount"`
}
type factorResearchRow struct {
	date, code string
	close      float64
	values     [7]sql.NullFloat64
	fwd        [12]sql.NullFloat64
}

// FactorResearchMonthly computes monthly cross-sectional Rank IC and quintile portfolios.
// Fundamental observations are selected with published_at < observation date.
func (s *Store) FactorResearchMonthly(ctx context.Context, from, to string) (FactorResearch, error) {
	if from == "" {
		from = "2015-01-01"
	}
	if to == "" {
		to = time.Now().Format(time.DateOnly)
	}
	key := "v3|" + from + "|" + to
	if _, err := s.duck.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS factor_research_cache(cache_key VARCHAR PRIMARY KEY, payload VARCHAR, created_at TIMESTAMP)`); err != nil {
		return FactorResearch{}, err
	}
	var cached string
	if err := s.duck.QueryRowContext(ctx, `SELECT payload FROM factor_research_cache WHERE cache_key=?`, key).Scan(&cached); err == nil {
		var out FactorResearch
		if json.Unmarshal([]byte(cached), &out) == nil {
			return out, nil
		}
	}
	query := `WITH daily0 AS (
		SELECT code,d,close,
			LAG(close,20) OVER (PARTITION BY code ORDER BY d) mom20,
			LAG(close,60) OVER (PARTITION BY code ORDER BY d) mom60,
			LAG(close) OVER (PARTITION BY code ORDER BY d) previous_close,
			LEAD(close,20) OVER (PARTITION BY code ORDER BY d) f20,
			LEAD(close,40) OVER (PARTITION BY code ORDER BY d) f40,
			LEAD(close,60) OVER (PARTITION BY code ORDER BY d) f60,
			LEAD(close,80) OVER (PARTITION BY code ORDER BY d) f80,
			LEAD(close,100) OVER (PARTITION BY code ORDER BY d) f100,
			LEAD(close,120) OVER (PARTITION BY code ORDER BY d) f120,
			LEAD(close,140) OVER (PARTITION BY code ORDER BY d) f140,
			LEAD(close,160) OVER (PARTITION BY code ORDER BY d) f160,
			LEAD(close,180) OVER (PARTITION BY code ORDER BY d) f180,
			LEAD(close,200) OVER (PARTITION BY code ORDER BY d) f200,
			LEAD(close,220) OVER (PARTITION BY code ORDER BY d) f220,
			LEAD(close,240) OVER (PARTITION BY code ORDER BY d) f240
		FROM stock_bar WHERE d BETWEEN ? AND ? AND close>0
	), daily AS (
		SELECT *, CASE WHEN previous_close>0 THEN close/previous_close-1 ELSE NULL END daily_return,
			STDDEV_SAMP(CASE WHEN previous_close>0 THEN close/previous_close-1 ELSE NULL END)
				OVER (PARTITION BY code ORDER BY d ROWS BETWEEN 19 PRECEDING AND CURRENT ROW) * SQRT(252) low_vol
		FROM daily0
	), month_end AS (
		SELECT SUBSTR(CAST(d AS VARCHAR),1,6) month_key, MAX(d) d FROM daily GROUP BY 1
	), m AS (
		SELECT daily.* FROM daily JOIN month_end ON month_end.d=daily.d
	)
	SELECT m.code, CAST(m.d AS VARCHAR), m.close,
		e.pe_ttm, e.pb, f.roe, f.div_yield_ttm, f.net_profit_yoy, m.low_vol,
		m.mom20, m.mom60,
		m.f20,m.f40,m.f60,m.f80,m.f100,m.f120,m.f140,m.f160,m.f180,m.f200,m.f220,m.f240
	FROM m LEFT JOIN stock_daily_ext e ON e.code=m.code AND e.d=m.d
	LEFT JOIN stock_fundamental f ON f.code=m.code AND f.published_at=(SELECT MAX(f2.published_at) FROM stock_fundamental f2 WHERE f2.code=m.code AND SUBSTR(f2.published_at,1,10) < STRFTIME(STRPTIME(CAST(m.d AS VARCHAR), '%Y%m%d'), '%Y-%m-%d'))`
	rows, err := s.duck.QueryContext(ctx, query, dateInt(from)-10000, dateInt(to))
	if err != nil {
		return FactorResearch{}, err
	}
	defer rows.Close()
	var all []factorResearchRow
	for rows.Next() {
		var r factorResearchRow
		var mom20, mom60 sql.NullFloat64
		if err := rows.Scan(&r.code, &r.date, &r.close, &r.values[0], &r.values[1], &r.values[2], &r.values[3], &r.values[4], &r.values[5], &mom20, &mom60, &r.fwd[0], &r.fwd[1], &r.fwd[2], &r.fwd[3], &r.fwd[4], &r.fwd[5], &r.fwd[6], &r.fwd[7], &r.fwd[8], &r.fwd[9], &r.fwd[10], &r.fwd[11]); err != nil {
			return FactorResearch{}, err
		}
		if mom20.Valid && mom60.Valid {
			if mom20.Float64 > 0 && mom60.Float64 > 0 {
				r.values[6] = sql.NullFloat64{Float64: ((r.close/mom20.Float64 - 1) + (r.close/mom60.Float64 - 1)) / 2, Valid: true}
			}
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return FactorResearch{}, err
	}
	byMonth := map[string][]factorResearchRow{}
	for _, r := range all {
		if len(r.date) >= 6 {
			byMonth[r.date[:6]] = append(byMonth[r.date[:6]], r)
		}
	}
	keys := []string{"value", "pb", "quality", "dividend", "growth", "lowVol", "momentum"}
	labels := []string{"价值", "PB", "质量", "红利", "成长", "低波", "动量"}
	out := FactorResearch{From: from, To: to, Samples: len(all), Factors: make([]FactorResearchFactor, len(keys))}
	for i, label := range labels {
		out.Factors[i] = FactorResearchFactor{Key: keys[i], Label: label, Quintiles: make([]float64, 5), Decay: make([]float64, 12)}
	}
	months := make([]string, 0, len(byMonth))
	for month := range byMonth {
		months = append(months, month)
	}
	sort.Strings(months)
	previousTop := make([]map[string]bool, len(keys))
	turnoverPeriods := make([]int, len(keys))
	decayMonths := make([][12]int, len(keys))
	for _, month := range months {
		monthRows := byMonth[month]
		for fi := range keys {
			items := make([]factorItem, 0, len(monthRows))
			for _, row := range monthRows {
				if !row.values[fi].Valid || math.IsNaN(row.values[fi].Float64) || row.close <= 0 {
					continue
				}
				if (fi == 0 || fi == 1) && row.values[fi].Float64 <= 0 {
					continue
				}
				if !row.fwd[0].Valid {
					continue
				}
				var returns [12]sql.NullFloat64
				for m := range returns {
					if row.fwd[m].Valid && row.fwd[m].Float64 > 0 {
						returns[m] = sql.NullFloat64{Float64: row.fwd[m].Float64/row.close - 1, Valid: true}
					}
				}
				items = append(items, factorItem{code: row.code, value: row.values[fi].Float64, returns: returns})
			}
			out.Factors[fi].SampleCount += len(items)
			if len(items) < 10 {
				continue
			}
			sort.Slice(items, func(a, b int) bool { return items[a].value < items[b].value })
			ranks := make([]float64, len(items))
			for n := range items {
				ranks[n] = float64(n) / float64(len(items)-1)
			}
			ic := rankCorrelation(items)
			out.Factors[fi].RankIC += ic
			out.Factors[fi].IR += ic * ic
			out.Factors[fi].Months++
			top := make(map[string]bool)
			loTop := 4 * len(items) / 5
			for _, item := range items[loTop:] {
				top[item.code] = true
			}
			if previousTop[fi] != nil {
				out.Factors[fi].Turnover += turnoverRate(previousTop[fi], top)
				turnoverPeriods[fi]++
			}
			previousTop[fi] = top
			for q := 0; q < 5; q++ {
				lo, hi := q*len(items)/5, (q+1)*len(items)/5
				if hi <= lo {
					continue
				}
				sum := 0.0
				for _, item := range items[lo:hi] {
					sum += item.returns[0].Float64
				}
				out.Factors[fi].Quintiles[q] += sum / float64(hi-lo)
			}
			for m := 0; m < 12; m++ {
				if n := validReturnCount(items, m); n >= 2 {
					out.Factors[fi].Decay[m] += rankCorrelationAt(items, m)
					decayMonths[fi][m]++
				}
			}
		}
	}
	for i := range out.Factors {
		f := &out.Factors[i]
		if f.Months > 0 {
			f.RankIC /= float64(f.Months)
			f.IR = f.RankIC / math.Sqrt(maxFloat(f.IR/float64(f.Months)-f.RankIC*f.RankIC, 1e-12))
			if turnoverPeriods[i] > 0 {
				f.Turnover /= float64(turnoverPeriods[i])
			}
			for q := range f.Quintiles {
				f.Quintiles[q] /= float64(f.Months)
			}
			for m := range f.Decay {
				if decayMonths[i][m] > 0 {
					f.Decay[m] /= float64(decayMonths[i][m])
				}
			}
		}
	}
	encoded, _ := json.Marshal(out)
	_, _ = s.duck.ExecContext(ctx, `INSERT INTO factor_research_cache(cache_key,payload,created_at) VALUES(?,?,current_timestamp) ON CONFLICT(cache_key) DO UPDATE SET payload=excluded.payload,created_at=excluded.created_at`, key, encoded)
	return out, nil
}

type factorItem struct {
	code    string
	value   float64
	returns [12]sql.NullFloat64
}

func rankCorrelation(items []factorItem) float64 {
	return rankCorrelationAt(items, 0)
}

func rankCorrelationAt(items []factorItem, horizon int) float64 {
	if horizon < 0 || horizon >= 12 {
		return 0
	}
	valid := make([]factorItem, 0, len(items))
	for _, item := range items {
		if item.returns[horizon].Valid {
			valid = append(valid, item)
		}
	}
	items = valid
	n := len(items)
	if n < 2 {
		return 0
	}
	ys := make([]float64, n)
	for i, item := range items {
		ys[i] = item.returns[horizon].Float64
	}
	sorted := append([]float64(nil), ys...)
	sort.Float64s(sorted)
	sum := 0.0
	for i, y := range ys {
		rank := sort.SearchFloat64s(sorted, y)
		d := float64(i - rank)
		sum += d * d
	}
	return 1 - 6*sum/(float64(n)*(float64(n*n)-1))
}

func validReturnCount(items []factorItem, horizon int) int {
	n := 0
	for _, item := range items {
		if item.returns[horizon].Valid {
			n++
		}
	}
	return n
}

func turnoverRate(previous, current map[string]bool) float64 {
	if len(current) == 0 {
		return 0
	}
	changed := 0
	for code := range previous {
		if !current[code] {
			changed++
		}
	}
	for code := range current {
		if !previous[code] {
			changed++
		}
	}
	return float64(changed) / float64(2*len(current))
}
func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
