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
	"slices"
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
	// PackageManager is the JavaScript package manager majour makes the
	// other tools use: "bun", "pnpm" or "npm". Empty leaves every tool on
	// its own default.
	PackageManager string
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
	b.WriteString(RenderPackageManager(opts.PackageManager))
	return b.String()
}

// RenderPackageManager is the topgrade configuration that applies the
// package manager, or "" when none is chosen. topgrade uses it to start the
// `skills` CLI when that is not installed.
func RenderPackageManager(manager string) string {
	if manager == "" {
		return ""
	}
	return fmt.Sprintf("\n[skills]\npackage_manager = %s\n", strconv.Quote(manager))
}

// packageManagers lists the supported package managers with the program
// that runs a package without installing it, in order of preference. npm
// comes last: npx stops to ask before downloading.
var packageManagers = []struct{ name, runner string }{
	{"bun", "bunx"},
	{"pnpm", "pnpx"},
	{"npm", "npx"},
}

// InstalledPackageManagers returns the supported package managers present
// on this machine, preferred first. has reports whether a program is in PATH.
func InstalledPackageManagers(has func(program string) bool) []string {
	var names []string
	for _, m := range packageManagers {
		if has(m.runner) {
			names = append(names, m.name)
		}
	}
	return names
}

// DefaultPackageManager is the one suggested: the previous choice while it
// is still installed, otherwise the preferred installed one.
func DefaultPackageManager(previous string, installed []string) string {
	if slices.Contains(installed, previous) {
		return previous
	}
	if len(installed) > 0 {
		return installed[0]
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
		opts.PackageManager = string(m[1])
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
