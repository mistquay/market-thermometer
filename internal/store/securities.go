package store

import (
	"context"
	"strings"
	"time"
)

const securitySchema = `
CREATE TABLE IF NOT EXISTS security_name (code TEXT PRIMARY KEY, name TEXT NOT NULL, updated_at TEXT NOT NULL) WITHOUT ROWID;
`

func (s *Store) migrateSecurities() error {
	_, err := s.db.Exec(securitySchema)
	return err
}

const (
	SecStock = "stock"
	SecFund  = "fund"
	SecOFund = "ofund"
)

func (s *Store) SaveNames(ctx context.Context, names map[string]string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	st, err := tx.PrepareContext(ctx, `INSERT INTO security_name(code,name,updated_at) VALUES(?,?,?)
		ON CONFLICT(code) DO UPDATE SET name=excluded.name, updated_at=excluded.updated_at`)
	if err != nil {
		return err
	}
	defer st.Close()
	for c, n := range names {
		if _, err := st.ExecContext(ctx, c, n, ts(now)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) NameCount(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM security_name`).Scan(&n)
	return n, err
}

type Security struct {
	Code     string `json:"code"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Type     string `json:"type,omitempty"`
	HasData  bool   `json:"hasData"`
	Delisted bool   `json:"delisted,omitempty"`
}

func (s *Store) SearchSecurities(ctx context.Context, q string, limit int) ([]Security, error) {
	q = strings.TrimSpace(q)
	out := []Security{}
	if q == "" {
		return out, nil
	}
	hasFundNAV := map[string]bool{}
	if navRows, err := s.duck.QueryContext(ctx, `SELECT DISTINCT code FROM fund_nav`); err == nil {
		for navRows.Next() {
			var c string
			if navRows.Scan(&c) == nil {
				hasFundNAV[c] = true
			}
		}
		navRows.Close()
	}

	like := "%" + strings.NewReplacer("%", "", "_", "").Replace(q) + "%"
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.code, l.kind, COALESCE(n.name,''), '', l.last_date IS NOT NULL, l.delisted
		  FROM stock_list l LEFT JOIN security_name n ON n.code=l.code
		 WHERE l.code LIKE ? OR n.name LIKE ?
		UNION ALL
		SELECT f.code, 'ofund', f.name, COALESCE(f.type,''), 0, 0
		  FROM fund_info f
		 WHERE f.code LIKE ? OR f.name LIKE ?
		 ORDER BY 1, 2 LIMIT ?`, q+"%", like, q+"%", like, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var x Security
		if err := rows.Scan(&x.Code, &x.Kind, &x.Name, &x.Type, &x.HasData, &x.Delisted); err != nil {
			return nil, err
		}
		if x.Kind == SecOFund {
			x.HasData = hasFundNAV[x.Code]
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) SecurityNames(ctx context.Context, items []Security) (map[string]string, error) {
	out := map[string]string{}
	for _, it := range items {
		var name string
		q := `SELECT name FROM security_name WHERE code=?`
		if it.Kind == SecOFund {
			q = `SELECT name FROM fund_info WHERE code=?`
		}
		if err := s.db.QueryRowContext(ctx, q, it.Code).Scan(&name); err == nil {
			out[it.Kind+":"+it.Code] = name
		}
	}
	return out, nil
}
