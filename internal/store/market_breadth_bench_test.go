package store

import (
	"path/filepath"
	"testing"
)

func BenchmarkMarketBreadth(b *testing.B) {
	s, err := Open(filepath.Join(b.TempDir(), "breadth.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = s.Close() })
	ctx := b.Context()
	if _, err := s.duck.ExecContext(ctx, `INSERT INTO stock_bar(code,d,close,mult,source)
	SELECT concat(prefix,lpad(cast(i AS VARCHAR),3,'0')),
	       cast(strftime(DATE '2025-01-01'+cast(j AS INTEGER),'%Y%m%d') AS INTEGER),
	       10+i/100.0+j/100.0+sin((i+j)/13.0),
	       CASE WHEN (i+j)%113=0 THEN 1.01 ELSE 1.0 END, 'benchmark'
	FROM (VALUES ('000'),('001'),('002'),('300'),('600')) AS markets(prefix)
	CROSS JOIN range(1000) AS symbols(i) CROSS JOIN range(250) AS sessions(j)`); err != nil {
		b.Fatal(err)
	}
	if _, err := s.duck.ExecContext(ctx, `CHECKPOINT`); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		result, err := s.MarketBreadthDetail(ctx, "2025-09-07")
		if err != nil || result.StockCount != 5000 || result.ComparedCount != 5000 || result.MovingAverage[2].Coverage != 5000 {
			b.Fatalf("invalid breadth fixture: stocks=%d compared=%d err=%v", result.StockCount, result.ComparedCount, err)
		}
	}
}
