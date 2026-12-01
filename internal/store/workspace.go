package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/engine"
)

const WorkspaceVersion = 1

var WorkspaceGroups = []string{"strategies", "rotations", "params", "portfolios", "watchlist", "presets", "alerts", "notes"}

type WorkspaceBackup struct {
	SchemaVersion int                  `json:"schemaVersion"`
	ExportedAt    string               `json:"exportedAt,omitempty"`
	Strategies    []WorkspaceStrategy  `json:"strategies"`
	Rotations     []WorkspaceStrategy  `json:"rotations"`
	Params        []WorkspaceParams    `json:"params"`
	Portfolios    []WorkspacePortfolio `json:"portfolios"`
	Watchlist     []WorkspaceWatch     `json:"watchlist"`
	Presets       []WorkspacePreset    `json:"presets"`
	Alerts        []WorkspaceAlert     `json:"alerts"`
	Notes         []WorkspaceNote      `json:"notes"`
}

type WorkspaceStrategy struct {
	Name         string              `json:"name"`
	Description  string              `json:"description"`
	Spec         backtest.CustomSpec `json:"spec"`
	WatchEnabled bool                `json:"watchEnabled"`
}

type WorkspaceParams struct {
	Name   string        `json:"name"`
	Params engine.Params `json:"params"`
}

type WorkspacePortfolio struct {
	Ref   string          `json:"ref"`
	Name  string          `json:"name"`
	Note  string          `json:"note"`
	Start string          `json:"start"`
	Items []PortfolioItem `json:"items"`
}

type WorkspaceWatch struct {
	Kind string `json:"kind"`
	Code string `json:"code"`
}

type WorkspacePreset struct {
	Name    string                     `json:"name"`
	Filters map[string]json.RawMessage `json:"filters"`
}

type WorkspaceAlert struct {
	Kind        string  `json:"kind"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Metric      string  `json:"metric"`
	Op          string  `json:"op"`
	Threshold   float64 `json:"threshold"`
	CooldownMin int     `json:"cooldownMin"`
	Enabled     bool    `json:"enabled"`
	Note        string  `json:"note"`
}

type WorkspaceNote struct {
	Target       string `json:"target"`
	PortfolioRef string `json:"portfolioRef,omitempty"`
	Title        string `json:"title"`
	Content      string `json:"content"`
	Tags         string `json:"tags"`
	CreatedAt    string `json:"createdAt,omitempty"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
}

var workspacePluginID = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)
var workspaceFilterKeys = strings.Fields(`kind q asOf roeMin divYieldMin profitYoYMin debtRatioMax vol20Max peMin peMax pbMin pbMax pePctMax pbPctMax mvMin mvMax amtMin aboveMa200 watched ret20Min ret20Max sort desc limit`)

func workspaceSensitiveKey(key string) bool {
	plain := strings.NewReplacer("_", "", "-", "", " ", "", ".", "").Replace(strings.ToLower(key))
	for _, word := range []string{"password", "passwd", "secret", "token", "webhook", "command", "apikey", "credential"} {
		if strings.Contains(plain, word) {
			return true
		}
	}
	return false
}

func workspaceRows[T any](ctx context.Context, tx *sql.Tx, query string, scan func(scanner) (T, error), args ...any) ([]T, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, rows.Err()
}

func workspacePortfolioItems(ctx context.Context, tx *sql.Tx, id int64) ([]PortfolioItem, error) {
	return workspaceRows(ctx, tx, `SELECT kind,code,weight FROM portfolio_item WHERE portfolio_id=? ORDER BY kind,code`, func(row scanner) (PortfolioItem, error) {
		var p PortfolioItem
		err := row.Scan(&p.Kind, &p.Code, &p.Weight)
		return p, err
	}, id)
}

