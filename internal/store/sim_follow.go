package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"market-thermometer/internal/sim"
)

const (
	SimFollowOff      = "off"
	SimFollowProposal = "proposal"
	SimFollowAuto     = "auto_sim"
)

var ErrSimProposalChanged = errors.New("调仓提案或账户跟随设置已变化，请刷新后重试")

const simProposalSchema = `
CREATE TABLE IF NOT EXISTS sim_proposal (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 account_id INTEGER NOT NULL REFERENCES sim_account(id) ON DELETE CASCADE,
 strategy_id INTEGER NOT NULL, signal_date TEXT NOT NULL, plan_json TEXT NOT NULL,
 mode TEXT NOT NULL, status TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '',
 created_at TEXT NOT NULL, resolved_at TEXT NOT NULL DEFAULT '',
 UNIQUE(account_id,strategy_id,signal_date)
);`

func (s *Store) migrateSimFollow() error {
	for _, col := range []struct{ name, ddl string }{
		{"follow_strategy_id", "INTEGER NOT NULL DEFAULT 0"},
		{"follow_mode", "TEXT NOT NULL DEFAULT 'off'"},
	} {
		var present int
		if err := s.db.QueryRow(`SELECT count(*) FROM pragma_table_info('sim_account') WHERE name=?`, col.name).Scan(&present); err != nil {
			return err
		}
		if present == 0 {
			if _, err := s.db.Exec(`ALTER TABLE sim_account ADD COLUMN ` + col.name + ` ` + col.ddl); err != nil {
				return err
			}
		}
	}
	_, err := s.db.Exec(simProposalSchema)
	return err
}

func (s *Store) RejectAutoSimProposal(ctx context.Context, proposal SimProposal, reason string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var resolved int64
	err = tx.QueryRowContext(ctx, `UPDATE sim_proposal SET status='rejected',reason=?,resolved_at=?
		WHERE id=? AND account_id=? AND mode='auto_sim' AND status='pending' RETURNING id`,
		reason, ts(now), proposal.ID, proposal.AccountID).Scan(&resolved)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSimProposalChanged
	}
	if err != nil {
		return err
	}
	detail, err := json.Marshal(map[string]any{"strategyId": proposal.StrategyID, "signalDate": proposal.SignalDate, "proposalId": proposal.ID, "reason": reason})
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, insertAudit, ts(now), "strategy", "sim.follow.reject", strconv.FormatInt(proposal.AccountID, 10), string(detail)); err != nil {
		return err
	}
	return tx.Commit()
}

type SimProposal struct {
	ID         int64           `json:"id"`
	AccountID  int64           `json:"accountId"`
	StrategyID int64           `json:"strategyId"`
	SignalDate string          `json:"signalDate"`
	Plan       json.RawMessage `json:"plan"`
	Mode       string          `json:"mode"`
	Status     string          `json:"status"`
	Reason     string          `json:"reason,omitempty"`
	CreatedAt  string          `json:"createdAt"`
	ResolvedAt string          `json:"resolvedAt,omitempty"`
}

const simProposalColumns = `id,account_id,strategy_id,signal_date,plan_json,mode,status,reason,created_at,resolved_at`

func scanSimProposal(row scanner) (SimProposal, error) {
	var p SimProposal
	var plan string
	err := row.Scan(&p.ID, &p.AccountID, &p.StrategyID, &p.SignalDate, &plan, &p.Mode, &p.Status, &p.Reason, &p.CreatedAt, &p.ResolvedAt)
	p.Plan = json.RawMessage(plan)
	return p, err
}

