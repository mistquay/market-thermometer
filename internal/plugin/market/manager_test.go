package pmarket

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"market-thermometer/internal/plugin"
	"market-thermometer/internal/plugin/ext"
	"market-thermometer/internal/store"
)

func TestManagerLifecycleWithOfficialRepo(t *testing.T) {
	repoPath, err := filepath.Abs("../../../../market-thermometer-plugins")
	if err != nil {
		t.Fatal(err)
	}
	if _, serr := os.Stat(filepath.Join(repoPath, "registry.json")); serr != nil {
		t.Skipf("official plugins repo not found at %s", repoPath)
	}

	tmp := t.TempDir()
	st, err := store.Open(filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	defer ext.CloseAll()

	t.Setenv("MT_OFFICIAL_PLUGINS_URL", repoPath)
	mgr := NewManager(st, tmp, nil, nil)
	ctx := context.Background()

	// 标记已 bootstrap 以测试按需单插件安装、更新配置与卸载
	if err := st.SetSetting(ctx, "plugins.bootstrapped_v1", "1"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Init(ctx, false, false); err != nil {
		t.Fatal(err)
	}

	items, srcs, err := mgr.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(srcs) != 1 || srcs[0].ID != "official" {
		t.Fatalf("unexpected sources: %+v", srcs)
	}
	if len(items) < 10 {
		t.Fatalf("expected >=10 catalog items from official repo, got %d", len(items))
	}

	// 安装一个 Go 原生插件（编译并作为独立子进程握手登记）
	rec, err := mgr.Install(ctx, "official", "metric_source/csindex")
	if err != nil {
		t.Fatalf("install go plugin csindex failed: %v", err)
	}
	if !rec.Enabled || rec.Version == "" {
		t.Fatalf("unexpected installed record: %+v", rec)
	}
	if _, ok := plugin.Get(plugin.KindMetric, "csindex"); !ok {
		t.Fatal("csindex should be registered in plugin registry after install")
	}
	if p := ext.Get("metric_source/csindex"); p == nil || p.Status().Disabled {
		t.Fatalf("csindex process not active: %+v", p)
	}

	// 测试停用与重新启用
	if err := mgr.UpdateConfig(ctx, "metric_source/csindex", false, nil); err != nil {
		t.Fatalf("disable failed: %v", err)
	}
	if p := ext.Get("metric_source/csindex"); p == nil || !p.Status().Disabled {
		t.Fatal("expected disabled process")
	}

	// 测试彻底卸载
	if err := mgr.Uninstall(ctx, "metric_source/csindex"); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	if _, ok := plugin.Get(plugin.KindMetric, "csindex"); ok {
		t.Fatal("csindex should be unregistered after uninstall")
	}
	if ext.Get("metric_source/csindex") != nil {
		t.Fatal("csindex process should be removed after uninstall")
	}
}
