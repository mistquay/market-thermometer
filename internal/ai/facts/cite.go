package facts

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Options 是核对器的可调参数（零值用默认）。
type Options struct {
	// VoidRatio：删除句子占比超过它时整段作废，默认 1/3。
	VoidRatio float64
	// RelTol：在“按显示精度四舍五入”之外再放宽的相对容差，默认 0.5%。
	RelTol float64
}

func (o Options) normalized() Options {
	if o.VoidRatio <= 0 || o.VoidRatio >= 1 {
		o.VoidRatio = 1.0 / 3
	}
	if o.RelTol <= 0 || o.RelTol > 0.1 {
		o.RelTol = 0.005
	}
	return o
}

// 删除原因。
const (
	ReasonForbidden  = "禁用句式"
	ReasonBadCite    = "引用了不存在的事实"
	ReasonNoCite     = "数字没有引用"
	ReasonMismatch   = "数字与被引用事实对不上"
	ReasonTextCiteNo = "引用的事实没有数值"
)

// Removal 是一条被删除的句子与原因（写日志用）。
type Removal struct {
	Sentence string `json:"sentence"`
	Reason   string `json:"reason"`
}

// Result 是核对结果。Text 保留 [F#] 标记，前端据此渲染可悬停的引用。
type Result struct {
	Text      string    `json:"text"`
	Cites     []string  `json:"cites"`
	Sentences int       `json:"sentences"`
	Removed   []Removal `json:"removed"`
	// Voided：删除过多或结论句被删，整段作废，调用方应退回规则版。
	Voided bool `json:"voided"`
}

var (
	citeRe   = regexp.MustCompile(`\[\s*(F\d+(?:\s*[,，、]\s*F\d+)*)\s*\]`)
	citeIDRe = regexp.MustCompile(`F\d+`)
	bulletRe = regexp.MustCompile(`^\s*(?:[-*•·]\s*|\d{1,2}[.、)）]\s*|（\d{1,2}）\s*)`)
	// 数字：可选符号、整数（可带千分位）、可选小数，后跟可选数量级与单位。
	numberRe = regexp.MustCompile(`([+\-−－＋]?)(\d{1,3}(?:,\d{3})+|\d+)(\.\d+)?\s*(万亿|亿|万)?\s*(个百分点|百分点|个基点|基点|bp|元|家|只|个|股|手|次|点|倍|%|％)?`)
	// 不参与核对的数字：日期、时刻、期限、名称里的数字、序号。替换成空格后再抽数字。
	exemptRes = []*regexp.Regexp{
		regexp.MustCompile(`\d{4}\s*[-/.年]\s*\d{1,2}\s*[-/.月]\s*\d{1,2}\s*日?`),
		regexp.MustCompile(`\d{4}\s*年(?:\s*\d{1,2}\s*月)?`),
		regexp.MustCompile(`\d{1,2}\s*月\s*\d{1,2}\s*[日号]`),
		regexp.MustCompile(`\d{1,2}[:：]\d{2}(?:[:：]\d{2})?`),
		regexp.MustCompile(`(?:近|过去|最近|前|后|未来|连续)?\s*\d+\s*(?:个)?\s*(?:交易日|自然日|日|天|周|个月|年)(?:均线|线)?`),
		regexp.MustCompile(`(?:沪深|上证|深证|中证|科创|创业板|北证|国证|中小|恒生|标普|纳斯达克|纳指|道琼斯|日经|富时|中概|MSCI)\s*[A-Za-z]?\s*\d+`),
		regexp.MustCompile(`[A-Za-z]+\d+[A-Za-z]*`),
		regexp.MustCompile(`\d+[A-Za-z]{1,3}\b`),
		regexp.MustCompile(`第\s*\d+`),
		regexp.MustCompile(`(?:前|后|Top|TOP|top)\s*\d+\s*(?:名|位|大)`),
	}
	forbiddenRes = []*regexp.Regexp{
		regexp.MustCompile(`目标价|目标位|目标点位`),
		regexp.MustCompile(`(?:买入|卖出|买进|卖掉|加仓|减仓|建仓|清仓|抛售)\s*[0-9一二两三四五六七八九十百千万]+\s*(?:股|手)`),
		regexp.MustCompile(`(?:建议|推荐|应当|应该|可以|务必)\s*(?:立即|马上|尽快|逢低|逢高)?\s*(?:买入|卖出|买进|抄底|清仓|满仓|加仓|减仓|建仓|抛售)`),
		regexp.MustCompile(`保证(?:收益|盈利|赚钱|回报|上涨)|稳赚|包赚|必涨|必然上涨|肯定上涨|无风险收益|保本保收益`),
	}
)

