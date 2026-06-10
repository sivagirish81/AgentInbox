package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateRejectsEmptyNamespaceAllowlist(t *testing.T) {
	cfg := Default()
	cfg.Kubernetes.AllowedNamespaces = nil
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "allowedNamespaces") {
		t.Fatalf("expected namespace validation error, got %v", err)
	}
	cfg.Kubernetes.AllowAllNamespaces = true
	if err := cfg.Validate(); err != nil {
		t.Fatalf("explicit development allow-all should validate: %v", err)
	}
}

func TestLoadRejectsInvalidBounds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broker.yaml")
	if err := os.WriteFile(path, []byte("kubernetes:\n  maximumPods: 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected invalid maximumPods")
	}
}

func TestLegacyConfigurationKeysRemainSupported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broker.yaml")
	data := "listen_address: ':9090'\nrunbooks_dir: /runbooks\nstore_path: /state/jobs.json\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.ListenAddress != ":9090" || cfg.Runbooks.Directory != "/runbooks" || cfg.Store.Path != "/state/jobs.json" {
		t.Fatalf("legacy keys not applied: %#v", cfg)
	}
}
