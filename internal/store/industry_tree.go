package store

import (
	"context"
	"fmt"
	"sort"
)

// v4 P4：行业三级树（一级 → 二级 → 三级）。上一级按“成分包含”推导：子行业的成分股都在某个上一级行业里。
// 成分是按涨跌幅排序分页取的，盘中翻页可能漏一两只，所以允许少量不包含（ParentMinCover），
// 推不出来（没有成分、或覆盖不足）的保留库里原有的上一级，没有原值的归“其他”（parent_code 为空）。

// ParentMinCover 是认定上一级所需的最低成分覆盖比例。
const ParentMinCover = 0.9

// ParentResult 是一个子行业的推导结果。
type ParentResult struct {
	Parent string  // 推出的上一级行业代码；推不出为空
	Cover  float64 // 子行业成分落在该上一级里的比例
	Size   int     // 子行业成分数
}

// DeriveParents 是推导上一级的纯函数：children / parents 为板块代码 → 成分代码。
// 选覆盖成分最多的上一级（并列取代码小的），覆盖比例低于 ParentMinCover 时 Parent 为空。
func DeriveParents(children, parents map[string][]string) map[string]ParentResult {
	sets := make(map[string]map[string]bool, len(parents))
	codes := make([]string, 0, len(parents))
	for code, members := range parents {
		set := make(map[string]bool, len(members))
		for _, m := range members {
			set[m] = true
		}
		sets[code] = set
		codes = append(codes, code)
	}
	sort.Strings(codes)
	out := make(map[string]ParentResult, len(children))
	for child, members := range children {
		uniq := map[string]bool{}
		for _, m := range members {
			uniq[m] = true
		}
		res := ParentResult{Size: len(uniq)}
		if len(uniq) == 0 {
			out[child] = res
			continue
		}
		best, bestN := "", 0
		for _, code := range codes {
			n := 0
			for m := range uniq {
				if sets[code][m] {
					n++
				}
			}
			if n > bestN {
				best, bestN = code, n
			}
		}
		res.Cover = float64(bestN) / float64(len(uniq))
		if res.Cover >= ParentMinCover {
			res.Parent = best
		}
		out[child] = res
	}
	return out
}

// boardMembersByKind 读出某类板块的全部成分（板块代码 → 成分代码）。
func (s *Store) boardMembersByKind(ctx context.Context, kind string) (map[string][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT b.code, m.stock_code FROM board b
		LEFT JOIN board_member m ON m.board_code=b.code WHERE b.kind=?`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var code string
		var stock *string
		if err := rows.Scan(&code, &stock); err != nil {
			return nil, err
		}
		if _, ok := out[code]; !ok {
			out[code] = nil
		}
		if stock != nil {
			out[code] = append(out[code], *stock)
		}
	}
	return out, rows.Err()
}

// ParentDerivation 是一次推导的统计（同步日志与 PR 记录用）。
type ParentDerivation struct {
	Level      int      // 子行业层级（2 或 3）
	Children   int      // 子行业数
	Full       int      // 成分全部包含
	Tolerated  int      // 覆盖 ≥ ParentMinCover 但不全包含
	Failed     []string // 推不出的子行业（代码 名称 覆盖）
	KeptParent int      // 推不出但保留了库里原有上一级的个数
}

// DeriveIndustryParents 用库里的成分推导二级 → 一级、三级 → 二级的上一级并写回 parent_code。
// 在一轮板块同步落库之后调用（成分是落库后的完整视图：本轮失败的板块沿用旧成员）。推不出的不覆盖原值。
func (s *Store) DeriveIndustryParents(ctx context.Context) ([]ParentDerivation, error) {
	names := map[string]string{}
	if boards, err := s.Boards(ctx, ""); err == nil {
		for _, b := range boards {
			names[b.Code] = b.Name
		}
	}
	l1, err := s.boardMembersByKind(ctx, BoardIndustryL1)
	if err != nil {
		return nil, err
	}
	l2, err := s.boardMembersByKind(ctx, BoardIndustry)
	if err != nil {
		return nil, err
	}
	l3, err := s.boardMembersByKind(ctx, BoardIndustryL3)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var stats []ParentDerivation
	for _, pair := range []struct {
		level            int
		children, parent map[string][]string
	}{{2, l2, l1}, {3, l3, l2}} {
		st := ParentDerivation{Level: pair.level, Children: len(pair.children)}
		if len(pair.parent) == 0 || len(pair.children) == 0 {
			stats = append(stats, st)
			continue
		}
		res := DeriveParents(pair.children, pair.parent)
		codes := make([]string, 0, len(res))
		for code := range res {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		for _, code := range codes {
			r := res[code]
			if r.Parent == "" {
				var old string
				_ = tx.QueryRowContext(ctx, `SELECT parent_code FROM board WHERE code=?`, code).Scan(&old)
				if old != "" {
					st.KeptParent++
				}
				st.Failed = append(st.Failed, fmt.Sprintf("%s %s %.0f%%", code, names[code], r.Cover*100))
				continue
			}
			if r.Cover >= 1 {
				st.Full++
			} else {
				st.Tolerated++
			}
			if _, err := tx.ExecContext(ctx, `UPDATE board SET parent_code=? WHERE code=?`, r.Parent, code); err != nil {
				return nil, fmt.Errorf("board 上一级 %s: %w", code, err)
			}
		}
		stats = append(stats, st)
	}
	return stats, tx.Commit()
}

// IndustryBoards 返回三级行业板块（带层级与上一级代码），按层级、代码排序。
func (s *Store) IndustryBoards(ctx context.Context) ([]Board, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT code, name, kind, updated_at, level, parent_code FROM board
		WHERE kind IN (?,?,?) ORDER BY level, code`, BoardIndustryL1, BoardIndustry, BoardIndustryL3)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Board{}
	for rows.Next() {
		var b Board
		if err := rows.Scan(&b.Code, &b.Name, &b.Kind, &b.UpdatedAt, &b.Level, &b.ParentCode); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// HasIndustryLevel 判断库里是否已有某一层级的行业板块（升级后第一次同步前一级、三级为空）。
func (s *Store) HasIndustryLevel(ctx context.Context, level int) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM board WHERE level=? AND kind<>?`, level, BoardConcept).Scan(&n)
	return n > 0, err
}
