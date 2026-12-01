package store

import (
	"context"
	"encoding/json"
	"time"
)

type ResearchBriefSection struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}

type ResearchBrief struct {
	Date      string                 `json:"date"`
	Sections  []ResearchBriefSection `json:"sections"`
	Narrative string                 `json:"narrative,omitempty"`
	ModelUsed bool                   `json:"modelUsed"`
	CreatedAt string                 `json:"createdAt"`
}

func (s *Store) migrateResearchBriefs() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS research_brief (
		trade_date TEXT PRIMARY KEY, sections_json TEXT NOT NULL, narrative TEXT NOT NULL DEFAULT '',
		model_used INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL
	)`)
	return err
}

func (s *Store) SaveResearchBrief(ctx context.Context, brief *ResearchBrief, now time.Time) error {
	if _, err := time.Parse(time.DateOnly, brief.Date); err != nil {
		return err
	}
	sections, err := json.Marshal(brief.Sections)
	if err != nil {
		return err
	}
	brief.CreatedAt = ts(now)
	_, err = s.db.ExecContext(ctx, `INSERT INTO research_brief(trade_date,sections_json,narrative,model_used,created_at) VALUES(?,?,?,?,?)
		ON CONFLICT(trade_date) DO UPDATE SET sections_json=excluded.sections_json,narrative=excluded.narrative,
		model_used=excluded.model_used,created_at=excluded.created_at`, brief.Date, string(sections), brief.Narrative, brief.ModelUsed, brief.CreatedAt)
	return err
}

const researchBriefColumns = `trade_date,sections_json,narrative,model_used,created_at`

func scanResearchBrief(row scanner) (ResearchBrief, error) {
	var b ResearchBrief
	var sections string
	if err := row.Scan(&b.Date, &sections, &b.Narrative, &b.ModelUsed, &b.CreatedAt); err != nil {
		return b, err
	}
	return b, json.Unmarshal([]byte(sections), &b.Sections)
}

func (s *Store) ResearchBriefForDate(ctx context.Context, date string) (ResearchBrief, error) {
	return scanResearchBrief(s.db.QueryRowContext(ctx, `SELECT `+researchBriefColumns+` FROM research_brief WHERE trade_date=?`, date))
}

func (s *Store) ResearchBriefs(ctx context.Context, limit int) ([]ResearchBrief, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+researchBriefColumns+` FROM research_brief ORDER BY trade_date DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ResearchBrief{}
	for rows.Next() {
		brief, err := scanResearchBrief(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, brief)
	}
	return out, rows.Err()
}
