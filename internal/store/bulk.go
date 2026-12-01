package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// bulkUpsert writes rows in bounded multi-value INSERT statements. Callers
// provide the INSERT prefix and conflict clause so the helper works for both
// SQLite and DuckDB schemas without hiding table-specific rules.
func bulkUpsert(ctx context.Context, tx *sql.Tx, prefix, conflict string, columns int, rows [][]any, chunk int) error {
	if len(rows) == 0 {
		return nil
	}
	if chunk <= 0 {
		chunk = 500
	}
	for start := 0; start < len(rows); start += chunk {
		part := rows[start:min(start+chunk, len(rows))]
		values := make([]string, len(part))
		args := make([]any, 0, len(part)*columns)
		for i, row := range part {
			if len(row) != columns {
				return fmt.Errorf("bulk upsert row %d has %d columns, want %d", start+i, len(row), columns)
			}
			values[i] = "(" + strings.TrimSuffix(strings.Repeat("?,", columns), ",") + ")"
			args = append(args, row...)
		}
		if _, err := tx.ExecContext(ctx, prefix+strings.Join(values, ",")+conflict, args...); err != nil {
			return err
		}
	}
	return nil
}
