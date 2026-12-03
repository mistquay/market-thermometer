package news

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestParseFixturesNormalizesNews(t *testing.T) {
	root := filepath.Join("testdata")
	body, err := os.ReadFile(filepath.Join(root, "eastmoney.json"))
	if err != nil {
		t.Fatal(err)
	}
	items, cursor, err := parseJSON("eastmoney_101", body)
	if err != nil {
		t.Fatal(err)
	}
	if cursor != "123456" || len(items) != 1 || items[0].Codes[0] != "sh600000" || items[0].URL != "" || items[0].Content != "摘要 正文" {
		t.Fatalf("eastmoney parse=%+v cursor=%q", items, cursor)
	}
	body, err = os.ReadFile(filepath.Join(root, "sina.json"))
	if err != nil {
		t.Fatal(err)
	}
	items, _, err = parseJSON("sina_724", body)
	if err != nil || len(items) != 1 || items[0].Market != "cn" {
		t.Fatalf("sina parse=%+v err=%v", items, err)
	}
	body, err = os.ReadFile(filepath.Join(root, "rss.xml"))
	if err != nil {
		t.Fatal(err)
	}
	items, _, err = parseRSS("coindesk_rss", body)
	if err != nil || len(items) != 1 || items[0].Content != "Plain text" || items[0].URL == "" {
		t.Fatalf("rss parse=%+v err=%v", items, err)
	}
	encoded, _ := json.Marshal(items)
	if len(encoded) == 0 {
		t.Fatal("empty fixture output")
	}
}

func TestNormalizeCodePrefixTable(t *testing.T) {
	checks := map[string]string{"1.600000": "sh600000", "0.000001": "sz000001", "2.830000": "bj830000"}
	for input, want := range checks {
		parts := []rune(input)
		got := normalizeCode(string(parts[2:]), string(parts[0]))
		if got != want {
			t.Fatalf("%s got %s want %s", input, got, want)
		}
	}
}
