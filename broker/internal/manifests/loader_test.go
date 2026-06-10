package manifests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDir(t *testing.T) {
	idx, err := LoadDir("../../testdata/runbooks")
	if err != nil {
		t.Fatalf("LoadDir returned error: %v", err)
	}

	if len(idx.ByID) != 1 {
		t.Fatalf("expected 1 manifest, got %d", len(idx.ByID))
	}

	if _, ok := idx.ByID["ssh.host_diagnose"]; !ok {
		t.Fatalf("expected ssh.host_diagnose to be loaded")
	}
}

func TestLoadDirRejectsDuplicateIDs(t *testing.T) {
	dir := t.TempDir()
	manifest := `id: duplicate
title: Duplicate
kind: k8s.release
description: test
required_inputs: [namespace]
optional_inputs: []
access: {mode: read_only}
execution: {adapter: k8s}
`
	for _, name := range []string{"one.yaml", "two.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := LoadDir(dir); err == nil || !strings.Contains(err.Error(), "duplicate runbook id") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestLoadDirRejectsUnknownFieldsAndWriteMode(t *testing.T) {
	tests := []string{
		`id: invalid
title: Invalid
kind: k8s.release
description: test
required_inputs: [namespace]
optional_inputs: []
access: {mode: read_only}
execution: {adapter: k8s}
unknown_field: true
`,
		`id: invalid
title: Invalid
kind: k8s.release
description: test
required_inputs: [namespace]
optional_inputs: []
access: {mode: write}
execution: {adapter: k8s}
`,
	}
	for i, manifest := range tests {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "invalid.yaml"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadDir(dir); err == nil {
			t.Fatalf("case %d: expected validation error", i)
		}
	}
}
