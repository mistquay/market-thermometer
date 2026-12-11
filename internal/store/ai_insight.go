package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// v4 P2：AI 解读缓存与审计（ai_insight，只在 mt.db）。
// 只追加：每次调模型（成功、核对作废或失败）记一行，存模型名、token 数与当时被引用的事实快照，不存密钥与提示词；
// 每次写入时顺手清理 30 天前的行。规则版不入库（同一份事实包随时可重算）。
// ai_insight_limit 存按 kind 的每日上限（设置页可调，未设置时用代码里的默认值）。

// AIInsightRetention 是 ai_insight 的保留天数。
const AIInsightRetention = 30 * 24 * time.Hour

// AIInsightRecord 是 ai_insight 的一行。Cites、Facts 为 JSON 文本。
type AIInsightRecord struct {
	ID        int64
	Kind      string
	Subject   string
	FactsHash string
	Mode      string // ai | rule（rule 表示调过模型但被核对作废或调用失败，Fallback 写原因）
	Text      string
	Cites     string
	Facts     string
	Model     string
	Fallback  string
	Removed   int
	TokensIn  int
	TokensOut int
	Estimated bool  // token 数是按字数估算的（服务商没有返回 usage）
	CreatedAt int64 // Unix 毫秒
}

func (s *Store) migrateAIInsight() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS ai_insight (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		kind       TEXT NOT NULL,
		subject    TEXT NOT NULL,
		facts_hash TEXT NOT NULL,
		mode       TEXT NOT NULL,
		text       TEXT NOT NULL DEFAULT '',
		cites      TEXT NOT NULL DEFAULT '[]',
		facts      TEXT NOT NULL DEFAULT '[]',
		model      TEXT NOT NULL DEFAULT '',
		fallback   TEXT NOT NULL DEFAULT '',
		removed    INTEGER NOT NULL DEFAULT 0,
		tokens_in  INTEGER NOT NULL DEFAULT 0,
		tokens_out INTEGER NOT NULL DEFAULT 0,
		estimated  INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS ai_insight_key ON ai_insight(kind, subject, created_at);
	CREATE INDEX IF NOT EXISTS ai_insight_created ON ai_insight(created_at);
	CREATE TABLE IF NOT EXISTS ai_insight_limit (
		kind        TEXT PRIMARY KEY,
		daily_limit INTEGER NOT NULL
	)`)
	return err
}

// SaveAIInsight 追加一行并清理保留期之外的旧行。
func (s *Store) SaveAIInsight(ctx context.Context, rec AIInsightRecord) (int64, error) {
	if rec.Kind == "" || rec.Subject == "" || rec.Mode == "" {
		return 0, errors.New("ai_insight: kind、subject、mode 不能为空")
	}
	if rec.CreatedAt == 0 {
		rec.CreatedAt = time.Now().UnixMilli()
	}
	if rec.Cites == "" {
		rec.Cites = "[]"
	}
	if rec.Facts == "" {
		rec.Facts = "[]"
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO ai_insight(kind,subject,facts_hash,mode,text,cites,facts,model,fallback,removed,tokens_in,tokens_out,estimated,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		rec.Kind, rec.Subject, rec.FactsHash, rec.Mode, rec.Text, rec.Cites, rec.Facts, rec.Model, rec.Fallback,
		rec.Removed, rec.TokensIn, rec.TokensOut, boolInt(rec.Estimated), rec.CreatedAt)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	_, _ = s.PurgeAIInsights(ctx, time.UnixMilli(rec.CreatedAt).Add(-AIInsightRetention))
	return id, nil
}

// PurgeAIInsights 删除 before 之前的行，返回删除行数。
func (s *Store) PurgeAIInsights(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ai_insight WHERE created_at < ?`, before.UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

const aiInsightColumns = `id,kind,subject,facts_hash,mode,text,cites,facts,model,fallback,removed,tokens_in,tokens_out,estimated,created_at`

func scanAIInsight(row interface{ Scan(...any) error }) (*AIInsightRecord, error) {
	var rec AIInsightRecord
	var estimated int
	err := row.Scan(&rec.ID, &rec.Kind, &rec.Subject, &rec.FactsHash, &rec.Mode, &rec.Text, &rec.Cites, &rec.Facts,
		&rec.Model, &rec.Fallback, &rec.Removed, &rec.TokensIn, &rec.TokensOut, &estimated, &rec.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rec.Estimated = estimated != 0
	return &rec, nil
}

// LatestAIInsight 返回 (kind, subject) 最近的一行；hash 非空时只看这份事实包。没有时返回 nil。
func (s *Store) LatestAIInsight(ctx context.Context, kind, subject, hash string) (*AIInsightRecord, error) {
	query := `SELECT ` + aiInsightColumns + ` FROM ai_insight WHERE kind=? AND subject=?`
	args := []any{kind, subject}
	if hash != "" {
		query += ` AND facts_hash=?`
		args = append(args, hash)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT 1`
	return scanAIInsight(s.readDB.QueryRowContext(ctx, query, args...))
}

// AIInsightUsage 是一段时间内某个 kind 的模型调用汇总。
type AIInsightUsage struct {
	Calls     int  `json:"calls"`
	TokensIn  int  `json:"tokensIn"`
	TokensOut int  `json:"tokensOut"`
	Estimated bool `json:"estimated"` // 其中有按字数估算的 token
}

// AIInsightUsageSince 按 kind 汇总 since 之后真正调过模型的行（model 非空）。
func (s *Store) AIInsightUsageSince(ctx context.Context, since time.Time) (map[string]AIInsightUsage, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT kind, COUNT(*), COALESCE(SUM(tokens_in),0), COALESCE(SUM(tokens_out),0), COALESCE(MAX(estimated),0)
		FROM ai_insight WHERE created_at >= ? AND model <> '' GROUP BY kind`, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]AIInsightUsage{}
	for rows.Next() {
		var kind string
		var u AIInsightUsage
		var estimated int
		if err := rows.Scan(&kind, &u.Calls, &u.TokensIn, &u.TokensOut, &estimated); err != nil {
			return nil, err
		}
		u.Estimated = estimated != 0
		out[kind] = u
	}
	return out, rows.Err()
}

// AIInsightLimits 返回设置页保存过的按 kind 每日上限。
func (s *Store) AIInsightLimits(ctx context.Context) (map[string]int, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT kind, daily_limit FROM ai_insight_limit`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var kind string
		var limit int
		if err := rows.Scan(&kind, &limit); err != nil {
			return nil, err
		}
		out[kind] = limit
	}
	return out, rows.Err()
}

// SetAIInsightLimits 覆盖保存给定 kind 的每日上限（0 表示停用该位置的模型调用）。
func (s *Store) SetAIInsightLimits(ctx context.Context, limits map[string]int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for kind, limit := range limits {
		if _, err := tx.ExecContext(ctx, `INSERT INTO ai_insight_limit(kind,daily_limit) VALUES(?,?)
			ON CONFLICT(kind) DO UPDATE SET daily_limit=excluded.daily_limit`, kind, limit); err != nil {
			return err
		}
	}
	return tx.Commit()
}
