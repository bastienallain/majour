// Package shell produces what majour adds to an interactive shell: the alias
// that starts an update and the reminder shown when the last one is old.
//
// The shell startup file gets a single line that evaluates `majour shell`,
// so changing the alias or the reminder never needs a second edit elsewhere.
package shell

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Kind is a supported shell.
type Kind string

const (
	Zsh  Kind = "zsh"
	Bash Kind = "bash"
	Fish Kind = "fish"
)

// Settings is what the user chose for the shell integration.
type Settings struct {
	// Alias is the command that starts an update. Empty means no alias.
	Alias string
	// RemindDays is the age, in days, after which the reminder shows.
	// Zero means no reminder.
	RemindDays int
}

// Enabled reports whether there is anything to add to the shell.
func (s Settings) Enabled() bool { return s.Alias != "" || s.RemindDays > 0 }

// ReminderInterval is the minimum time between two reminders, so that
// opening several terminals in a row shows it once.
const ReminderInterval = 12 * time.Hour

const (
	blockStart = "# >>> majour >>>"
	blockEnd   = "# <<< majour <<<"
)

var (
	aliasRE       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
	lineAliasRE   = regexp.MustCompile(`--alias ([A-Za-z0-9_-]+)`)
	lineRemindRE  = regexp.MustCompile(`--remind (\d+)`)
	errNoStartup  = errors.New("no startup file known for this shell")
	errBadMarkers = errors.New("the majour block is damaged: its start or end marker is missing")
)

// ParseKind accepts a shell name or path, such as "zsh" or "/bin/zsh".
func ParseKind(s string) (Kind, bool) {
	switch k := Kind(filepath.Base(s)); k {
	case Zsh, Bash, Fish:
		return k, true
	}
	return "", false
}

// ValidAlias reports whether name can be used as an alias in every
// supported shell without quoting.
func ValidAlias(name string) bool { return aliasRE.MatchString(name) }

// RCPath is the startup file majour adds its line to. getenv is os.Getenv
// in production.
func RCPath(kind Kind, goos, home string, getenv func(string) string) (string, error) {
	switch kind {
	case Zsh:
		if dir := getenv("ZDOTDIR"); dir != "" {
			return filepath.Join(dir, ".zshrc"), nil
		}
		return filepath.Join(home, ".zshrc"), nil
	case Bash:
		// Terminals on macOS start login shells, which read .bash_profile
		// and not .bashrc.
		if goos == "darwin" {
			return filepath.Join(home, ".bash_profile"), nil
		}
		return filepath.Join(home, ".bashrc"), nil
	case Fish:
		dir := getenv("XDG_CONFIG_HOME")
		if dir == "" {
			dir = filepath.Join(home, ".config")
		}
		return filepath.Join(dir, "fish", "conf.d", "majour.fish"), nil
	}
	return "", errNoStartup
}

// Line is the one line to add to the startup file. It does nothing when
// majour is not installed, so a removed binary never breaks the shell.
func Line(kind Kind, s Settings) string {
	args := "shell " + string(kind)
	if s.Alias != "" {
		args += " --alias " + s.Alias
	}
	if s.RemindDays > 0 {
		args += " --remind " + strconv.Itoa(s.RemindDays)
	}
	if kind == Fish {
		return "command -q majour; and majour " + args + " | source"
	}
	return `command -v majour >/dev/null 2>&1 && eval "$(majour ` + args + `)"`
}

// Reminder returns the message to show, or "" when the last update is
// recent enough or reminders are off.
func Reminder(s Settings, lastRun time.Time, hasRun bool, now time.Time) string {
	if s.RemindDays <= 0 {
		return ""
	}
	how := "`majour run`"
	if s.Alias != "" {
		how = "`" + s.Alias + "`"
	}
	if !hasRun {
		return fmt.Sprintf("majour: no update recorded yet. Run %s to update.", how)
	}
	days := int(now.Sub(lastRun).Hours() / 24)
	if days < s.RemindDays {
		return ""
	}
	unit := "days"
	if days == 1 {
		unit = "day"
	}
	return fmt.Sprintf("majour: last update %d %s ago. Run %s to update.", days, unit, how)
}

// Snippet is the code `majour shell` prints for the shell to evaluate.
// The reminder is only shown by interactive shells: printing from a startup
// file breaks scp and rsync otherwise.
func Snippet(kind Kind, s Settings, reminder string) string {
	var b strings.Builder
	if s.Alias != "" {
		if kind == Fish {
			fmt.Fprintf(&b, "alias %s 'majour run'\n", s.Alias)
		} else {
			fmt.Fprintf(&b, "alias %s='majour run'\n", s.Alias)
		}
	}
	if reminder == "" {
		return b.String()
	}
	msg := quote(reminder)
	// Full if blocks, not `test && printf`: that form leaves a failure
	// status behind in a non-interactive shell.
	switch kind {
	case Fish:
		fmt.Fprintf(&b, "if status is-interactive; printf '%%s\\n' %s; end\n", msg)
	case Zsh:
		fmt.Fprintf(&b, "if [[ -o interactive ]]; then printf '%%s\\n' %s; fi\n", msg)
	default:
		fmt.Fprintf(&b, "if [[ $- == *i* ]]; then printf '%%s\\n' %s; fi\n", msg)
	}
	return b.String()
}

// quote wraps s in single quotes for zsh, bash and fish.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Current reads the settings out of the majour block of a startup file.
func Current(path string) (s Settings, found bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, false
	}
	_, block, _, ok := splitBlock(string(data))
	if !ok {
		return Settings{}, false
	}
	if m := lineAliasRE.FindStringSubmatch(block); m != nil {
		s.Alias = m[1]
	}
	if m := lineRemindRE.FindStringSubmatch(block); m != nil {
		s.RemindDays, _ = strconv.Atoi(m[1])
	}
	return s, true
}

// Install puts line in the startup file, inside a marked block. An existing
// block is replaced, so installing twice leaves one line. The rest of the
// file is left as it is.
func Install(path, line string) error {
	block := blockStart + "\n" + line + "\n" + blockEnd + "\n"
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	content := string(data)
	hasStart, hasEnd := strings.Contains(content, blockStart), strings.Contains(content, blockEnd)

	var out string
	switch before, _, after, ok := splitBlock(content); {
	case ok:
		out = before + block + after
	case hasStart || hasEnd:
		return fmt.Errorf("%s: %w", path, errBadMarkers)
	case content == "":
		out = block
	default:
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		out = content + "\n" + block
	}

	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Written in place, not through a rename, so a startup file that is a
	// symlink into a dotfiles repository stays one.
	return os.WriteFile(path, []byte(out), mode)
}

// splitBlock cuts content around the majour block, markers included in
// neither before nor after.
func splitBlock(content string) (before, block, after string, ok bool) {
	start := strings.Index(content, blockStart)
	if start < 0 {
		return "", "", "", false
	}
	end := strings.Index(content[start:], blockEnd)
	if end < 0 {
		return "", "", "", false
	}
	end += start + len(blockEnd)
	after = strings.TrimPrefix(content[end:], "\n")
	return content[:start], content[start:end], after, true
}
