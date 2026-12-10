package store

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	ds "market-thermometer/internal/datasource"
)

// V11 资讯分类（方案 9.3，规则版）。分类在入库时计算并落库（news_item.category），
// LLM 板块标签晚到时在 SaveNewsLLMTag 里重算；“与我相关”不落库，查询时按自选与持仓求交集。
const (
	NewsCatAnnouncement = "announcement" // 公司公告
	NewsCatMacro        = "macro"        // 宏观
	NewsCatIndustry     = "industry"     // 行业
	NewsCatOverseas     = "overseas"     // 海外
	NewsCatCrypto       = "crypto"       // 加密
	NewsCatMarket       = "market"       // 市场（其余）
	// NewsCatMine 只用于查询与通知阈值：关联自选或持仓的资讯。
	NewsCatMine = "mine"
)

// NewsCategories 是落库的分类（不含查询时才有的“与我相关”），顺序即前端展示顺序。
var NewsCategories = []string{NewsCatMacro, NewsCatAnnouncement, NewsCatIndustry, NewsCatOverseas, NewsCatCrypto, NewsCatMarket}

// IsNewsCategory 判断是否为可落库的分类。
func IsNewsCategory(v string) bool { return slices.Contains(NewsCategories, v) }

// 海外关键词：先于宏观判断，“欧洲央行”这类词不会被“央行”误归到宏观。
// 美联储、非农按方案 9.3 的宏观关键词表归宏观，因此不放在这里。
var newsOverseasKeywords = []string{
	"美股", "纳指", "纳斯达克", "道指", "道琼斯", "标普", "港股", "恒指", "恒生", "中概股", "欧股", "日经", "韩股",
	"欧洲央行", "日本央行", "日银", "英国央行", "英格兰银行", "欧元区", "美债", "美元指数", "白宫", "特朗普",
	"美国", "日本", "欧盟", "英国", "德国", "法国", "俄罗斯", "乌克兰", "以色列", "伊朗", "中东", "海外市场",
}

// 宏观关键词（方案 9.3 的表加若干常见口径）。
var newsMacroKeywords = []string{
	"央行", "人民银行", "降准", "降息", "加息", "LPR", "CPI", "PPI", "PMI", "GDP", "社融", "M2", "国常会", "国务院",
	"财政部", "发改委", "统计局", "外汇局", "美联储", "非农", "专项债", "MLF", "逆回购", "存款准备金", "政治局", "经济工作会议",
}

// 行业关键词：板块表（通达信行业）为空时的兜底；板块名命中同样归行业。
var newsIndustryKeywords = []string{
	"半导体", "芯片", "光伏", "储能", "锂电", "新能源车", "新能源汽车", "汽车", "白酒", "医药", "创新药", "医疗器械", "银行业",
	"券商", "保险业", "房地产", "地产", "煤炭", "钢铁", "有色", "稀土", "军工", "算力", "光模块", "人工智能", "机器人",
	"消费电子", "航运", "电力", "家电", "养殖", "生猪", "化工", "通信", "游戏", "传媒", "旅游", "航空",
}

// newsCategoryText 是分类用的文本：标题加正文前 120 个字（正文很长的汇总稿只看开头，避免误命中）。
func newsCategoryText(item ds.NewsItem) string {
	content := item.Content
	if utf8.RuneCountInString(content) > 120 {
		content = string([]rune(content)[:120])
	}
	return strings.ToUpper(item.Title + " " + content)
}

func containsAny(text string, words []string) bool {
	for _, w := range words {
		if w != "" && strings.Contains(text, strings.ToUpper(w)) {
			return true
		}
	}
	return false
}

// ClassifyNews 按规则给一条资讯分类。industryNames 为行业板块名（可为空）。
// 顺序：加密（含交易所公告）→ 公司公告 → 海外 → 宏观 → 行业 → 市场。
func ClassifyNews(item ds.NewsItem, industryNames []string) string {
	if item.Market == "crypto" {
		return NewsCatCrypto
	}
	if slices.Contains(item.Tags, "announcement") || item.Source == "eastmoney_notice" || item.Source == "cninfo_notice" {
		return NewsCatAnnouncement
	}
	if item.Source == "tdx_unusual" {
		return NewsCatMarket
	}
	text := newsCategoryText(item)
	if item.Market == "us" || item.Market == "hk" || containsAny(text, newsOverseasKeywords) {
		return NewsCatOverseas
	}
	if containsAny(text, newsMacroKeywords) {
		return NewsCatMacro
	}
	if len(item.LLMsectors) > 0 || containsAny(text, industryNames) || containsAny(text, newsIndustryKeywords) {
		return NewsCatIndustry
	}
	return NewsCatMarket
}

// newsIndustryNames 返回用于分类的行业板块名（进程内缓存 1 小时）。名称少于 2 个字或是“综合、其他”这类泛称的跳过。
func (s *Store) newsIndustryNames(ctx context.Context) []string {
	s.newsCatMu.Lock()
	defer s.newsCatMu.Unlock()
	if s.newsIndustry != nil && time.Since(s.newsIndustryAt) < time.Hour {
		return s.newsIndustry
	}
	names := []string{}
	if boards, err := s.Boards(ctx, BoardIndustry); err == nil {
		for _, b := range boards {
			name := strings.TrimSpace(b.Name)
			name = strings.TrimSuffix(name, "Ⅱ")
			name = strings.TrimSuffix(name, "Ⅲ")
			if utf8.RuneCountInString(name) < 2 || strings.Contains(name, "综合") || strings.Contains(name, "其他") || strings.Contains(name, "其它") {
				continue
			}
			names = append(names, name)
		}
	}
	s.newsIndustry, s.newsIndustryAt = uniqueStrings(names), time.Now()
	return s.newsIndustry
}
