package store

import (
	"context"
	"database/sql"
	"math"
	"sort"
	"time"
)

type factorRankInput struct {
	read         func(ScreenerRow) *float64
	inverse      bool
	positiveOnly bool
	nonnegative  bool
}

var factorRankFactors = [][]factorRankInput{
	{{read: func(r ScreenerRow) *float64 { return r.PETTM }, inverse: true, positiveOnly: true}, {read: func(r ScreenerRow) *float64 { return r.PB }, inverse: true, positiveOnly: true}},
	{{read: func(r ScreenerRow) *float64 { return r.ROE }}, {read: func(r ScreenerRow) *float64 { return r.DebtRatio }, inverse: true, nonnegative: true}},
	{{read: func(r ScreenerRow) *float64 { return r.DivYieldTTM }, nonnegative: true}},
	{{read: func(r ScreenerRow) *float64 { return r.ProfitYoY }}},
	{{read: func(r ScreenerRow) *float64 { return r.Ret20 }}, {read: func(r ScreenerRow) *float64 { return r.Ret60 }}},
	{{read: func(r ScreenerRow) *float64 { return r.Vol20 }, inverse: true, nonnegative: true}},
}

func factorRankValue(input factorRankInput, row ScreenerRow) (float64, bool) {
	value := input.read(row)
	if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) || (input.positiveOnly && *value <= 0) || (input.nonnegative && *value < 0) {
		return 0, false
	}
	return *value, true
}

// factorCompositeRanks uses the same six cross-sectional inputs as D4 and equal weights.
// Missing or single-valued inputs receive the neutral score 50.
func factorCompositeRanks(rows []ScreenerRow) map[string]float64 {
	scores := make([]float64, len(rows))
	for _, inputs := range factorRankFactors {
		factorScores := make([]float64, len(rows))
		for _, input := range inputs {
			values := make([]float64, 0, len(rows))
			for _, row := range rows {
				if value, ok := factorRankValue(input, row); ok {
					values = append(values, value)
				}
			}
			sort.Float64s(values)
			for i, row := range rows {
				score := 50.0
				if value, ok := factorRankValue(input, row); ok && len(values) > 1 {
					lower := sort.SearchFloat64s(values, value)
					upper := sort.Search(len(values), func(index int) bool { return values[index] > value })
					score = 100 * float64(lower+upper-1) / (2 * float64(len(values)-1))
					if input.inverse {
						score = 100 - score
					}
				}
				factorScores[i] += score
			}
		}
		for i := range scores {
			scores[i] += factorScores[i] / float64(len(inputs))
		}
	}
	out := make(map[string]float64, len(rows))
	for i, row := range rows {
		out[row.Code] = math.Round((scores[i]/float64(len(factorRankFactors)))*10000) / 10000
	}
	return out
}

// SaveFactorRanks writes one daily cross-section and retains the latest 30 calendar days.
func (s *Store) SaveFactorRanks(ctx context.Context, asOf string, ranks map[string]float64) error {
	date, err := time.Parse(time.DateOnly, asOf)
	if err != nil {
		return err
	}
	cutoff := date.AddDate(0, 0, -29).Format(time.DateOnly)
	s.duckWriteMu.Lock()
	defer s.duckWriteMu.Unlock()
	tx, err := s.duck.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM factor_rank_daily WHERE as_of < ?`, cutoff); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO factor_rank_daily(as_of,code,rank) VALUES(?,?,?) ON CONFLICT(as_of,code) DO UPDATE SET rank=excluded.rank`)
	if err != nil {
		return err
	}
	codes := make([]string, 0, len(ranks))
	for code := range ranks {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		if _, err := stmt.ExecContext(ctx, asOf, code, ranks[code]); err != nil {
			stmt.Close()
			return err
		}
	}
	if err := stmt.Close(); err != nil {
		return err
	}
	return tx.Commit()
}

// BuildFactorRanks computes and stores the full-market rank after a completed stock sync.
func (s *Store) BuildFactorRanks(ctx context.Context, asOf string) (int, error) {
	rows, actual, err := s.BuildScreenerSnapshotAt(ctx, asOf)
	if err != nil {
		return 0, err
	}
	if actual != asOf || len(rows) == 0 {
		return 0, nil
	}
	ranks := factorCompositeRanks(rows)
	if err := s.SaveFactorRanks(ctx, asOf, ranks); err != nil {
		return 0, err
	}
	return len(ranks), nil
}

// StockFactorRank returns a rank only for the requested completed cross-section date.
func (s *Store) StockFactorRank(ctx context.Context, code string, date time.Time) (*float64, error) {
	var rank sql.NullFloat64
	err := s.duck.QueryRowContext(ctx, `SELECT rank FROM factor_rank_daily WHERE code=? AND as_of=?`, code, date.Format(time.DateOnly)).Scan(&rank)
	if err != nil || !rank.Valid {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &rank.Float64, nil
}
