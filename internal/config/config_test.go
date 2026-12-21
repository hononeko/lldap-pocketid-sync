package config

import (
	"testing"
	"time"
)

func envMap(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func baseEnv() map[string]string {
	return map[string]string{ // #nosec G101 -- synthetic unit test fixture
		"DATABASE_URL":           "postgres://testuser@127.0.0.1:5432/lldap",
		"POCKETID_URL":           "http://pocket-id.security.svc.cluster.local:1411/",
		"POCKETID_CLIENT_ID":     "lldap-sync-trigger",
		"POCKETID_CLIENT_SECRET": "test-client-secret",
	}
}

func TestLoadFromDefaults(t *testing.T) {
	cfg, err := LoadFrom(envMap(baseEnv()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.PGChannel != "lldap_changed" {
		t.Fatalf("got channel %q, want lldap_changed", cfg.PGChannel)
	}
	if cfg.PocketIDURL != "http://pocket-id.security.svc.cluster.local:1411" {
		t.Fatalf("trailing slash not trimmed: %q", cfg.PocketIDURL)
	}
	if cfg.PocketIDTokenURL != "http://pocket-id.security.svc.cluster.local:1411/api/oidc/token" {
		t.Fatalf("unexpected token URL: %q", cfg.PocketIDTokenURL)
	}
	if cfg.ListenAddr != ":8080" {
		t.Fatalf("unexpected listen addr: %q", cfg.ListenAddr)
	}
	if cfg.DebounceDuration != 3*time.Second {
		t.Fatalf("unexpected debounce: %v", cfg.DebounceDuration)
	}
	if cfg.SyncTimeout != 30*time.Second {
		t.Fatalf("unexpected sync timeout: %v", cfg.SyncTimeout)
	}
	if !cfg.TriggerOnStart {
		t.Fatal("expected TriggerOnStart=true by default")
	}
}

func TestLoadFromOverrides(t *testing.T) {
	env := baseEnv()
	env["PG_CHANNEL"] = "custom_chan_1"
	env["POCKETID_TOKEN_URL"] = "https://id.kerrlab.app/api/oidc/token"
	env["POCKETID_SCOPE"] = "config:write"
	env["LISTEN_ADDR"] = "127.0.0.1:9090"
	env["DEBOUNCE_DURATION"] = "5s"
	env["SYNC_TIMEOUT"] = "15s"
	env["TRIGGER_ON_START"] = "false"

	cfg, err := LoadFrom(envMap(env))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.PGChannel != "custom_chan_1" || cfg.PocketIDScope != "config:write" || cfg.ListenAddr != "127.0.0.1:9090" {
		t.Fatalf("unexpected overrides: %+v", cfg)
	}
	if cfg.DebounceDuration != 5*time.Second || cfg.SyncTimeout != 15*time.Second || cfg.TriggerOnStart {
		t.Fatalf("unexpected timing/bool overrides: %+v", cfg)
	}
}

func TestLoadFromValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]string)
	}{
		{"missing database", func(m map[string]string) { delete(m, "DATABASE_URL") }},
		{"missing pocketid url", func(m map[string]string) { delete(m, "POCKETID_URL") }},
		{"bad pocketid scheme", func(m map[string]string) { m["POCKETID_URL"] = "ftp://pocket-id" }},
		{"bad token url", func(m map[string]string) { m["POCKETID_TOKEN_URL"] = "not-a-url" }},
		{"missing client id", func(m map[string]string) { delete(m, "POCKETID_CLIENT_ID") }},
		{"missing client secret", func(m map[string]string) { delete(m, "POCKETID_CLIENT_SECRET") }},
		{"invalid channel", func(m map[string]string) { m["PG_CHANNEL"] = "bad; DROP TABLE users;" }},
		{"invalid debounce", func(m map[string]string) { m["DEBOUNCE_DURATION"] = "-1s" }},
		{"invalid sync timeout", func(m map[string]string) { m["SYNC_TIMEOUT"] = "0s" }},
		{"invalid trigger bool", func(m map[string]string) { m["TRIGGER_ON_START"] = "nope" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := baseEnv()
			tc.mutate(env)
			if _, err := LoadFrom(envMap(env)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
