package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/TencentCloudAgentRuntime/ags-cli/internal/config"
)

func TestSessionEndpoint_FromEnvironmentDoesNotOverrideCloudEndpoint(t *testing.T) {
	resetConfig(t)
	t.Setenv("AGR_SESSION_ENDPOINT", "http://session.internal:8080")
	t.Setenv("AGR_CLOUD_ENDPOINT", "ags.example.test")

	if err := config.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}

	if got := config.GetSessionEndpoint(); got != "http://session.internal:8080" {
		t.Fatalf("session endpoint = %q, want http://session.internal:8080", got)
	}
	if got := config.GetCloudEndpoint(); got != "ags.example.test" {
		t.Fatalf("cloud endpoint = %q, want ags.example.test", got)
	}
}

func TestSessionEndpoint_FromConfigFile(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "agr.toml")
	body := []byte("session_endpoint = \"http://session.example.test:8080\"\n")
	if err := os.WriteFile(cfg, body, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	config.SetConfigFile(cfg)
	if err := config.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}

	if got := config.GetSessionEndpoint(); got != "http://session.example.test:8080" {
		t.Fatalf("session endpoint = %q", got)
	}
}

func TestSessionEndpoint_RejectsInvalidValues(t *testing.T) {
	cases := []string{
		"session.example.com",
		"http://session.example.com/path",
		"http://session example.com",
	}
	for _, c := range cases {
		resetConfig(t)
		config.SetSessionEndpoint(c)
		if err := config.ValidateBasics(); err == nil {
			t.Errorf("expected validation error for %q", c)
		}
	}
}
