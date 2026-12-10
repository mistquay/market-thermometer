package store

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// 拼音首字母搜索（V7 键盘精灵：在任意位置敲 gzmt 找到贵州茅台）。
//
// 不引入拼音词库依赖：GB2312 一级汉字（3755 个常用字）按拼音排序，按区位码区间就能得到首字母；
// 二级汉字按部首排序，只能查补充表（证券简称里常见的二级字）。多音字给出全部候选首字母（例如“行”= h/x，
// 招商银行既能用 zsyh 也能用 zsyx 找到）。查不到首字母的字在匹配时视为通配，不阻断其余字母。

// gb2312Initials 是一级汉字各首字母的起始区位码（a…z，跳过没有汉字的 i、u、v）。
var gb2312Initials = []struct {
	from    uint16
	initial byte
}{
	{0xB0A1, 'a'}, {0xB0C5, 'b'}, {0xB2C1, 'c'}, {0xB4EE, 'd'}, {0xB6EA, 'e'}, {0xB7A2, 'f'}, {0xB8C1, 'g'}, {0xB9FE, 'h'},
	{0xBBF7, 'j'}, {0xBFA6, 'k'}, {0xC0AC, 'l'}, {0xC2E8, 'm'}, {0xC4C3, 'n'}, {0xC5B6, 'o'}, {0xC5BE, 'p'}, {0xC6DA, 'q'},
	{0xC8BB, 'r'}, {0xC8F6, 's'}, {0xCBFA, 't'}, {0xCDDA, 'w'}, {0xCEF4, 'x'}, {0xD1B9, 'y'}, {0xD4D1, 'z'},
}

const gb2312Level1Last = 0xD7F9 // 一级字最后一个（座）

// pinyinExtra 是证券简称里常见的补充字表，主要是 GB2312 二级字（按部首排序，区位码推不出首字母）。
var pinyinExtra = map[rune]string{
	'鑫': "x", '楠': "n", '晟': "s", '昊': "h", '炜': "w", '璞': "p", '琪': "q", '瑜': "y", '珑': "l", '骅': "h", '赟': "y", '钜': "j",
	'锂': "l", '钼': "m", '钴': "g", '钒': "f", '钛': "t", '铂': "b", '锆': "g", '锗': "z", '钽': "t", '铌': "n",
	'铟': "y", '镓': "j", '钨': "w", '铖': "c", '锴': "k", '镁': "m", '锋': "f", '铧': "h", '珈': "j", '瑷': "a",
	'璟': "j", '琨': "k", '琦': "q", '瑾': "j", '琳': "l", '玮': "w", '珏': "j", '璐': "l", '昱': "y", '晔': "y",
	'暐': "w", '旻': "m", '炬': "j", '焜': "k", '烨': "y", '煜': "y", '燊': "s", '熠': "y", '垚': "y", '堃': "k",
	'淼': "m", '泓': "h", '沣': "f", '溧': "l", '浔': "x", '濮': "p", '瀚': "h", '漳': "z", '滁': "c", '鄂': "e",
	'邯': "h", '郸': "d", '邢': "x", '芯': "x", '蔚': "w", '萃': "c", '茵': "y", '翊': "y", '赣': "g", '岷': "m",
	'粤': "y", '闽': "m", '冀': "j", '陇': "l", '黔': "q", '渝': "y", '皖': "w", '浙': "z", '湘': "x", '桂': "g",
	'娄': "l", '邵': "s", '岱': "d", '嵘': "r", '峪': "y", '隆': "l", '飙': "b", '犇': "b", '骐': "q", '骏': "j",
	'鹭': "l", '鹏': "p", '麒': "q", '旺': "w", '恺': "k", '悦': "y", '弈': "y", '奕': "y", '戈': "g", '迪': "d",
	// 以下按测试机 7848 个在市名称里查不到首字母的字的出现次数补充。
	'睿': "r", '孚': "f", '圳': "z", '麟': "l", '怡': "y", '晖': "h", '宸': "c", '甬': "y", '崧': "s", '曦': "x",
	'皓': "h", '沐': "m", '迦': "j", '榕': "r", '祺': "q", '泸': "l", '昇': "s", '衢': "q", '钰': "y", '蠡': "l",
	'胤': "y", '珂': "k", '祯': "z", '馨': "x", '禧': "x", '毓': "y", '兖': "y", '韬': "t", '鳌': "a", '琛': "c",
	'芸': "y", '楹': "y", '羲': "x", '昀': "y", '茗': "m", '珀': "p", '灏': "h", '濠': "h", '瀛': "y", '昕': "x",
	'熵': "s", '懋': "m", '翎': "l", '黛': "d", '荃': "q", '邺': "y", '憬': "j", '炀': "y", '琏': "l", '徕': "l",
}

// pinyinPolyphones 给多音字列出全部常用读音的首字母（GB2312 只按其中一个读音排序）。
var pinyinPolyphones = map[rune]string{
	'行': "hx", '长': "cz", '重': "zc", '厦': "xs", '乐': "ly", '藏': "zc", '调': "td", '曾': "zc", '朝': "cz", '单': "ds",
	'解': "jx", '参': "cs", '传': "cz", '万': "wm", '区': "qo", '查': "cz", '会': "hk", '省': "sx", '石': "sd", '盛': "sc",
	'降': "jx", '便': "bp", '还': "hx", '着': "zc", '差': "c", '露': "l", '秘': "mb", '弹': "td", '校': "xj", '仆': "p",
}

