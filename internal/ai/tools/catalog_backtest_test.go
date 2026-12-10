package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"market-thermometer/internal/backtest"
)

type previewBackend struct {
	Backend
	spec backtest.CustomSpec
}

func (b *previewBackend) CustomBacktestPreview(_ context.Context, spec backtest.CustomSpec) (any, error) {
	b.spec = spec
	return map[string]any{}, nil
}

// run_custom_backtest_preview 不传 execLag 时按下一交易日收盘成交，schema 描述写明这个默认值。
func TestCustomBacktestPreviewDefaultsToNextClose(t *testing.T) {
	b := &previewBackend{}
	tool := customBacktestTool(b)
	var params struct {
		Properties map[string]struct {
			Description string `json:"description"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(tool.Parameters, &params); err != nil {
		t.Fatal(err)
	}
	if d := params.Properties["execLag"].Description; !strings.Contains(d, "默认") || !strings.Contains(d, "下一交易日") {
		t.Fatalf("execLag description = %q, want the next-close default documented", d)
	}
	args := `{"target":{"kind":"index","code":"000300"},"from":"2020-01-01","buyRules":[{"type":"rsi","op":"lt","param1":14,"value":30}],"stopLossPct":10}`
	if _, err := tool.Execute(context.Background(), json.RawMessage(args)); err != nil {
		t.Fatal(err)
	}
	if b.spec.ExecLag != 1 {
		t.Fatalf("omitted execLag → %d, want 1", b.spec.ExecLag)
	}
	if _, err := tool.Execute(context.Background(), json.RawMessage(strings.Replace(args, `"from"`, `"execLag":0,"from"`, 1))); err != nil {
		t.Fatal(err)
	}
	if b.spec.ExecLag != 0 {
		t.Fatalf("explicit execLag 0 → %d", b.spec.ExecLag)
	}
}
