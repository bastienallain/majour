package main

import "testing"

func TestUpdates(t *testing.T) {
	for _, real := range [][]string{nil, {"--yes"}, {"--only", "mise"}, {"-r", "wet"}, {"--run-type", "damp"}, {"-v"}} {
		if !updates(real) {
			t.Errorf("%v is a real update and must reset the reminder", real)
		}
	}
	for _, not := range [][]string{
		{"--dry-run"}, {"-n"}, {"--only", "mise", "-n"}, {"--run-type", "dry"}, {"-r", "dry"},
		{"--run-type=dry"}, {"--help"}, {"-h"}, {"--version"}, {"-V"}, {"--edit-config"}, {"--config-reference"},
	} {
		if updates(not) {
			t.Errorf("%v updates nothing and must not reset the reminder", not)
		}
	}
}

func TestRunEnv(t *testing.T) {
	base := []string{"PATH=/bin"}
	if got := runEnv(base, ""); len(got) != 1 {
		t.Errorf("no manager chosen: got %v, want the environment unchanged", got)
	}
	got := runEnv(base, "bun")
	if len(got) != 2 || got[1] != "MISE_NPM_PACKAGE_MANAGER=bun" {
		t.Errorf("got %v, want the mise setting appended", got)
	}
	if len(base) != 1 {
		t.Errorf("the caller's environment was modified: %v", base)
	}
	exported := []string{"PATH=/bin", "MISE_NPM_PACKAGE_MANAGER=pnpm"}
	if got := runEnv(exported, "bun"); len(got) != 2 || got[1] != "MISE_NPM_PACKAGE_MANAGER=pnpm" {
		t.Errorf("got %v, want the exported value kept", got)
	}
}
