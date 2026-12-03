package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
)

type NewsRetention struct {
	DefaultDays      int `json:"defaultDays" yaml:"default_days"`
	ImportantDays    int `json:"importantDays" yaml:"important_days"`
	AnnouncementDays int `json:"announcementDays" yaml:"announcement_days"`
}

func DefaultNewsRetention() NewsRetention {
	return NewsRetention{DefaultDays: 7, ImportantDays: 365, AnnouncementDays: 365}
}

type NewsRecord struct {
	ds.NewsItem
	Sources []string `json:"sources"`
}

type NewsQuery struct {
	Since         int64
	Before        int64
	Limit         int
	Codes         []string
	MinImportance int
	Market        string
}

func (s *Store) migrateNews() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS news_item (
 id TEXT PRIMARY KEY, source TEXT NOT NULL, ts INTEGER NOT NULL, title TEXT NOT NULL,
 content TEXT NOT NULL, url TEXT NOT NULL, codes TEXT NOT NULL, tags TEXT NOT NULL,
 importance INTEGER NOT NULL DEFAULT 0, cluster_id TEXT NOT NULL, market TEXT NOT NULL,
 first_seen INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS news_item_ts ON news_item(ts);
CREATE INDEX IF NOT EXISTS news_item_importance ON news_item(importance);
CREATE INDEX IF NOT EXISTS news_item_cluster ON news_item(cluster_id);
CREATE TABLE IF NOT EXISTS news_code (code TEXT NOT NULL, id TEXT NOT NULL, ts INTEGER NOT NULL, PRIMARY KEY(code,id));
CREATE INDEX IF NOT EXISTS news_code_ts ON news_code(code,ts);`)
	return err
}

func (s *Store) SaveNews(ctx context.Context, items []ds.NewsItem) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n := 0
	for _, item := range items {
		if item.ID == "" || item.Source == "" || item.TS <= 0 {
			continue
		}
		item.Title = trimNewsText(item.Title, 4000)
		item.Content = trimNewsText(item.Content, 4000)
		item.URL = safeNewsURL(item.URL)
		if item.Market == "" {
			item.Market = "global"
		}
		if item.FirstSeen == 0 {
			item.FirstSeen = item.TS
		}
		codes, _ := json.Marshal(uniqueStrings(item.Codes))
		tags, _ := json.Marshal(uniqueStrings(item.Tags))
		_, err = tx.ExecContext(ctx, `INSERT INTO news_item(id,source,ts,title,content,url,codes,tags,importance,cluster_id,market,first_seen)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET ts=excluded.ts,title=excluded.title,content=excluded.content,url=excluded.url,codes=excluded.codes,tags=excluded.tags,importance=excluded.importance,cluster_id=excluded.cluster_id,market=excluded.market`,
			item.ID, item.Source, item.TS, item.Title, item.Content, item.URL, string(codes), string(tags), clampImportance(item.Importance), item.ClusterID, item.Market, item.FirstSeen)
		if err != nil {
			return n, err
		}
		for _, code := range uniqueStrings(item.Codes) {
			if _, err = tx.ExecContext(ctx, `INSERT INTO news_code(code,id,ts) VALUES(?,?,?) ON CONFLICT(code,id) DO UPDATE SET ts=excluded.ts`, code, item.ID, item.TS); err != nil {
				return n, err
			}
		}
		n++
	}
	return n, tx.Commit()
}

func (s *Store) News(ctx context.Context, q NewsQuery) ([]NewsRecord, error) {
	if q.Limit <= 0 || q.Limit > 500 {
		q.Limit = 50
	}
	where := []string{"1=1"}
	args := []any{}
	if q.Since > 0 {
		where = append(where, "n.ts>=?")
		args = append(args, q.Since)
	}
	if q.Before > 0 {
		where = append(where, "n.ts<?")
		args = append(args, q.Before)
	}
	if q.MinImportance > 0 {
		where = append(where, "n.importance>=?")
		args = append(args, q.MinImportance)
	}
	if q.Market != "" {
		where = append(where, "n.market=?")
		args = append(args, q.Market)
	}
	if len(q.Codes) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(q.Codes)), ",")
		where = append(where, "EXISTS (SELECT 1 FROM news_code c WHERE c.id=n.id AND c.code IN ("+ph+"))")
		for _, code := range q.Codes {
			args = append(args, code)
		}
	}
	args = append(args, q.Limit)
	rows, err := s.db.QueryContext(ctx, `SELECT n.id,n.source,n.ts,n.title,n.content,n.url,n.codes,n.tags,n.importance,n.cluster_id,n.market,n.first_seen
FROM news_item n WHERE `+strings.Join(where, " AND ")+` ORDER BY n.ts DESC,n.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NewsRecord{}
	for rows.Next() {
		var item ds.NewsItem
		var codes, tags string
		if err := rows.Scan(&item.ID, &item.Source, &item.TS, &item.Title, &item.Content, &item.URL, &codes, &tags, &item.Importance, &item.ClusterID, &item.Market, &item.FirstSeen); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(codes), &item.Codes)
		_ = json.Unmarshal([]byte(tags), &item.Tags)
		out = append(out, NewsRecord{NewsItem: item})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Fill cluster source lists in one pass after the page query.
	for i := range out {
		rows2, err := s.db.QueryContext(ctx, `SELECT DISTINCT source FROM news_item WHERE cluster_id=? ORDER BY source`, out[i].ClusterID)
		if err != nil {
			return nil, err
		}
		for rows2.Next() {
			var source string
			if err := rows2.Scan(&source); err != nil {
				rows2.Close()
				return nil, err
			}
			out[i].Sources = append(out[i].Sources, source)
		}
		rows2.Close()
	}
	return out, nil
}

func (s *Store) SecurityNews(ctx context.Context, code string, limit int) ([]NewsRecord, error) {
	return s.News(ctx, NewsQuery{Codes: []string{code}, Limit: limit})
}

func (s *Store) CleanupNews(ctx context.Context, now time.Time, retention NewsRetention, batch int) (int64, error) {
	if retention.DefaultDays <= 0 {
		retention = DefaultNewsRetention()
	}
	if batch <= 0 {
		batch = 500
	}
	cutoff := now.UnixMilli() - int64(retention.DefaultDays)*24*60*60*1000
	importantCutoff := now.UnixMilli() - int64(maxInt(retention.ImportantDays, retention.DefaultDays))*24*60*60*1000
	announcementCutoff := now.UnixMilli() - int64(maxInt(retention.AnnouncementDays, retention.DefaultDays))*24*60*60*1000
	var total int64
	for {
		res, err := s.db.ExecContext(ctx, `DELETE FROM news_item WHERE id IN (SELECT n.id FROM news_item n
WHERE (n.source IN ('eastmoney_notice','okx_announce') AND n.ts<?)
   OR (n.importance>=2 AND n.ts<?)
   OR (n.importance<2 AND n.source NOT IN ('eastmoney_notice','okx_announce') AND n.ts<?
       AND NOT EXISTS (SELECT 1 FROM news_code c JOIN stock_watch w ON w.code=c.code WHERE c.id=n.id)) LIMIT ?)`, announcementCutoff, importantCutoff, cutoff, batch)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
		if n < int64(batch) {
			return total, nil
		}
	}
}

func trimNewsText(value string, max int) string {
	value = strings.TrimSpace(value)
	if len(value) > max {
		return value[:max]
	}
	return value
}
func safeNewsURL(value string) string {
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}
	return ""
}
func clampImportance(v int) int {
	if v < 0 {
		return 0
	}
	if v > 3 {
		return 3
	}
	return v
}
func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
