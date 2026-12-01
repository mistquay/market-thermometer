package config

import "testing"

func TestNormalizeHostAcceptsPortAndIPv6Port(t *testing.T) {
	for input, want := range map[string]string{
		"a.com:8443":   "a.com",
		"[::1]:8080":   "::1",
		"Example.COM.": "example.com",
	} {
		if got := NormalizeHost(input); got != want {
			t.Fatalf("NormalizeHost(%q) = %q, want %q", input, got, want)
		}
	}
}
