package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// T1：通达信 MAC 行业/概念板块与成分（个股→行业映射的优先来源，归因回退见 web.industryAttribution）。
// 迁移只新增、幂等；一轮同步成功后按「本轮结果」整体替换，中途失败旧数据完整保留。
const boardsSchema = `
CREATE TABLE IF NOT EXISTS board (
  code TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  kind TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS board_member (
  board_code TEXT NOT NULL,
  stock_code TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (board_code, stock_code)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS board_member_stock ON board_member(stock_code);
`

// 板块类别。
const (
	BoardIndustry = "industry"
	BoardConcept  = "concept"
)

// Board 是一个行业或概念板块。
type Board struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	UpdatedAt int64  `json:"updatedAt"`
}

func (s *Store) migrateBoards() error {
	_, err := s.db.Exec(boardsSchema)
	return err
}

// BoardSyncResult 是一轮板块同步的写入载荷。
// 只有 SyncedBoards 里的板块做成员整体替换（失败板块保留旧成员）；
// 只有 CompleteKinds 里的类别删除本轮未出现的旧板块（列表失败的类别不动）。
type BoardSyncResult struct {
	Boards        []Board
	Members       map[string][]string
	SyncedBoards  []string
	CompleteKinds []string
	UpdatedAt     int64
}

// ReplaceBoardSync 单事务写入本轮结果：先 upsert 新板块与成员，再删除本轮未出现的旧成员
// （updated_at 早于本轮）与完整类别中已下市的板块。任何一步失败整体回滚，旧数据完整保留。
// 清理依赖本轮时间戳严格大于库中已有时间戳：两轮落在同一毫秒或系统时钟回拨时顺延到「已有最大值 + 1」。
func (s *Store) ReplaceBoardSync(ctx context.Context, res BoardSyncResult) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var prev sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT MAX(m) FROM (SELECT MAX(updated_at) AS m FROM board UNION ALL SELECT MAX(updated_at) FROM board_member)`).Scan(&prev); err != nil {
		return fmt.Errorf("board 时间戳: %w", err)
	}
	if prev.Valid && prev.Int64 >= res.UpdatedAt {
		res.UpdatedAt = prev.Int64 + 1
	}
	// 多行 VALUES 分批写入（每批 sqliteBulkChunk 行），显著缩短 SQLite 写锁持有时间。
	boardRows := make([][]any, len(res.Boards))
	for i, b := range res.Boards {
		boardRows[i] = []any{b.Code, b.Name, b.Kind, res.UpdatedAt}
	}
	if err := bulkUpsert(ctx, tx, `INSERT INTO board(code,name,kind,updated_at) VALUES `,
		` ON CONFLICT(code) DO UPDATE SET name=excluded.name, kind=excluded.kind, updated_at=excluded.updated_at`, 4, boardRows, sqliteBulkChunk); err != nil {
		return fmt.Errorf("board: %w", err)
	}
	var memberRows [][]any
	for _, code := range res.SyncedBoards {
		for _, stock := range res.Members[code] {
			memberRows = append(memberRows, []any{code, stock, res.UpdatedAt})
		}
	}
	if err := bulkUpsert(ctx, tx, `INSERT INTO board_member(board_code,stock_code,updated_at) VALUES `,
		` ON CONFLICT(board_code,stock_code) DO UPDATE SET updated_at=excluded.updated_at`, 3, memberRows, sqliteBulkChunk); err != nil {
		return fmt.Errorf("board_member: %w", err)
	}
	for _, code := range res.SyncedBoards {
		if _, err := tx.ExecContext(ctx, `DELETE FROM board_member WHERE board_code=? AND updated_at<?`, code, res.UpdatedAt); err != nil {
			return fmt.Errorf("board_member 清理 %s: %w", code, err)
		}
	}
	for _, kind := range res.CompleteKinds {
		if _, err := tx.ExecContext(ctx, `DELETE FROM board WHERE kind=? AND updated_at<?`, kind, res.UpdatedAt); err != nil {
			return fmt.Errorf("board 清理 %s: %w", kind, err)
		}
	}
	if len(res.CompleteKinds) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM board_member WHERE board_code NOT IN (SELECT code FROM board)`); err != nil {
			return fmt.Errorf("board_member 孤儿清理: %w", err)
		}
	}
	return tx.Commit()
}

