package config

import (
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	testCfg := `---
exporter:
  address: 127.0.0.1
  port: 9118
logging:
  level: trace
default_ns: 99.99.99.99
resolve:
  subdom.dom.test:
    nameservers:
      - 10.11.12.13
      - 10.11.12.14:5353
  nonameserver.com:
`
	cfg, err := Parse(strings.NewReader(testCfg))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.ListenAddress(); got != "127.0.0.1:9118" {
		t.Errorf("ListenAddress: Expected=127.0.0.1:9118, Got=%s", got)
	}
	if cfg.Logging.LevelStr != "trace" {
		t.Errorf("Logging.Level: Expected=trace, Got=%s", cfg.Logging.LevelStr)
	}
	if cfg.DefaultNS != "99.99.99.99:53" {
		t.Errorf("DefaultNS: Expected=99.99.99.99:53, Got=%s", cfg.DefaultNS)
	}
	want := map[string][]string{
		"subdom.dom.test":  {"10.11.12.13:53", "10.11.12.14:5353"},
		"nonameserver.com": {"99.99.99.99:53"},
	}
	if len(cfg.Resolve) != len(want) {
		t.Fatalf("Resolve: Expected %d domains, Got %d", len(want), len(cfg.Resolve))
	}
	for domain, ns := range want {
		if got := cfg.Resolve[domain].Nameservers; !slices.Equal(got, ns) {
			t.Errorf("Resolve[%s]: Expected=%v, Got=%v", domain, ns, got)
		}
	}
}

func TestParseDefaults(t *testing.T) {
	cfg, err := Parse(strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.ListenAddress(); got != "0.0.0.0:9117" {
		t.Errorf("ListenAddress: Expected=0.0.0.0:9117, Got=%s", got)
	}
	if cfg.Logging.LevelStr != "info" {
		t.Errorf("Logging.Level: Expected=info, Got=%s", cfg.Logging.LevelStr)
	}
	if cfg.DefaultNS != "8.8.8.8:53" {
		t.Errorf("DefaultNS: Expected=8.8.8.8:53, Got=%s", cfg.DefaultNS)
	}
}

func TestAddDNSPort(t *testing.T) {
	tests := map[string]string{
		"1.2.3.4":            "1.2.3.4:53",
		"1.2.3.4:5353":       "1.2.3.4:5353",
		"ns.example.com":     "ns.example.com:53",
		"2001:db8::1":        "[2001:db8::1]:53",
		"[2001:db8::1]":      "[2001:db8::1]:53",
		"[2001:db8::1]:5353": "[2001:db8::1]:5353",
	}
	for in, want := range tests {
		if got := addDNSPort(in); got != want {
			t.Errorf("addDNSPort(%q): Expected=%s, Got=%s", in, want, got)
		}
	}
}

func TestFlags(t *testing.T) {
	f, err := ParseFlags(nil)
	if err != nil {
		t.Fatal(err)
	}
	if f.Config != "config.yml" {
		t.Errorf("Unexpected config flag: Expected=config.yml, Got=%s", f.Config)
	}
	if f.Debug {
		t.Error("Unexpected debug flag: Expected=false, Got=true")
	}

	f, err = ParseFlags([]string{"-config", "/etc/foo.yml", "-debug"})
	if err != nil {
		t.Fatal(err)
	}
	if f.Config != "/etc/foo.yml" || !f.Debug {
		t.Errorf("Unexpected flags: %+v", f)
	}
}
