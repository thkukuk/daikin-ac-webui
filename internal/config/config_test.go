package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "does-not-exist.yaml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != ":8443" {
		t.Errorf("Listen = %q, want :8443", cfg.Listen)
	}
	if !cfg.Discovery.Enabled {
		t.Error("Discovery.Enabled = false, want true (default)")
	}
}

func TestLoadOverridesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := []byte(`
listen: ":9443"
tls:
  cert: /tmp/cert.pem
  key: /tmp/key.pem
auth:
  username: admin
  passwordHash: "$2a$10$abcdefghijklmnopqrstuv"
devices:
  - name: "Living Room"
    address: 192.168.1.50
discovery:
  enabled: false
pollIntervalSeconds: 30
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("writing test config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != ":9443" {
		t.Errorf("Listen = %q, want :9443", cfg.Listen)
	}
	if len(cfg.Devices) != 1 || cfg.Devices[0].Address != "192.168.1.50" {
		t.Errorf("Devices = %+v, want one device at 192.168.1.50", cfg.Devices)
	}
	if cfg.Discovery.Enabled {
		t.Error("Discovery.Enabled = true, want false (overridden)")
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

func TestValidateRequiresTLSAndAuth(t *testing.T) {
	cfg := defaults()
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for missing TLS/auth config")
	}
}

func TestNormalizeBasePath(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "/": "", "daikin": "/daikin", "/daikin": "/daikin",
		"/daikin/": "/daikin", "/home/daikin/": "/home/daikin",
	} {
		got, err := NormalizeBasePath(in)
		if err != nil || got != want {
			t.Errorf("NormalizeBasePath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"//evil.example", "/a/../b", "/a?b", "/a b", `/a"b`} {
		if _, err := NormalizeBasePath(in); err == nil {
			t.Errorf("NormalizeBasePath(%q): expected error", in)
		}
	}
}
