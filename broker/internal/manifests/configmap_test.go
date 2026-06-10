package manifests

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDirSkipsKubernetesConfigMapProjectionDirectories(t *testing.T) {
	root := t.TempDir()
	projected := filepath.Join(root, "..2026_06_10")
	if err := os.Mkdir(projected, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`id: k8s.release_diagnose
title: Diagnose
kind: k8s.release
description: test
required_inputs: [namespace, workload]
optional_inputs: [container]
access: {mode: read_only}
execution: {adapter: k8s, provider: in_cluster}
`)
	target := filepath.Join(projected, "release.yaml")
	if err := os.WriteFile(target, manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "release.yaml")); err != nil {
		t.Fatal(err)
	}
	index, err := LoadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(index.ByID) != 1 {
		t.Fatalf("expected one projected manifest, got %d", len(index.ByID))
	}
}
