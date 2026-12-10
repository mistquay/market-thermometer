package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
)

func diagByRole(t *testing.T, items []FileDiagnosis, role string) FileDiagnosis {
	t.Helper()
	for _, d := range items {
		if d.Role == role {
			return d
		}
	}
	t.Fatalf("missing role %s in %+v", role, items)
	return FileDiagnosis{}
}

func TestDiagnoseFilesMissingDoesNotCreate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	mainPath := filepath.Join(dir, "mt.db")
	items := DiagnoseFiles(mainPath, "")
	if len(items) != 3 {
		t.Fatalf("items: %+v", items)
	}
	for _, d := range items {
		if d.Exists || d.Status != DiagWarn {
			t.Fatalf("missing file must be a warning: %+v", d)
		}
	}
	meta, err := InspectMeta(t.Context(), mainPath)
	if err != nil || meta.Exists {
		t.Fatalf("inspect missing db: %+v %v", meta, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("diagnosis must not create the data directory: %v", err)
	}
}

func TestDiagnoseFilesAfterOpenMatchesEngine(t *testing.T) {
	mainPath := filepath.Join(t.TempDir(), "mt.db")
	st, err := Open(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	items := DiagnoseFiles(mainPath, "")
	for _, d := range items {
		if !d.Exists || d.Status != DiagOK {
			t.Fatalf("freshly created files must be healthy under %s: %+v", AnalyticalEngine, d)
		}
	}
	if got := diagByRole(t, items, "meta").Format; got != "sqlite" {
		t.Fatalf("meta format = %s", got)
	}
	wantAnalytical := "sqlite"
	if AnalyticalEngine == "duckdb" {
		wantAnalytical = "duckdb"
	}
	if got := diagByRole(t, items, "market").Format; got != wantAnalytical {
		t.Fatalf("market format = %s, want %s", got, wantAnalytical)
	}
}

func TestDiagnoseFilesFlagsEngineMismatchAndLeftovers(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "mt.db")
	duckPath, tickPath := AnalyticalPaths(mainPath, "")
	fakeDuckDBFile(t, duckPath)
	sqliteHead := make([]byte, 4096)
	copy(sqliteHead, sqliteFileMagic)
	if err := os.WriteFile(tickPath, sqliteHead, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tickPath+sqliteFallbackBackupSuffix, sqliteHead, 0o644); err != nil {
		t.Fatal(err)
	}
	items := DiagnoseFiles(mainPath, "")
	market := diagByRole(t, items, "market")
	tick := diagByRole(t, items, "tick")
	if !strings.Contains(tick.Detail, sqliteFallbackBackupSuffix) {
		t.Fatalf("leftover backup not reported: %+v", tick)
	}
	if AnalyticalEngine == "duckdb" {
		if market.Status != DiagOK {
			t.Fatalf("DuckDB file under DuckDB engine: %+v", market)
		}
		// 与 convertSQLiteFallbackFile 一致：SQLite 文件旁已有 .bak 时 DuckDB 版本拒绝启动。
		if tick.Status != DiagFail || !strings.Contains(tick.Detail, "拒绝启动") {
			t.Fatalf("SQLite fallback file with an existing backup must fail under DuckDB: %+v", tick)
		}
		if err := os.Remove(tickPath + sqliteFallbackBackupSuffix); err != nil {
			t.Fatal(err)
		}
		if again := diagByRole(t, DiagnoseFiles(mainPath, ""), "tick"); again.Status != DiagWarn || !strings.Contains(again.Detail, "自动转换") {
			t.Fatalf("SQLite fallback file without backup must warn about conversion: %+v", again)
		}
	} else {
		if market.Status != DiagFail || !strings.Contains(market.Detail, "CGO_ENABLED=0") {
			t.Fatalf("DuckDB file under SQLite fallback must fail: %+v", market)
		}
		if tick.Status != DiagWarn {
			t.Fatalf("leftover backup must downgrade an ok file to warn: %+v", tick)
		}
	}
}

func TestInspectMetaReadsConfigAndHealthWithoutSecrets(t *testing.T) {
	mainPath := filepath.Join(t.TempDir(), "mt.db")
	st, err := Open(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	cfg := config.Default()
	cfg.HTTPProxy = "http://alice:s3cret@proxy.example:3128"
	cfg.News.Proxy = true
	cfg.AI.APIKey = "sk-inspect-secret"
	if err := st.SaveAppConfig(ctx, cfg, "db", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AccumulateSourceHealth(ctx, []ds.SourceHealth{{Host: "tdx", Requests: 3, Successes: 3, LastStatus: 200, LastAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	before, err := os.Stat(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := InspectMeta(ctx, mainPath)
	if err != nil {
		t.Fatal(err)
	}
	if !meta.Exists || meta.Tables == 0 || meta.ConfigSource != "db" || meta.Config == nil {
		t.Fatalf("meta: %+v", meta)
	}
	if !meta.Config.News.Proxy || meta.Config.HTTPProxy != cfg.HTTPProxy {
		t.Fatalf("proxy settings not read: %+v", meta.Config)
	}
	if meta.Config.AI.APIKey != "" {
		t.Fatal("InspectMeta must not load the AI key")
	}
	if len(meta.SourceHealth) != 1 || meta.SourceHealth[0].Host != "tdx" || meta.SourceHealth[0].Requests != 3 {
		t.Fatalf("source health: %+v", meta.SourceHealth)
	}
	after, err := os.Stat(mainPath)
	if err != nil || after.Size() != before.Size() {
		t.Fatalf("read-only inspection must not change mt.db: before=%d after=%v err=%v", before.Size(), after, err)
	}
}
