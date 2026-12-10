package main

import (
	"flag"
	"io"
	"testing"

	"market-thermometer/internal/web"
)

func TestResolveProxyTrust(t *testing.T) {
	cases := []struct {
		name      string
		args      []string
		env       map[string]string
		wantTrust bool
		wantNets  int
		wantErr   bool
	}{
		{"defaults", nil, nil, false, 2, false},
		{"empty env keeps defaults", nil, map[string]string{"MT_TRUST_PROXY": "", "MT_TRUSTED_PROXIES": "  "}, false, 2, false},
		{"env enables", nil, map[string]string{"MT_TRUST_PROXY": "true", "MT_TRUSTED_PROXIES": "10.89.0.0/24"}, true, 1, false},
		{"env numeric bool", nil, map[string]string{"MT_TRUST_PROXY": "1"}, true, 2, false},
		{"flag beats env", []string{"-trust-proxy=false", "-trusted-proxies", "10.0.0.1,10.0.0.2,10.0.0.3"}, map[string]string{"MT_TRUST_PROXY": "true", "MT_TRUSTED_PROXIES": "10.89.0.0/24"}, false, 3, false},
		{"invalid bool", nil, map[string]string{"MT_TRUST_PROXY": "yes-please"}, false, 0, true},
		{"invalid cidr", nil, map[string]string{"MT_TRUSTED_PROXIES": "not-a-cidr"}, false, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fs := flag.NewFlagSet("serve", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			trust := fs.Bool("trust-proxy", false, "")
			nets := fs.String("trusted-proxies", web.DefaultTrustedProxies, "")
			if err := fs.Parse(tc.args); err != nil {
				t.Fatal(err)
			}
			getenv := func(k string) string { return tc.env[k] }
			gotTrust, gotNets, err := resolveProxyTrust(fs, *trust, *nets, getenv)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if gotTrust != tc.wantTrust || len(gotNets) != tc.wantNets {
				t.Fatalf("got trust=%v nets=%v, want trust=%v %d nets", gotTrust, gotNets, tc.wantTrust, tc.wantNets)
			}
		})
	}
}
