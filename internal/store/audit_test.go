package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestAuditLog(t *testing.T) {
	s, ctx := openTemp(t), context.Background()
	now := time.Now()
	if err := s.AddAudit(ctx, "web", "pm.halt", "global", map[string]any{"on": true}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAudit(ctx, "web", "params.save", "v1", map[string]any{"activate": true}, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	all, err := s.RecentAudits(ctx, "", 10)
	if err != nil || len(all) != 2 || all[0].Action != "params.save" || all[1].Detail["on"] != true {
		t.Fatalf("all audits %+v %v", all, err)
	}
	pmOnly, err := s.RecentAudits(ctx, "pm", 10)
	if err != nil || len(pmOnly) != 1 || pmOnly[0].Action != "pm.halt" {
		t.Fatalf("pm audits %+v %v", pmOnly, err)
	}
}

func TestAuditRedactsHistoricalAndNewURLs(t *testing.T) {
	s, ctx := openTemp(t), t.Context()
	now := time.Now()
	const url = "http://fixture-user:fixture-pass@localhost:7890?key=fixture-key"
	if _, err := s.db.ExecContext(ctx, insertAudit, ts(now), "web", "config.save", "app_config", `{"httpProxy":"`+url+`"}`); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAudit(ctx, "web", "config.save", "app_config", map[string]any{"httpProxy": url}, now); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := s.db.QueryRowContext(ctx, `SELECT detail_json FROM audit_log ORDER BY id DESC LIMIT 1`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "fixture-") {
		t.Fatal("new audit row retains credentials")
	}
	entries, err := s.RecentAudits(ctx, "config.save", 2)
	if err != nil || len(entries) != 2 || entries[0].Detail["httpProxy"] != "http://localhost:7890" || entries[1].Detail["httpProxy"] != "http://localhost:7890" {
		t.Fatalf("audit redaction failed: %v", err)
	}
}
