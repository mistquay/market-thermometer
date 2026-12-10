package config

import (
	"strings"
	"testing"
)

func TestMaskURLUserinfo(t *testing.T) {
	cases := map[string]string{
		"":                                   "",
		"http://localhost:7890":              "http://localhost:7890",
		"http://u:p@localhost:7890":          "http://" + SecretMask + "@localhost:7890",
		"socks5://only-user@10.0.0.1:1080/x": "socks5://" + SecretMask + "@10.0.0.1:1080/x",
		"::not a url with @ sign":            SecretMask,
	}
	for in, want := range cases {
		if got := MaskURLUserinfo(in); got != want {
			t.Errorf("MaskURLUserinfo(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRestoreMaskedConfig(t *testing.T) {
	prev := Default()
	prev.HTTPProxy = "http://fixture-user:fixture-pass@localhost:7890"
	prev.Stocks.Options["fixture"] = map[string]any{"apiToken": "fixture-token", "interval_ms": 400}
	masked := prev.Masked()
	if strings.Contains(masked.HTTPProxy, "fixture-pass") || masked.Stocks.Options["fixture"]["apiToken"] != SecretMask {
		t.Fatalf("masked = %q %v", masked.HTTPProxy, masked.Stocks.Options["fixture"])
	}
	if prev.Stocks.Options["fixture"]["apiToken"] != "fixture-token" {
		t.Fatal("Masked must not modify the receiver")
	}
	masked.RestoreMasked(prev)
	if masked.HTTPProxy != prev.HTTPProxy || masked.Stocks.Options["fixture"]["apiToken"] != "fixture-token" {
		t.Fatalf("restore = %q %v", masked.HTTPProxy, masked.Stocks.Options["fixture"])
	}

	moved := prev.Masked()
	moved.HTTPProxy = "http://" + SecretMask + "@proxy.example:8080"
	moved.RestoreMasked(prev)
	if moved.HTTPProxy != "http://fixture-user:fixture-pass@proxy.example:8080" {
		t.Fatalf("host change keeps credentials: %q", moved.HTTPProxy)
	}

	noPrev := prev.Masked()
	noPrev.RestoreMasked(nil)
	if strings.Contains(noPrev.HTTPProxy, SecretMask) {
		t.Fatalf("mask without stored value must be dropped: %q", noPrev.HTTPProxy)
	}
	if _, ok := noPrev.Stocks.Options["fixture"]["apiToken"]; ok {
		t.Fatal("masked option without stored value must be dropped")
	}
}

func TestRedactURL(t *testing.T) {
	if got, ok := RedactURL("https://u:p@example.com/a?token=x#f"); !ok || got != "https://example.com/a" {
		t.Fatalf("RedactURL = %q %v", got, ok)
	}
	if _, ok := RedactURL("not a url"); ok {
		t.Fatal("unparsable URL accepted")
	}
}