// Forbidden 报告文本是否含禁用句式（目标价、买卖股数、买卖指令、保证收益）。
func Forbidden(text string) bool {
	for _, re := range forbiddenRes {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

// CiteIDs 按出现顺序返回文本里引用的事实编号（去重）。
func CiteIDs(text string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, m := range citeRe.FindAllStringSubmatch(text, -1) {
		for _, id := range citeIDRe.FindAllString(m[1], -1) {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// Cite 核对 text 里的数字与引用。pack 为 nil 时视为空事实包（任何数字都对不上）。
func Cite(text string, pack *Pack, opt Options) Result {
	opt = opt.normalized()
	if pack == nil {
		pack = &Pack{}
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	res := Result{Cites: []string{}, Removed: []Removal{}}
	seen := map[string]bool{}
	var out []string
	firstContent := true
	headRemoved := false
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		prefix := bulletRe.FindString(line)
		body := line[len(prefix):]
		var kept strings.Builder
		lineHad, lineKept := false, false
		for _, sentence := range splitSentences(body) {
			if !hasContent(sentence) {
				kept.WriteString(sentence)
				continue
			}
			lineHad = true
			res.Sentences++
			ids, reason := checkSentence(sentence, pack, opt)
			if reason != "" {
				res.Removed = append(res.Removed, Removal{Sentence: strings.TrimSpace(sentence), Reason: reason})
				continue
			}
			lineKept = true
			kept.WriteString(sentence)
			for _, id := range ids {
				if !seen[id] {
					seen[id] = true
					res.Cites = append(res.Cites, id)
				}
			}
		}
		if lineHad && firstContent {
			firstContent = false
			headRemoved = !lineKept
		}
		if lineKept {
			out = append(out, strings.TrimRight(prefix+strings.TrimSpace(kept.String()), " "))
		}
	}
	res.Text = strings.Join(out, "\n")
	removed := float64(len(res.Removed))
	res.Voided = res.Sentences == 0 || res.Text == "" || headRemoved || removed > opt.VoidRatio*float64(res.Sentences)
	return res
}

// checkSentence 返回句子引用的事实编号；不通过时返回删除原因。
func checkSentence(sentence string, pack *Pack, opt Options) ([]string, string) {
	if Forbidden(sentence) {
		return nil, ReasonForbidden
	}
	var ids []string
	for _, m := range citeRe.FindAllStringSubmatch(sentence, -1) {
		for _, id := range citeIDRe.FindAllString(m[1], -1) {
			if _, ok := pack.Get(id); !ok {
				return nil, ReasonBadCite
			}
			ids = append(ids, id)
		}
	}
	masked := citeRe.ReplaceAllStringFunc(sentence, blank)
	for _, re := range exemptRes {
		masked = re.ReplaceAllStringFunc(masked, blank)
	}
	for _, m := range numberRe.FindAllStringSubmatchIndex(masked, -1) {
		n := parseNumber(masked, m)
		if n.code {
			continue
		}
		if len(ids) == 0 {
			return nil, ReasonNoCite
		}
		matched, anyNumeric := false, false
		for _, id := range ids {
			f, _ := pack.Get(id)
			if !f.Numeric() {
				continue
			}
			anyNumeric = true
			if matches(n, f, opt) {
				matched = true
				break
			}
		}
		if !anyNumeric {
			return nil, ReasonTextCiteNo
		}
		if !matched {
			return nil, ReasonMismatch
		}
	}
	return ids, ""
}

func blank(s string) string { return strings.Repeat(" ", utf8.RuneCountInString(s)) }

// splitSentences 按中文句末标点（。！？；）与英文 !?; 切句；小数点不切。
// 紧跟在句末标点后的 [F#] 归入前一句（模型常把引用放在句号后面）。
func splitSentences(body string) []string {
	var out []string
	start := 0
	i := 0
	for i < len(body) {
		r, size := utf8.DecodeRuneInString(body[i:])
		i += size
		if !strings.ContainsRune("。！？；!?;", r) {
			continue
		}
		// 吸收紧随的右引号、右括号与引用标记。
		for i < len(body) {
			r2, s2 := utf8.DecodeRuneInString(body[i:])
			if strings.ContainsRune("”’）)」", r2) {
				i += s2
				continue
			}
			if loc := citeRe.FindStringIndex(body[i:]); loc != nil && loc[0] == 0 {
				i += loc[1]
				continue
			}
			break
		}
		out = append(out, body[start:i])
		start = i
	}
	if start < len(body) {
		out = append(out, body[start:])
	}
	return out
}

func hasContent(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

type number struct {
	value    float64 // 带符号（只有显式符号时为负）
	signed   bool    // 写了显式正负号
	decimals int
	scale    float64 // 万 / 亿 / 万亿
	unit     string
	code     bool // 六位证券代码之类的标识，不核对
}

func parseNumber(s string, m []int) number {
	sign := s[m[2]:m[3]]
	intPart := strings.ReplaceAll(s[m[4]:m[5]], ",", "")
	frac := ""
	if m[6] >= 0 {
		frac = s[m[6]:m[7]]
	}
	scaleText, unit := "", ""
	if m[8] >= 0 {
		scaleText = s[m[8]:m[9]]
	}
	if m[10] >= 0 {
		unit = s[m[10]:m[11]]
	}
	v, _ := strconv.ParseFloat(intPart+frac, 64)
	n := number{value: v, decimals: max(len(frac)-1, 0), scale: 1, unit: unit}
	switch sign {
	case "-", "−", "－":
		n.value, n.signed = -v, true
	case "+", "＋":
		n.signed = true
	}
	switch scaleText {
	case "万":
		n.scale = 1e4
	case "亿":
		n.scale = 1e8
	case "万亿":
		n.scale = 1e12
	}
	if n.unit == "％" {
		n.unit = "%"
	}
	if sign == "" && frac == "" && scaleText == "" && unit == "" && len(intPart) == 6 && !strings.Contains(s[m[4]:m[5]], ",") {
		n.code = true
	}
	return n
}

type category int

const (
	catNone category = iota
	catMoney
	catCount
	catPct
	catPoint
	catMultiple
)

// factBase 把事实换算到基准单位（金额 → 元）。
func factBase(f Fact) (float64, category) {
	switch f.Unit {
	case UnitYuan:
		return f.Value, catMoney
	case UnitWanYuan:
		return f.Value * 1e4, catMoney
	case UnitYiYuan:
		return f.Value * 1e8, catMoney
	case UnitCount, UnitShares, UnitTimes, "个", "股", "手":
		return f.Value, catCount
	case UnitPct, UnitPP, "pp":
		return f.Value, catPct
	case UnitPoint:
		return f.Value, catPoint
	case UnitMultiple:
		return f.Value, catMultiple
	default:
		return f.Value, catNone
	}
}

func numberCategory(n number) category {
	switch n.unit {
	case "元":
		return catMoney
	case "家", "只", "个", "股", "手", "次":
		return catCount
	case "%", "百分点", "个百分点", "基点", "个基点", "bp":
		return catPct
	case "点":
		return catPoint
	case "倍":
		return catMultiple
	}
	return catNone
}

// matches 判断输出里的数字是否与事实一致：先换算单位，再按显示精度四舍五入比较（另加相对容差）；
// 没写正负号时按绝对值比较（“下跌 2.09%”对应 −2.09%），写了符号必须一致。
func matches(n number, f Fact, opt Options) bool {
	fb, fcat := factBase(f)
	ncat := numberCategory(n)
	x := n.value * n.scale
	unitStep := n.scale
	switch n.unit {
	case "基点", "个基点", "bp":
		x /= 100
		unitStep /= 100
	}
	switch {
	case ncat == catNone && n.scale == 1:
		fb = f.Value // 不带单位：按事实自己的单位比较（“461”对“461 亿元”）
	case ncat == catNone: // 只有数量级（“1.71 万亿”）：金额或家数
		if fcat != catMoney && fcat != catCount && fcat != catNone {
			return false
		}
	case fcat == catNone:
		// 事实没有单位：只比数值
	case ncat != fcat:
		return false
	}
	tol := 0.5*math.Pow10(-n.decimals)*unitStep + opt.RelTol*math.Abs(fb) + 1e-9*math.Max(1, math.Abs(fb))
	if n.signed {
		return math.Abs(x-fb) <= tol
	}
	return math.Abs(math.Abs(x)-math.Abs(fb)) <= tol
}
