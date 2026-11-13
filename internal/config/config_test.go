package config

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestRenderAndLoadRoundTrip(t *testing.T) {
	want := Options{Only: []string{"brew_formula", "mise", "uv"}, Cleanup: true}
	rendered := Render(want)

	const expected = header + `
[misc]
only = ["brew_formula", "mise", "uv"]
cleanup = true
`
	if rendered != expected {
		t.Fatalf("Render:\n%s\nwant:\n%s", rendered, expected)
	}

	path := filepath.Join(t.TempDir(), "topgrade.toml")
	if err := os.WriteFile(path, []byte(rendered), 0o644); err != nil {
		t.Fatal(err)
	}
	got, found, err := Load(path)
	if err != nil || !found {
		t.Fatalf("Load: found=%v err=%v", found, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestRenderPackageManagerRoundTrip(t *testing.T) {
	want := Options{Only: []string{"mise"}, PackageManager: "bun"}
	rendered := Render(want)

	const expected = header + `
[misc]
only = ["mise"]
cleanup = false

[skills]
package_manager = "bun"
`
	if rendered != expected {
		t.Fatalf("Render:\n%s\nwant:\n%s", rendered, expected)
	}
	got, _, err := loadString(t, rendered)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestInstalledPackageManagers(t *testing.T) {
	cases := []struct {
		programs []string
		want     []string
	}{
		{[]string{"npx", "pnpx", "bunx"}, []string{"bun", "pnpm", "npm"}},
		{[]string{"npx", "pnpx"}, []string{"pnpm", "npm"}},
		{[]string{"npx"}, []string{"npm"}},
		{nil, nil},
	}
	for _, c := range cases {
		got := InstalledPackageManagers(func(p string) bool { return slices.Contains(c.programs, p) })
		if !slices.Equal(got, c.want) {
			t.Errorf("programs %v: got %v, want %v", c.programs, got, c.want)
		}
	}
}

func TestDefaultPackageManager(t *testing.T) {
	installed := []string{"bun", "pnpm", "npm"}
	cases := []struct {
		previous  string
		installed []string
		want      string
	}{
		{"", installed, "bun"},
		{"npm", installed, "npm"},
		{"pnpm", []string{"bun", "npm"}, "bun"}, // pnpm was removed since
		{"bun", nil, ""},
	}
	for _, c := range cases {
		if got := DefaultPackageManager(c.previous, c.installed); got != c.want {
			t.Errorf("previous %q, installed %v: got %q, want %q", c.previous, c.installed, got, c.want)
		}
	}
}

func TestRenderEmptySelection(t *testing.T) {
	got, _, err := loadString(t, Render(Options{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Only) != 0 || got.Cleanup {
		t.Errorf("got %+v, want empty options", got)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, found, err := Load(filepath.Join(t.TempDir(), "nope.toml"))
	if found || err != nil {
		t.Errorf("found=%v err=%v, want false and nil", found, err)
	}
}

func TestWriteKeepsThePreviousFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "majour", "topgrade.toml")
	now := time.Date(2026, 11, 13, 14, 5, 9, 0, time.UTC)

	backup, err := Write(path, "first", now)
	if err != nil || backup != "" {
		t.Fatalf("first write: backup=%q err=%v", backup, err)
	}
	backup, err = Write(path, "second", now)
	if err != nil {
		t.Fatal(err)
	}
	if want := path + ".20261113-140509.bak"; backup != want {
		t.Errorf("backup = %q, want %q", backup, want)
	}
	assertContent(t, backup, "first")
	assertContent(t, path, "second")
}

func TestPathHonoursXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg")
	got, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if want := "/tmp/xdg/majour/topgrade.toml"; got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
}

func loadString(t *testing.T, content string) (Options, bool, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "topgrade.toml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func assertContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s = %q, want %q", path, got, want)
	}
}
