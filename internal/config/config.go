// Package config writes the topgrade configuration that majour owns. It is a
// separate file passed with `topgrade --config`, so the user's own
// topgrade.toml is never touched.
package config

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

// Options is what the assistant decides.
type Options struct {
	// Only lists the topgrade steps to run. Anything else is left alone,
	// including tools installed after the config was written.
	Only []string
	// Cleanup makes topgrade remove old versions and caches after updating.
	Cleanup bool
	// SkillsRunner is the package runner topgrade uses for the `skills` CLI
	// when it is not installed: "bun", "pnpm", "yarn" or "npm". Empty keeps
	// topgrade's default, which is npm.
	SkillsRunner string
}

const header = "# Written by `majour init`. Run it again to change this file; manual edits are overwritten.\n"

// Path is where the config lives: $XDG_CONFIG_HOME/majour/topgrade.toml, or
// ~/.config/majour/topgrade.toml on every platform.
func Path() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "majour", "topgrade.toml"), nil
}

// Render produces the TOML for opts.
func Render(opts Options) string {
	quoted := make([]string, len(opts.Only))
	for i, k := range opts.Only {
		quoted[i] = strconv.Quote(k)
	}
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("\n[misc]\n")
	fmt.Fprintf(&b, "only = [%s]\n", strings.Join(quoted, ", "))
	fmt.Fprintf(&b, "cleanup = %t\n", opts.Cleanup)
	b.WriteString(RenderSkills(opts.SkillsRunner))
	return b.String()
}

// RenderSkills is the [skills] table for runner, or "" when runner is empty.
func RenderSkills(runner string) string {
	if runner == "" {
		return ""
	}
	return fmt.Sprintf("\n[skills]\npackage_manager = %s\n", strconv.Quote(runner))
}

// skillsRunners maps the program topgrade starts to the package_manager
// value that selects it, in order of preference. npx comes last: it stops to
// ask before downloading, and it bypasses the manager the user installs with.
var skillsRunners = []struct{ program, manager string }{
	{"bunx", "bun"},
	{"pnpx", "pnpm"},
	{"yarn", "yarn"},
}

// PickSkillsRunner chooses the runner from what is installed. has reports
// whether a program is in PATH. It returns "" when only npx is left, which is
// topgrade's default.
func PickSkillsRunner(has func(program string) bool) string {
	for _, r := range skillsRunners {
		if has(r.program) {
			return r.manager
		}
	}
	return ""
}

var (
	onlyRE    = regexp.MustCompile(`(?m)^only = \[(.*)\]$`)
	cleanupRE = regexp.MustCompile(`(?m)^cleanup = (true|false)$`)
	runnerRE  = regexp.MustCompile(`(?m)^package_manager = "([a-z]+)"$`)
)

// Load reads back a config written by Render. It reports found=false when
// the file does not exist.
func Load(path string) (opts Options, found bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Options{}, false, nil
	}
	if err != nil {
		return Options{}, false, err
	}
	if m := onlyRE.FindSubmatch(data); m != nil {
		for _, item := range strings.Split(string(m[1]), ",") {
			if k, err := strconv.Unquote(strings.TrimSpace(item)); err == nil {
				opts.Only = append(opts.Only, k)
			}
		}
	}
	if m := cleanupRE.FindSubmatch(data); m != nil {
		opts.Cleanup = string(m[1]) == "true"
	}
	if m := runnerRE.FindSubmatch(data); m != nil {
		opts.SkillsRunner = string(m[1])
	}
	return opts, true, nil
}

// Write saves content to path. An existing file is kept next to it under a
// dated name, which is returned as backup.
func Write(path, content string, now time.Time) (backup string, err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err == nil {
		backup = path + "." + now.Format("20060102-150405") + ".bak"
		if err := os.Rename(path, backup); err != nil {
			return "", err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return backup, os.WriteFile(path, []byte(content), 0o644)
}