var gbkEncoder = sync.Pool{New: func() any { return simplifiedchinese.GBK.NewEncoder() }}

// runeInitials 返回一个字可能的首字母（小写）；英文字母与数字原样返回；查不到返回空串（匹配时视为通配）；标点与空白返回 "-"（跳过）。
func runeInitials(r rune) string {
	switch {
	case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
		return strings.ToLower(string(r))
	case r < 128 || unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r):
		return "-"
	}
	if alt, ok := pinyinPolyphones[r]; ok {
		return alt
	}
	if extra, ok := pinyinExtra[r]; ok {
		return extra
	}
	if !unicode.Is(unicode.Han, r) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToLower(string(r)) // 全角字母数字等
		}
		return "-"
	}
	enc := gbkEncoder.Get().(*encoding.Encoder)
	defer gbkEncoder.Put(enc)
	b, err := enc.Bytes([]byte(string(r)))
	if err != nil || len(b) != 2 {
		return ""
	}
	code := uint16(b[0])<<8 | uint16(b[1])
	if code < gb2312Initials[0].from || code > gb2312Level1Last {
		return ""
	}
	idx := sort.Search(len(gb2312Initials), func(i int) bool { return gb2312Initials[i].from > code }) - 1
	return string(gb2312Initials[idx].initial)
}

// nameInitials 把证券名称拆成逐字的候选首字母（跳过标点空白，例如 *ST 的星号）。
func nameInitials(name string) []string {
	out := make([]string, 0, len(name))
	for _, r := range name {
		if in := runeInitials(r); in != "-" {
			out = append(out, in)
		}
	}
	return out
}

// matchInitials 判断查询是否命中名称首字母：返回命中的起始位置（0 表示前缀命中），不命中返回 -1。
// 查不到首字母的字（空串）视为通配，但查询不能只靠通配命中。
func matchInitials(initials []string, q string) int {
	if q == "" || len(q) > len(initials) {
		return -1
	}
	for start := 0; start+len(q) <= len(initials); start++ {
		ok, known := true, 0
		for i := 0; i < len(q); i++ {
			cand := initials[start+i]
			if cand == "" {
				continue
			}
			if strings.IndexByte(cand, q[i]) < 0 {
				ok = false
				break
			}
			known++
		}
		if ok && known > 0 {
			return start
		}
	}
	return -1
}

var pinyinQuery = regexp.MustCompile(`^[a-z]{2,12}$`)

// IsPinyinQuery 判断搜索词是否按拼音首字母处理（2–12 个英文字母）。
func IsPinyinQuery(q string) bool {
	return pinyinQuery.MatchString(strings.ToLower(strings.TrimSpace(q)))
}

// pinyinIndex 缓存在市清单的名称首字母；名称刷新（SaveNames）后按 nameCache 的 generation 失效，另有 TTL 兜底。
type pinyinIndex struct {
	mu    sync.Mutex
	gen   uint64
	at    time.Time
	items []pinyinEntry
}

type pinyinEntry struct {
	sec      Security
	initials []string
}

const pinyinIndexTTL = 10 * time.Minute

func (s *Store) pinyinEntries(ctx context.Context) ([]pinyinEntry, error) {
	gen := s.names.generation()
	s.pinyin.mu.Lock()
	defer s.pinyin.mu.Unlock()
	if s.pinyin.items != nil && s.pinyin.gen == gen && time.Since(s.pinyin.at) < pinyinIndexTTL {
		return s.pinyin.items, nil
	}
	db := s.readDB
	if db == nil {
		db = s.db
	}
	rows, err := db.QueryContext(ctx, `
		SELECT l.code, l.kind, n.name, l.last_date IS NOT NULL, l.delisted
		  FROM stock_list l JOIN security_name n ON n.code=l.code
		 WHERE n.name<>''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []pinyinEntry{}
	for rows.Next() {
		var x Security
		if err := rows.Scan(&x.Code, &x.Kind, &x.Name, &x.HasData, &x.Delisted); err != nil {
			return nil, err
		}
		items = append(items, pinyinEntry{sec: x, initials: nameInitials(x.Name)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.pinyin.items, s.pinyin.gen, s.pinyin.at = items, gen, time.Now()
	return items, nil
}

// searchPinyin 按拼音首字母找在市证券：前缀命中排前，其次在市优先、名称短的优先，再按代码。
func (s *Store) searchPinyin(ctx context.Context, q string, limit int, skip map[string]bool) ([]Security, error) {
	q = strings.ToLower(strings.TrimSpace(q))
	entries, err := s.pinyinEntries(ctx)
	if err != nil {
		return nil, err
	}
	type hit struct {
		sec Security
		pos int
		n   int
	}
	var hits []hit
	for _, e := range entries {
		if skip[e.sec.Kind+":"+e.sec.Code] {
			continue
		}
		if pos := matchInitials(e.initials, q); pos >= 0 {
			hits = append(hits, hit{e.sec, pos, len(e.initials)})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if (a.pos == 0) != (b.pos == 0) {
			return a.pos == 0
		}
		if a.sec.Delisted != b.sec.Delisted {
			return !a.sec.Delisted
		}
		if a.n != b.n {
			return a.n < b.n
		}
		return a.sec.Code < b.sec.Code
	})
	out := make([]Security, 0, min(limit, len(hits)))
	for _, h := range hits {
		if len(out) >= limit {
			break
		}
		out = append(out, h.sec)
	}
	return out, nil
}
