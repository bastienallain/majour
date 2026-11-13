package topgrade

import (
	"reflect"
	"testing"
)

// Fixtures are copied from topgrade 17.16.0 on macOS.

const shortHelp = `Usage: topgrade [OPTIONS]

Options:
      --no-ask-retry                  Do not ask what to do after a step fails
      --disable <STEP>...             Do not perform upgrades for the given steps [possible values: am, brew_cask, mise]
      --only <STEP>...                Perform only the specified steps [possible values: am, brew_cask, brew_formula, mise, self_update, uv]
  -y, --yes [<STEP>...]               Say yes to package manager's prompt [possible values: am, mise]
`

const longHelp = `      --only <STEP>...
          Perform only the specified steps

          [possible values: am, mise, uv]

      --custom-commands <NAME>...
`

func TestParseStepKeys(t *testing.T) {
	for name, tc := range map[string]struct {
		help string
		want []string
	}{
		"short": {shortHelp, []string{"am", "brew_cask", "brew_formula", "mise", "self_update", "uv"}},
		"long":  {longHelp, []string{"am", "mise", "uv"}},
	} {
		got, err := ParseStepKeys(tc.help)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
	if _, err := ParseStepKeys("Usage: something else"); err == nil {
		t.Error("expected an error when the help has no step list")
	}
}

func TestParseDryRun(t *testing.T) {
	for name, tc := range map[string]struct {
		out        string
		want       []Section
		wantFailed bool
	}{
		"one step": {
			out: `―― 13:07:30 - mise ――
Dry running: /Users/x/.local/bin/mise plugins update
Dry running: /Users/x/.local/bin/mise upgrade
―― 13:07:30 - Summary ――
mise: OK
`,
			want: []Section{{Title: "mise", Commands: []string{
				"/Users/x/.local/bin/mise plugins update",
				"/Users/x/.local/bin/mise upgrade",
			}}},
		},
		"step missing from the summary": {
			out: `―― 13:07:35 - uv ――
Dry running: /Users/x/.local/bin/uv self update
`,
			want: []Section{{Title: "uv", Commands: []string{"/Users/x/.local/bin/uv self update"}}},
		},
		"failed step": {
			out: `―― 13:07:37 - Containers ――
―― 13:07:37 - Summary ――
Containers: FAILED
`,
			want:       []Section{{Title: "Containers"}},
			wantFailed: true,
		},
		"terminal-wide separators and colour": {
			out: "\n── 12:47:48 - Brew ─────────────────────────────\n" +
				"Dry running: /opt/homebrew/bin/brew update\n" +
				"\x1b[31mERROR\x1b[0m something unrelated\n" +
				"── 12:47:48 - Brew - Cask ──────────────────────\n" +
				"Dry running: /opt/homebrew/bin/brew upgrade --cask\n" +
				"── 12:47:48 - Summary ──────────────────────────\n" +
				"Brew (ARM): OK\n",
			want: []Section{
				{Title: "Brew", Commands: []string{"/opt/homebrew/bin/brew update"}},
				{Title: "Brew - Cask", Commands: []string{"/opt/homebrew/bin/brew upgrade --cask"}},
			},
		},
		"no separator time": {
			out:  "―― tldr ――\nDry running: /opt/homebrew/bin/tldr --update\n",
			want: []Section{{Title: "tldr", Commands: []string{"/opt/homebrew/bin/tldr --update"}}},
		},
		"step that does not apply": {out: ""},
		"noise only":               {out: "2026-11-13 13:07:33.285 topgrade[1:2] Connection invalid\n"},
	} {
		got, failed := ParseDryRun(tc.out)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: sections = %#v, want %#v", name, got, tc.want)
		}
		if failed != tc.wantFailed {
			t.Errorf("%s: failed = %v, want %v", name, failed, tc.wantFailed)
		}
	}
}
