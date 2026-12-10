package job

import (
	"context"
	"time"

	"market-thermometer/internal/engine"
	"market-thermometer/internal/store"
)

// settingPositionRuleMigrated 记录 V14b 默认仓位规则迁移已检查过：只检查一次，之后用户切回旧参数集也不会被再次改掉。
const settingPositionRuleMigrated = "params.v14b_position_rule"

// DefaultPositionRuleName 是 V14b 新内置默认参数集的名称。
const DefaultPositionRuleName = "只看估值仓位（V14b 默认）"

// MigrateDefaultPositionRule 把仍在用旧内置默认参数（engine.LegacyCalibratedParams，从未改过）的实例切到新默认
// engine.CalibratedParams（仓位规则改为只看估值，温度计打分与择时信号不变）。用户自己保存或调整过的参数集不动。
// 旧参数集保留在列表里，可以在回测页切回。返回是否切换了生效参数；调用方随后应重算得分。
func MigrateDefaultPositionRule(ctx context.Context, st *store.Store, now time.Time) (bool, error) {
	done, err := st.Setting(ctx, settingPositionRuleMigrated)
	if err != nil || done != "" {
		return false, err
	}
	sets, err := st.ListParams(ctx)
	if err != nil {
		return false, err
	}
	legacy := engine.LegacyCalibratedParams().Version()
	switched := false
	for _, set := range sets {
		if !set.Active || set.Version != legacy {
			continue
		}
		next := engine.CalibratedParams()
		if err := st.SaveParams(ctx, DefaultPositionRuleName, next, true, now); err != nil {
			return false, err
		}
		_ = st.AddAudit(ctx, "system", "params.migrate", next.Version(), map[string]any{
			"from": set.Version, "fromName": set.Name, "rule": engine.PositionRuleValuation,
			"note": "V14b 走步校准：分层持仓样本外仍跑输只看估值，按决策 D1 改为默认仓位规则",
		}, now)
		switched = true
	}
	return switched, st.SetSetting(ctx, settingPositionRuleMigrated, now.UTC().Format(time.RFC3339))
}
