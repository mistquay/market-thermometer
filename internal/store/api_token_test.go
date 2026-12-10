package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// WP-13：令牌只存哈希；吊销、过期与作用域判断；脱敏备份不带令牌表内容。
func TestAPITokenLifecycle(t *testing.T) {
	st := openTemp(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)
	const plain = "mt_fixture_plain_value"
	tok, err := st.CreateAPIToken(ctx, "laptop", plain, ScopeMCPRead, now, now.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := st.db.QueryRowContext(ctx, `SELECT token_hash FROM api_token WHERE id=?`, tok.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == plain || strings.Contains(stored, plain) || stored != hashToken(plain) {
		t.Fatalf("token must be stored as sha256 hash only, got %q", stored)
	}
	got, err := st.LookupAPIToken(ctx, plain)
	if err != nil || got.ID != tok.ID || got.Revoked || !got.HasScope(ScopeMCPRead) || got.HasScope("mcp:write") {
		t.Fatalf("lookup = %+v err=%v", got, err)
	}
	if got.Expired(now) || !got.Expired(now.Add(25*time.Hour)) {
		t.Fatalf("expiry check wrong: %+v", got)
	}
	if _, err := st.LookupAPIToken(ctx, "mt_wrong"); !errors.Is(err, ErrAPITokenNotFound) {
		t.Fatalf("unknown token err = %v", err)
	}
	if err := st.TouchAPIToken(ctx, tok.ID, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n, err := st.CountActiveAPITokens(ctx, now); err != nil || n != 1 {
		t.Fatalf("active = %d err=%v", n, err)
	}
	revoked, err := st.RevokeAPIToken(ctx, tok.ID)
	if err != nil || !revoked.Revoked || revoked.LastUsedAt == "" {
		t.Fatalf("revoke = %+v err=%v", revoked, err)
	}
	if got, _ := st.LookupAPIToken(ctx, plain); !got.Revoked {
		t.Fatalf("revoked token still active: %+v", got)
	}
	if _, err := st.RevokeAPIToken(ctx, 9999); !errors.Is(err, ErrAPITokenNotFound) {
		t.Fatalf("revoke missing err = %v", err)
	}
	list, err := st.ListAPITokens(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	if n, _ := st.CountActiveAPITokens(ctx, now); n != 0 {
		t.Fatalf("active after revoke = %d", n)
	}
	never, err := st.CreateAPIToken(ctx, "server", "mt_other", ScopeMCPRead, now, time.Time{})
	if err != nil || never.ExpiresAt != "" || never.Expired(now.Add(100*365*24*time.Hour)) {
		t.Fatalf("never-expiring token = %+v err=%v", never, err)
	}

	backup := filepath.Join(t.TempDir(), "redacted.db")
	if err := st.BackupMetaRedactedTo(ctx, backup); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(backup)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM api_token`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("redacted backup api_token rows = %d err=%v", rows, err)
	}
}