// ExportWorkspace selects only portable research data, from one consistent SQLite snapshot.
func (s *Store) ExportWorkspace(ctx context.Context, now time.Time) (WorkspaceBackup, error) {
	out := WorkspaceBackup{SchemaVersion: WorkspaceVersion, ExportedAt: ts(now), Strategies: []WorkspaceStrategy{}, Rotations: []WorkspaceStrategy{}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	strategies, err := workspaceRows(ctx, tx, `SELECT name,description,spec_json,watch_enabled FROM custom_strategy ORDER BY id`, func(row scanner) (WorkspaceStrategy, error) {
		var v WorkspaceStrategy
		var raw string
		if err := row.Scan(&v.Name, &v.Description, &raw, &v.WatchEnabled); err != nil {
			return v, err
		}
		if err := json.Unmarshal([]byte(raw), &v.Spec); err != nil {
			return v, err
		}
		if v.Spec.Plugin != "" && !workspacePluginID.MatchString(v.Spec.Plugin) {
			v.Spec.Plugin = ""
		}
		for key := range v.Spec.PluginSettings {
			if workspaceSensitiveKey(key) || !workspacePluginID.MatchString(strings.ToLower(key)) {
				delete(v.Spec.PluginSettings, key)
			}
		}
		return v, nil
	})
	if err != nil {
		return out, err
	}
	for _, item := range strategies {
		if item.Spec.Rotation != nil {
			out.Rotations = append(out.Rotations, item)
		} else {
			out.Strategies = append(out.Strategies, item)
		}
	}
	out.Params, err = workspaceRows(ctx, tx, `SELECT coalesce(name,''),params_json FROM param_set ORDER BY version`, func(row scanner) (WorkspaceParams, error) {
		var v WorkspaceParams
		var raw string
		if err := row.Scan(&v.Name, &raw); err != nil {
			return v, err
		}
		v.Params = engine.DefaultParams()
		return v, json.Unmarshal([]byte(raw), &v.Params)
	})
	if err != nil {
		return out, err
	}
	out.Portfolios, err = workspaceRows(ctx, tx, `SELECT id,name,note,start_date FROM portfolio ORDER BY id`, func(row scanner) (WorkspacePortfolio, error) {
		var v WorkspacePortfolio
		var id int64
		err := row.Scan(&id, &v.Name, &v.Note, &v.Start)
		v.Ref = strconv.FormatInt(id, 10)
		return v, err
	})
	if err != nil {
		return out, err
	}
	refs := map[string]bool{}
	for i := range out.Portfolios {
		p := &out.Portfolios[i]
		refs[p.Ref] = true
		id, _ := strconv.ParseInt(p.Ref, 10, 64)
		if p.Items, err = workspacePortfolioItems(ctx, tx, id); err != nil {
			return out, err
		}
	}
	out.Watchlist, err = workspaceRows(ctx, tx, `SELECT kind,code FROM stock_watch UNION SELECT 'ofund',code FROM fund_watch ORDER BY 1,2`, func(row scanner) (WorkspaceWatch, error) {
		var v WorkspaceWatch
		err := row.Scan(&v.Kind, &v.Code)
		return v, err
	})
	if err != nil {
		return out, err
	}
	out.Presets, err = workspaceRows(ctx, tx, `SELECT name,filters_json FROM screener_preset ORDER BY id`, func(row scanner) (WorkspacePreset, error) {
		var v WorkspacePreset
		var raw string
		if err := row.Scan(&v.Name, &raw); err != nil {
			return v, err
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal([]byte(raw), &fields)
		v.Filters = cleanWorkspaceFilters(fields)
		return v, nil
	})
	if err != nil {
		return out, err
	}
	out.Alerts, err = workspaceRows(ctx, tx, `SELECT kind,code,name,metric,op,threshold,cooldown_min,enabled,note FROM price_alert ORDER BY id`, func(row scanner) (WorkspaceAlert, error) {
		var v WorkspaceAlert
		err := row.Scan(&v.Kind, &v.Code, &v.Name, &v.Metric, &v.Op, &v.Threshold, &v.CooldownMin, &v.Enabled, &v.Note)
		return v, err
	})
	if err != nil {
		return out, err
	}
	out.Notes, err = workspaceRows(ctx, tx, `SELECT target,title,content,tags,created_at,updated_at FROM research_note ORDER BY id`, func(row scanner) (WorkspaceNote, error) {
		var v WorkspaceNote
		if err := row.Scan(&v.Target, &v.Title, &v.Content, &v.Tags, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return v, err
		}
		if id, ok := strings.CutPrefix(v.Target, "portfolio:"); ok {
			v.Target = "general"
			if refs[id] {
				v.PortfolioRef = id
			}
		}
		return v, nil
	})
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func cleanWorkspaceFilters(fields map[string]json.RawMessage) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for _, key := range workspaceFilterKeys {
		raw, exists := fields[key]
		if !exists {
			continue
		}
		if key == "watched" {
			var value *bool
			if json.Unmarshal(raw, &value) == nil && value != nil {
				out[key] = raw
			}
		} else if key == "limit" {
			var value *int
			if json.Unmarshal(raw, &value) == nil && value != nil {
				out[key] = raw
			}
		} else {
			var value *string
			if json.Unmarshal(raw, &value) == nil && value != nil {
				out[key] = raw
			}
		}
	}
	return out
}
