package store

import (
	"context"
	"time"
)

type CorporateEvent struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Code      string `json:"code"`
	Type      string `json:"type"`
	Date      string `json:"date"`
	Title     string `json:"title"`
	Source    string `json:"source"`
	UpdatedAt string `json:"updatedAt"`
}

func (s *Store) migrateCorporateEvents() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS corporate_event (id INTEGER PRIMARY KEY AUTOINCREMENT,kind TEXT NOT NULL,code TEXT NOT NULL,event_type TEXT NOT NULL,event_date TEXT NOT NULL,title TEXT NOT NULL,source TEXT NOT NULL,updated_at TEXT NOT NULL,UNIQUE(kind,code,event_type,event_date,title))`)
	return err
}

func (s *Store) ImportCorporateEvents(ctx context.Context, events []CorporateEvent, now time.Time) error {
	_, err := s.ImportCorporateEventsCount(ctx, events, now)
	return err
}

func (s *Store) ImportCorporateEventsCount(ctx context.Context, events []CorporateEvent, now time.Time) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO corporate_event(kind,code,event_type,event_date,title,source,updated_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(kind,code,event_type,event_date,title) DO UPDATE SET source=excluded.source,updated_at=excluded.updated_at`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	imported := 0
	for _, event := range events {
		if event.Kind != SecStock && event.Kind != SecFund || event.Code == "" || event.Date == "" || event.Type == "" {
			continue
		}
		if _, err := stmt.ExecContext(ctx, event.Kind, event.Code, event.Type, event.Date, event.Title, event.Source, ts(now)); err != nil {
			return 0, err
		}
		imported++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return imported, nil
}

func (s *Store) CorporateEvents(ctx context.Context, codes map[string]string, from, to string) ([]CorporateEvent, error) {
	var out []CorporateEvent
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,code,event_type,event_date,title,source,updated_at FROM corporate_event WHERE event_date>=? AND event_date<=? ORDER BY event_date,code`, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var event CorporateEvent
		if err := rows.Scan(&event.ID, &event.Kind, &event.Code, &event.Type, &event.Date, &event.Title, &event.Source, &event.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		if len(codes) == 0 {
			out = append(out, event)
		} else if _, ok := codes[event.Kind+":"+event.Code]; ok {
			out = append(out, event)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for key, kind := range codes {
		code := key
		if len(key) > len(kind)+1 && key[:len(kind)+1] == kind+":" {
			code = key[len(kind)+1:]
		}
		dividends, err := s.CashDividendsForStock(ctx, code)
		if err != nil {
			return nil, err
		}
		for _, dividend := range dividends {
			if dividend.ExDate >= from && dividend.ExDate <= to {
				out = append(out, CorporateEvent{Kind: kind, Code: code, Type: "dividend", Date: dividend.ExDate, Title: "除权除息", Source: "local"})
			}
		}
	}
	return out, nil
}
