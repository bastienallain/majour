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