// Boards 返回板块列表（kind 为空取全部），按代码升序。
func (s *Store) Boards(ctx context.Context, kind string) ([]Board, error) {
	q := `SELECT code, name, kind, updated_at FROM board`
	var args []any
	if kind != "" {
		q += ` WHERE kind=?`
		args = append(args, kind)
	}
	q += ` ORDER BY code`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Board{}
	for rows.Next() {
		var b Board
		if err := rows.Scan(&b.Code, &b.Name, &b.Kind, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// BoardMembers 返回板块成分股代码（六位纯代码，升序）。
func (s *Store) BoardMembers(ctx context.Context, boardCode string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT stock_code FROM board_member WHERE board_code=? ORDER BY stock_code`, boardCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		out = append(out, code)
	}
	return out, rows.Err()
}

// StockConcepts 返回个股所属的全部概念板块（按板块代码升序）。
func (s *Store) StockConcepts(ctx context.Context, stockCode string) ([]Board, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT b.code, b.name, b.kind, b.updated_at FROM board_member m
		JOIN board b ON b.code=m.board_code WHERE m.stock_code=? AND b.kind=? ORDER BY b.code`, stockCode, BoardConcept)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Board{}
	for rows.Next() {
		var b Board
		if err := rows.Scan(&b.Code, &b.Name, &b.Kind, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// StockPrimaryIndustry 返回个股主行业。判定规则：所属行业中成分股数量最少（层级最细）的板块；
// 并列时取板块代码字典序最小。无行业映射返回 false。
func (s *Store) StockPrimaryIndustry(ctx context.Context, stockCode string) (Board, bool, error) {
	var b Board
	err := s.db.QueryRowContext(ctx, `SELECT b.code, b.name, b.kind, b.updated_at FROM board_member m
		JOIN board b ON b.code=m.board_code AND b.kind=?
		WHERE m.stock_code=?
		ORDER BY (SELECT COUNT(*) FROM board_member m2 WHERE m2.board_code=b.code) ASC, b.code ASC
		LIMIT 1`, BoardIndustry, stockCode).Scan(&b.Code, &b.Name, &b.Kind, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Board{}, false, nil
	}
	if err != nil {
		return Board{}, false, err
	}
	return b, true, nil
}

// StockPrimaryIndustries 批量返回个股主行业（归因用），规则与 StockPrimaryIndustry 一致。
func (s *Store) StockPrimaryIndustries(ctx context.Context, codes []string) (map[string]Board, error) {
	out := make(map[string]Board, len(codes))
	if len(codes) == 0 {
		return out, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(codes)), ",")
	args := make([]any, 0, len(codes)+1)
	args = append(args, BoardIndustry)
	for _, c := range codes {
		args = append(args, c)
	}
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`SELECT m.stock_code, b.code, b.name, b.updated_at,
		(SELECT COUNT(*) FROM board_member m2 WHERE m2.board_code=b.code) AS cnt
		FROM board_member m JOIN board b ON b.code=m.board_code AND b.kind=?
		WHERE m.stock_code IN (%s)`, ph), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bestCnt := make(map[string]int, len(codes))
	for rows.Next() {
		var stock string
		var b Board
		var cnt int
		if err := rows.Scan(&stock, &b.Code, &b.Name, &b.UpdatedAt, &cnt); err != nil {
			return nil, err
		}
		b.Kind = BoardIndustry
		cur, ok := out[stock]
		if !ok || cnt < bestCnt[stock] || (cnt == bestCnt[stock] && b.Code < cur.Code) {
			out[stock] = b
			bestCnt[stock] = cnt
		}
	}
	return out, rows.Err()
}

// BoardStamp 返回板块表的版本戳（最新更新时间与板块数），用于判断内存索引是否需要重建。
func (s *Store) BoardStamp(ctx context.Context) (string, error) {
	var updated sql.NullInt64
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT max(updated_at), count(*) FROM board`).Scan(&updated, &n); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d/%d", updated.Int64, n), nil
}

// AllPrimaryIndustries 一次性返回全部个股的主行业（规则同 StockPrimaryIndustry），供选股器全市场富集。
func (s *Store) AllPrimaryIndustries(ctx context.Context) (map[string]Board, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.stock_code, b.code, b.name, b.updated_at, c.cnt
		FROM board_member m JOIN board b ON b.code=m.board_code AND b.kind=?
		JOIN (SELECT board_code, COUNT(*) AS cnt FROM board_member GROUP BY board_code) c ON c.board_code=b.code`, BoardIndustry)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Board{}
	bestCnt := map[string]int{}
	for rows.Next() {
		var stock string
		var b Board
		var cnt int
		if err := rows.Scan(&stock, &b.Code, &b.Name, &b.UpdatedAt, &cnt); err != nil {
			return nil, err
		}
		b.Kind = BoardIndustry
		cur, ok := out[stock]
		if !ok || cnt < bestCnt[stock] || (cnt == bestCnt[stock] && b.Code < cur.Code) {
			out[stock] = b
			bestCnt[stock] = cnt
		}
	}
	return out, rows.Err()
}

// BoardWithCount 是带成分股数量的板块。
type BoardWithCount struct {
	Board
	Members int `json:"members"`
}

// BoardsWithCounts 返回板块列表及成分股数量（kind 为空取全部），按类别、名称排序。
func (s *Store) BoardsWithCounts(ctx context.Context, kind string) ([]BoardWithCount, error) {
	q := `SELECT b.code, b.name, b.kind, b.updated_at, (SELECT COUNT(*) FROM board_member m WHERE m.board_code=b.code) FROM board b`
	var args []any
	if kind != "" {
		q += ` WHERE b.kind=?`
		args = append(args, kind)
	}
	q += ` ORDER BY b.kind, b.name, b.code`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BoardWithCount{}
	for rows.Next() {
		var b BoardWithCount
		if err := rows.Scan(&b.Code, &b.Name, &b.Kind, &b.UpdatedAt, &b.Members); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// FindBoard 按代码或名称（精确匹配）查找板块；kind 为空不限类别。找不到返回 false。
func (s *Store) FindBoard(ctx context.Context, key, kind string) (Board, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Board{}, false, nil
	}
	q := `SELECT code, name, kind, updated_at FROM board WHERE (code=? OR name=?)`
	args := []any{key, key}
	if kind != "" {
		q += ` AND kind=?`
		args = append(args, kind)
	}
	var b Board
	err := s.db.QueryRowContext(ctx, q+` ORDER BY (code=?) DESC, code LIMIT 1`, append(args, key)...).Scan(&b.Code, &b.Name, &b.Kind, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Board{}, false, nil
	}
	return b, err == nil, err
}
