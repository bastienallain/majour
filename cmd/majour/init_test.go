package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/bastienallain/majour/internal/config"
	"github.com/bastienallain/majour/internal/topgrade"
)

func step(key string, cmds ...string) topgrade.Step {
	return topgrade.Step{Key: key, Sections: []topgrade.Section{{Title: key, Commands: cmds}}}
}

var detected = []topgrade.Step{
	step("brew_formula", "/opt/homebrew/bin/brew update", "/opt/homebrew/bin/brew upgrade --formula"),
	{Key: "containers", Sections: []topgrade.Section{{Title: "Containers"}}, Failed: true},
	step("mise", "/Users/x/.local/bin/mise upgrade"),
	step("system", "softwareupdate --install --all"),
	{Key: "tldr", Sections: []topgrade.Section{{Title: "tldr"}}, Failed: true},
}

func TestSuggestFirstRun(t *testing.T) {
	got := suggest(detected, config.Options{}, false)
	if want := []string{"brew_formula", "mise"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v (cautioned and failed steps start unticked)", got, want)
	}
}

func TestSuggestKeepsPreviousSelection(t *testing.T) {
	previous := config.Options{Only: []string{"system", "mise", "gone_since"}}
	got := suggest(detected, previous, true)
	if want := []string{"mise", "system"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestInDetectedOrder(t *testing.T) {
	got := inDetectedOrder(detected, []string{"system", "brew_formula"})
	if want := []string{"brew_formula", "system"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLabel(t *testing.T) {
	for _, tc := range []struct {
		step topgrade.Step
		want string
	}{
		{detected[0], "brew_formula — brew update; brew upgrade --formula"},
		{detected[1], "containers — needs the container runtime running: could not be checked (is the tool running?)"},
		{detected[3], "system — full operating system update: softwareupdate --install --all"},
		{detected[4], "tldr — could not be checked (is the tool running?)"},
		{topgrade.Step{Key: "x", Sections: []topgrade.Section{{Title: "Some Tool"}}}, "x — Some Tool"},
	} {
		if got := label(tc.step); got != tc.want {
			t.Errorf("label(%s) = %q, want %q", tc.step.Key, got, tc.want)
		}
	}
}

func TestLabelIsTruncated(t *testing.T) {
	long := step("long", "/bin/tool "+strings.Repeat("a", 2*labelWidth))
	if got := []rune(label(long)); len(got) != labelWidth || got[len(got)-1] != '…' {
		t.Errorf("label has %d runes, want %d ending with an ellipsis", len(got), labelWidth)
	}
}
