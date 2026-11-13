package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseKind(t *testing.T) {
	for in, want := range map[string]Kind{"zsh": Zsh, "/bin/bash": Bash, "/opt/homebrew/bin/fish": Fish} {
		if got, ok := ParseKind(in); !ok || got != want {
			t.Errorf("ParseKind(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "/bin/sh", "nu", "pwsh"} {
		if _, ok := ParseKind(in); ok {
			t.Errorf("ParseKind(%q) should not be supported", in)
		}
	}
}

func TestValidAlias(t *testing.T) {
	for _, ok := range []string{"up", "maj", "up-all", "_u", "u2"} {
		if !ValidAlias(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "2up", "up all", "up;rm", "up'", "ùp", "-up"} {
		if ValidAlias(bad) {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestRCPath(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	for _, tc := range []struct {
		kind Kind
		goos string
		vars map[string]string
		want string
	}{
		{Zsh, "darwin", nil, "/home/u/.zshrc"},
		{Zsh, "linux", map[string]string{"ZDOTDIR": "/home/u/.config/zsh"}, "/home/u/.config/zsh/.zshrc"},
		{Bash, "linux", nil, "/home/u/.bashrc"},
		{Bash, "darwin", nil, "/home/u/.bash_profile"},
		{Fish, "linux", nil, "/home/u/.config/fish/conf.d/majour.fish"},
		{Fish, "darwin", map[string]string{"XDG_CONFIG_HOME": "/x"}, "/x/fish/conf.d/majour.fish"},
	} {
		got, err := RCPath(tc.kind, tc.goos, "/home/u", env(tc.vars))
		if err != nil || got != tc.want {
			t.Errorf("RCPath(%s, %s) = %q, %v; want %q", tc.kind, tc.goos, got, err, tc.want)
		}
	}
	if _, err := RCPath("nu", "linux", "/home/u", env(nil)); err == nil {
		t.Error("expected an error for an unsupported shell")
	}
}

func TestLine(t *testing.T) {
	both := Settings{Alias: "up", RemindDays: 7}
	for _, tc := range []struct {
		kind Kind
		s    Settings
		want string
	}{
		{Zsh, both, `command -v majour >/dev/null 2>&1 && eval "$(majour shell zsh --alias up --remind 7)"`},
		{Bash, Settings{Alias: "up"}, `command -v majour >/dev/null 2>&1 && eval "$(majour shell bash --alias up)"`},
		{Fish, Settings{RemindDays: 1}, `command -q majour; and majour shell fish --remind 1 | source`},
	} {
		if got := Line(tc.kind, tc.s); got != tc.want {
			t.Errorf("Line(%s) = %q, want %q", tc.kind, got, tc.want)
		}
	}
}

func TestReminder(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	day := 24 * time.Hour
	weekly := Settings{Alias: "up", RemindDays: 7}
	for name, tc := range map[string]struct {
		s      Settings
		last   time.Time
		hasRun bool
		want   string
	}{
		"off":             {Settings{Alias: "up"}, ago(90 * day), true, ""},
		"recent":          {weekly, ago(6*day + 23*time.Hour), true, ""},
		"due":             {weekly, ago(7 * day), true, "majour: last update 7 days ago. Run `up` to update."},
		"long overdue":    {weekly, ago(40 * day), true, "majour: last update 40 days ago. Run `up` to update."},
		"singular":        {Settings{RemindDays: 1}, ago(30 * time.Hour), true, "majour: last update 1 day ago. Run `majour run` to update."},
		"never ran":       {weekly, time.Time{}, false, "majour: no update recorded yet. Run `up` to update."},
		"clock went back": {weekly, now.Add(3 * day), true, ""},
	} {
		if got := Reminder(tc.s, tc.last, tc.hasRun, now); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestSnippet(t *testing.T) {
	s := Settings{Alias: "up", RemindDays: 7}
	const msg = "majour: it's been 9 days. Run `up` to update."
	for _, tc := range []struct {
		kind     Kind
		reminder string
		want     string
	}{
		{Zsh, "", "alias up='majour run'\n"},
		{Fish, "", "alias up 'majour run'\n"},
		{Zsh, msg, "alias up='majour run'\nif [[ -o interactive ]]; then printf '%s\\n' 'majour: it'\\''s been 9 days. Run `up` to update.'; fi\n"},
		{Bash, msg, "alias up='majour run'\nif [[ $- == *i* ]]; then printf '%s\\n' 'majour: it'\\''s been 9 days. Run `up` to update.'; fi\n"},
		{Fish, msg, "alias up 'majour run'\nif status is-interactive; printf '%s\\n' 'majour: it'\\''s been 9 days. Run `up` to update.'; end\n"},
	} {
		if got := Snippet(tc.kind, s, tc.reminder); got != tc.want {
			t.Errorf("Snippet(%s):\n%q\nwant:\n%q", tc.kind, got, tc.want)
		}
	}
	if got := Snippet(Zsh, Settings{}, ""); got != "" {
		t.Errorf("nothing enabled should print nothing, got %q", got)
	}
}

// TestSnippetIsValidShell asks the real shells to parse what majour prints,
// and to print the reminder when forced interactive.
func TestSnippetIsValidShell(t *testing.T) {
	s := Settings{Alias: "up-all", RemindDays: 7}
	const msg = "majour: it's been 9 days. Run `up-all` to update."
	for kind, interactive := range map[Kind][]string{
		Zsh:  {"-i", "-f", "-c"},
		Bash: {"--norc", "--noprofile", "-i", "-c"},
		Fish: {"--no-config", "-i", "-c"},
	} {
		bin, err := exec.LookPath(string(kind))
		if err != nil {
			t.Logf("%s is not installed, skipped", kind)
			continue
		}
		snippet := Snippet(kind, s, msg)
		out, err := exec.Command(bin, append(interactive, snippet)...).CombinedOutput()
		if err != nil {
			t.Errorf("%s rejected the snippet: %v\n%s", kind, err, out)
			continue
		}
		if !strings.Contains(string(out), msg) {
			t.Errorf("%s (interactive) did not print the reminder, got %q", kind, out)
		}
		out, err = exec.Command(bin, "-c", snippet).CombinedOutput()
		if err != nil || strings.Contains(string(out), "majour") {
			t.Errorf("%s (non-interactive) must stay silent: err=%v out=%q", kind, err, out)
		}
	}
}

func TestInstallAndCurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", ".zshrc")
	read := func() string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	if _, found := Current(path); found {
		t.Fatal("found settings in a file that does not exist")
	}

	first := Line(Zsh, Settings{Alias: "up", RemindDays: 7})
	if err := Install(path, first); err != nil {
		t.Fatal(err)
	}
	if want := blockStart + "\n" + first + "\n" + blockEnd + "\n"; read() != want {
		t.Fatalf("new file:\n%q\nwant:\n%q", read(), want)
	}

	// Surround the block with the user's own lines, then change the settings.
	user := "export EDITOR=vim\n\n" + read() + "source ~/.aliases\n"
	if err := os.WriteFile(path, []byte(user), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	second := Line(Zsh, Settings{Alias: "maj", RemindDays: 1})
	if err := Install(path, second); err != nil {
		t.Fatal(err)
	}
	want := "export EDITOR=vim\n\n" + blockStart + "\n" + second + "\n" + blockEnd + "\nsource ~/.aliases\n"
	if read() != want {
		t.Errorf("replaced block:\n%q\nwant:\n%q", read(), want)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("file mode changed to %v", info.Mode().Perm())
	}

	got, found := Current(path)
	if !found || got != (Settings{Alias: "maj", RemindDays: 1}) {
		t.Errorf("Current = %+v found=%v", got, found)
	}
}

func TestInstallAppendsToExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".bashrc")
	if err := os.WriteFile(path, []byte("export A=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Install(path, "LINE"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if want := "export A=1\n\n" + blockStart + "\nLINE\n" + blockEnd + "\n"; string(data) != want {
		t.Errorf("got %q, want %q", data, want)
	}
}

func TestInstallRefusesADamagedBlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".zshrc")
	original := "export A=1\n" + blockStart + "\nold line\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Install(path, "LINE"); err == nil {
		t.Fatal("expected an error when the end marker is missing")
	}
	if data, _ := os.ReadFile(path); string(data) != original {
		t.Errorf("the file was changed: %q", data)
	}
}

func TestInstallKeepsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles-zshrc")
	link := filepath.Join(dir, ".zshrc")
	if err := os.WriteFile(target, []byte("export A=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := Install(link, "LINE"); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlink was replaced by a regular file")
	}
	if data, _ := os.ReadFile(target); !strings.Contains(string(data), "LINE") {
		t.Errorf("the target was not updated: %q", data)
	}
}