func (s *Store) SetSimFollow(ctx context.Context, accountID, strategyID int64, mode string, now time.Time) error {
	unlock := s.LockSimOrders()
	defer unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var oldMode string
	var oldID int64
	if err := tx.QueryRowContext(ctx, `SELECT follow_strategy_id,follow_mode FROM sim_account WHERE id=?`, accountID).Scan(&oldID, &oldMode); err != nil {
		return err
	}
	if oldID == strategyID && oldMode == mode {
		return nil
	}
	if strategyID != 0 {
		var id int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM custom_strategy WHERE id=?`, strategyID).Scan(&id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sim_account SET follow_strategy_id=?,follow_mode=? WHERE id=?`, strategyID, mode, accountID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sim_proposal SET status='superseded',reason='账户跟随设置已变化',resolved_at=? WHERE account_id=? AND status='pending'`, ts(now), accountID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SimProposals(ctx context.Context, accountID int64) ([]SimProposal, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+simProposalColumns+` FROM sim_proposal WHERE account_id=? ORDER BY signal_date DESC,id DESC LIMIT 50`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SimProposal{}
	for rows.Next() {
		p, err := scanSimProposal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SimProposal(ctx context.Context, accountID, id int64) (SimProposal, error) {
	return scanSimProposal(s.db.QueryRowContext(ctx, `SELECT `+simProposalColumns+` FROM sim_proposal WHERE account_id=? AND id=?`, accountID, id))
}

func (s *Store) DailySimProposal(ctx context.Context, accountID, strategyID int64, day string) (SimProposal, error) {
	return scanSimProposal(s.db.QueryRowContext(ctx, `SELECT `+simProposalColumns+` FROM sim_proposal WHERE account_id=? AND strategy_id=? AND signal_date=?`, accountID, strategyID, day))
}

func (s *Store) SaveSimProposal(ctx context.Context, p SimProposal, now time.Time) (SimProposal, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SimProposal{}, err
	}
	defer tx.Rollback()
	saved, err := scanSimProposal(tx.QueryRowContext(ctx, `INSERT INTO sim_proposal(account_id,strategy_id,signal_date,plan_json,mode,status,created_at,resolved_at)
		SELECT a.id,c.id,?,?,?, ?,?, CASE WHEN ?='pending' THEN '' ELSE ? END
		FROM sim_account a JOIN custom_strategy c ON a.follow_strategy_id=c.id
		WHERE a.id=? AND a.follow_strategy_id=? AND a.follow_mode=? ON CONFLICT DO NOTHING RETURNING `+simProposalColumns,
		p.SignalDate, string(p.Plan), p.Mode, p.Status, ts(now), p.Status, ts(now), p.AccountID, p.StrategyID, p.Mode))
	if err != nil {
		return SimProposal{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sim_proposal SET status='superseded',reason='已生成更新的收盘计划',resolved_at=?
		WHERE account_id=? AND status='pending' AND signal_date<?`, ts(now), p.AccountID, p.SignalDate); err != nil {
		return SimProposal{}, err
	}
	return saved, tx.Commit()
}

func (s *Store) ResolveSimProposal(ctx context.Context, accountID, id int64, status, reason string, now time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE sim_proposal SET status=?,reason=?,resolved_at=? WHERE id=? AND account_id=? AND status='pending'`,
		status, reason, ts(now), id, accountID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrSimProposalChanged
	}
	return err
}

func (s *Store) SubmitSimProposal(ctx context.Context, accountID, id int64, strategyVersion string, orders []sim.Order, now time.Time) ([]int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var resolved int64
	err = tx.QueryRowContext(ctx, `UPDATE sim_proposal SET status='submitted',resolved_at=? WHERE id=? AND account_id=? AND status='pending'
		AND EXISTS (SELECT 1 FROM sim_account a JOIN custom_strategy c ON a.follow_strategy_id=c.id
		WHERE a.id=sim_proposal.account_id AND c.id=sim_proposal.strategy_id AND a.follow_mode=sim_proposal.mode AND c.spec_json=?)
		RETURNING id`, ts(now), id, accountID, strategyVersion).Scan(&resolved)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSimProposalChanged
	}
	if err != nil {
		return nil, err
	}
	ids, err := insertSimOrders(ctx, tx, accountID, orders, now)
	if err != nil {
		return nil, err
	}
	return ids, tx.Commit()
}
