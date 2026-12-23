package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigOverridesAndValidation(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "scenarios.yaml")
	yamlBody := `
mode: once
rounds: 1
interval_ms: 10
scenarios:
  - name: checkout
    count: 20
  - name: self_call
    count: 3
`
	if err := os.WriteFile(cfgPath, []byte(yamlBody), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := buildRegistry()
	t.Setenv("SCENARIOS", "checkout:5,self_call:0")
	t.Setenv("ROUNDS", "2")

	cfg, err := loadConfig(cfgPath, reg, "", 0)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Rounds != 2 {
		t.Fatalf("expected rounds=2, got %d", cfg.Rounds)
	}
	if cfg.Scenarios[0].Count != 5 || cfg.Scenarios[1].Count != 0 {
		t.Fatalf("unexpected scenario counts: %+v", cfg.Scenarios)
	}

	// Unknown scenario should fail validation
	badPath := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(badPath, []byte("scenarios:\n  - name: nonexistent\n    count: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(badPath, reg, "", 0); err == nil {
		t.Fatal("expected error for unknown scenario")
	}
}
