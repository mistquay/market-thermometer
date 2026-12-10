package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// api_token：远程只读 MCP（WP-13）的 Bearer 令牌。只存 SHA-256 哈希，明文仅在签发时返回一次。
// scope 为空格分隔的作用域列表，目前只有 mcp:read。revoked=1 后立即失效（每次请求都查库，不缓存）。
const apiTokenSchema = `
CREATE TABLE IF NOT EXISTS api_token (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  token_hash TEXT NOT NULL UNIQUE,
  scope TEXT NOT NULL,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL DEFAULT '',
  last_used_at TEXT NOT NULL DEFAULT '',
  revoked INTEGER NOT NULL DEFAULT 0
);
`

// ScopeMCPRead 是只读 MCP 的作用域。
const ScopeMCPRead = "mcp:read"

func (s *Store) migrateAPIToken() error {
	_, err := s.db.Exec(apiTokenSchema)
	return err
}

// APIToken 是一条令牌记录（不含哈希与明文）。ExpiresAt 为空表示永不过期。
type APIToken struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Scope      string `json:"scope"`
	CreatedAt  string `json:"createdAt"`
	ExpiresAt  string `json:"expiresAt"`
	LastUsedAt string `json:"lastUsedAt"`
	Revoked    bool   `json:"revoked"`
}

// HasScope 判断令牌是否带有指定作用域。
func (t APIToken) HasScope(scope string) bool {
	for _, s := range strings.Fields(t.Scope) {
		if s == scope {
			return true
		}
	}
	return false
}

// Expired 判断令牌在 now 时是否已过期。
func (t APIToken) Expired(now time.Time) bool {
	if t.ExpiresAt == "" {
		return false
	}
	exp, err := time.Parse(time.RFC3339, t.ExpiresAt)
	return err != nil || !now.Before(exp)
}

// ErrAPITokenNotFound 表示令牌不存在。
var ErrAPITokenNotFound = errors.New("令牌不存在")

// CreateAPIToken 保存一个新令牌的哈希；expires 为零值表示永不过期。
func (s *Store) CreateAPIToken(ctx context.Context, name, token, scope string, now, expires time.Time) (APIToken, error) {
	exp := ""
	if !expires.IsZero() {
		exp = ts(expires)
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO api_token(name, token_hash, scope, created_at, expires_at) VALUES(?,?,?,?,?)`,
		name, hashToken(token), scope, ts(now), exp)
	if err != nil {
		return APIToken{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return APIToken{}, err
	}
	return APIToken{ID: id, Name: name, Scope: scope, CreatedAt: ts(now), ExpiresAt: exp}, nil
}

const apiTokenCols = `id, name, scope, created_at, expires_at, last_used_at, revoked`

func scanAPIToken(sc interface{ Scan(...any) error }) (APIToken, error) {
	var t APIToken
	var revoked int
	err := sc.Scan(&t.ID, &t.Name, &t.Scope, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt, &revoked)
	t.Revoked = revoked != 0
	return t, err
}

// LookupAPIToken 按明文令牌（内部转哈希）查找记录；不存在时返回 ErrAPITokenNotFound。
// 调用方自行判断 Revoked / Expired / HasScope。
func (s *Store) LookupAPIToken(ctx context.Context, token string) (APIToken, error) {
	t, err := scanAPIToken(s.readDB.QueryRowContext(ctx, `SELECT `+apiTokenCols+` FROM api_token WHERE token_hash=?`, hashToken(token)))
	if errors.Is(err, sql.ErrNoRows) {
		return APIToken{}, ErrAPITokenNotFound
	}
	return t, err
}

// ListAPITokens 按签发时间倒序列出全部令牌（含已吊销）。
func (s *Store) ListAPITokens(ctx context.Context) ([]APIToken, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT `+apiTokenCols+` FROM api_token ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIToken{}
	for rows.Next() {
		t, err := scanAPIToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CountActiveAPITokens 统计未吊销且未过期的令牌数。
func (s *Store) CountActiveAPITokens(ctx context.Context, now time.Time) (int, error) {
	list, err := s.ListAPITokens(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, t := range list {
		if !t.Revoked && !t.Expired(now) {
			n++
		}
	}
	return n, nil
}

// RevokeAPIToken 吊销令牌（保留记录供审计查看）。
func (s *Store) RevokeAPIToken(ctx context.Context, id int64) (APIToken, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE api_token SET revoked=1 WHERE id=?`, id)
	if err != nil {
		return APIToken{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return APIToken{}, ErrAPITokenNotFound
	}
	t, err := scanAPIToken(s.db.QueryRowContext(ctx, `SELECT `+apiTokenCols+` FROM api_token WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return APIToken{}, ErrAPITokenNotFound
	}
	return t, err
}

// TouchAPIToken 更新最近使用时间（调用方负责节流）。
func (s *Store) TouchAPIToken(ctx context.Context, id int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE api_token SET last_used_at=? WHERE id=?`, ts(now), id)
	return err
}
