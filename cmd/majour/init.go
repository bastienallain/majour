package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"charm.land/huh/v2"

	"github.com/bastienallain/majour/internal/config"
	"github.com/bastienallain/majour/internal/shell"
	"github.com/bastienallain/majour/internal/topgrade"
)

// cautions are steps left unchecked on a first run, with the reason shown
// next to them.
var cautions = map[string]string{
	"system":     "full operating system update",
	"containers": "needs the container runtime running",
}

const (
	labelWidth = 96
	listHeight = 18
)

func cmdInit(ctx context.Context, args []string) error {
	yes := false
	for _, a := range args {
		switch a {
		case "--yes", "-y":
			yes = true
		default:
			return usageError(fmt.Sprintf("init: unknown option %q", a))
		}
	}
	if !yes && !(isTerminal(os.Stdin) && isTerminal(os.Stdout)) {
		return usageError("init needs a terminal to ask its questions; use --yes to keep the suggested selection")
	}

	path, err := config.Path()
	if err != nil {
		return err
	}
	previous, hasPrevious, err := config.Load(path)
	if err != nil {
		return err
	}
	installed := installedManagers()
	manager := config.DefaultPackageManager(previous.PackageManager, installed)
	// Asked before detecting, so the checklist shows the commands that
	// choice leads to.
	if !yes && len(installed) > 1 {
		if err := askManager(ctx, installed, &manager); err != nil {
			return err
		}
	}
	steps, err := detect(ctx, manager)
	if err != nil {
		return err
	}

	opts := config.Options{
		Only:    suggest(steps, previous, hasPrevious),
		Cleanup: !hasPrevious || previous.Cleanup,
	}
	sh := findShell()
	if !yes {
		if err := ask(ctx, steps, &opts, &sh); err != nil {
			return err
		}
	}
	// Keep topgrade's own order whatever order the boxes were ticked in.
	opts.Only = inDetectedOrder(steps, opts.Only)
	if len(opts.Only) == 0 {
		return errors.New("no step selected, nothing was written")
	}
	opts.PackageManager = manager

	backup, err := config.Write(path, config.Render(opts), time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("Wrote %s (%d of %d steps).\n", path, len(opts.Only), len(steps))
	if backup != "" {
		fmt.Printf("The previous version is kept as %s.\n", backup)
	}
	fmt.Println("Run `majour run` to update now, or `majour run --dry-run` to see the commands first.")
	if yes {
		return nil
	}
	return setupShell(ctx, sh)
}

// userShell is the login shell and what majour has, or would put, in its
// startup file.
type userShell struct {
	kind      shell.Kind
	supported bool
	rcPath    string
	settings  shell.Settings
	installed bool // a majour block is already in the startup file
}

var defaultShellSettings = shell.Settings{Alias: "up", RemindDays: 7}

func findShell() userShell {
	sh := userShell{settings: defaultShellSettings}
	home, err := os.UserHomeDir()
	if err != nil {
		return sh
	}
	if sh.kind, sh.supported = shell.ParseKind(os.Getenv("SHELL")); !sh.supported {
		return sh
	}
	if sh.rcPath, err = shell.RCPath(sh.kind, runtime.GOOS, home, os.Getenv); err != nil {
		sh.supported = false
		return sh
	}
	if current, found := shell.Current(sh.rcPath); found {
		sh.settings, sh.installed = current, true
	}
	return sh
}

// setupShell shows the line that enables the alias and the reminder, and
// adds it to the startup file only if the user says so.
func setupShell(ctx context.Context, sh userShell) error {
	if !sh.supported {
		fmt.Printf("\nNo alias or reminder: majour supports zsh, bash and fish, and $SHELL is %q.\n", os.Getenv("SHELL"))
		return nil
	}
	if !sh.settings.Enabled() {
		if sh.installed {
			fmt.Printf("\nNo alias and no reminder chosen. Remove the majour block from %s to turn the old ones off.\n", sh.rcPath)
		}
		return nil
	}
	line := shell.Line(sh.kind, sh.settings)
	fmt.Printf("\nThe alias and the reminder need this line in %s:\n\n  %s\n\n", sh.rcPath, line)

	add := false
	err := huh.NewForm(huh.NewGroup(huh.NewConfirm().
		Title(fmt.Sprintf("Add it to %s now?", sh.rcPath)).
		Description("It goes in a marked block that majour replaces on the next init. Nothing else in the file changes.").
		Value(&add),
	)).RunWithContext(ctx)
	if errors.Is(err, huh.ErrUserAborted) || errors.Is(err, context.Canceled) {
		add = false
	} else if err != nil {
		return err
	}
	if !add {
		fmt.Println("Left alone. Add the line yourself, then open a new terminal.")
		return nil
	}
	if err := shell.Install(sh.rcPath, line); err != nil {
		return err
	}
	fmt.Printf("Added to %s. Open a new terminal to use it.\n", sh.rcPath)
	return nil
}

func validateAlias(name string) error {
	if name == "" {
		return nil
	}
	if !shell.ValidAlias(name) {
		return errors.New("use letters, digits, - and _, starting with a letter")
	}
	if path, err := exec.LookPath(name); err == nil {
		return fmt.Errorf("%s is already a command (%s); pick another name", name, path)
	}
	return nil
}

// suggest returns the steps ticked when the assistant opens: the previous
// selection if there is one, otherwise everything that is safe to run
// unattended-by-default.
func suggest(steps []topgrade.Step, previous config.Options, hasPrevious bool) []string {
	var keys []string
	for _, s := range steps {
		if hasPrevious {
			if slices.Contains(previous.Only, s.Key) {
				keys = append(keys, s.Key)
			}
			continue
		}
		if _, risky := cautions[s.Key]; !risky && !s.Failed {
			keys = append(keys, s.Key)
		}
	}
	return keys
}

func inDetectedOrder(steps []topgrade.Step, selected []string) []string {
	var keys []string
	for _, s := range steps {
		if slices.Contains(selected, s.Key) {
			keys = append(keys, s.Key)
		}
	}
	return keys
}

func askManager(ctx context.Context, installed []string, manager *string) error {
	options := make([]huh.Option[string], len(installed))
	for i, name := range installed {
		options[i] = huh.NewOption(name, name)
	}
	err := huh.NewForm(huh.NewGroup(huh.NewSelect[string]().
		Title("Which JavaScript package manager should updates go through?").
		Description("Used where a tool lets majour choose: mise `npm:` tools and the skills CLI. Each manager still updates its own global packages.").
		Options(options...).
		Value(manager),
	)).RunWithContext(ctx)
	if errors.Is(err, huh.ErrUserAborted) || errors.Is(err, context.Canceled) {
		return errCancelled
	}
	return err
}

func ask(ctx context.Context, steps []topgrade.Step, opts *config.Options, sh *userShell) error {
	options := make([]huh.Option[string], len(steps))
	for i, s := range steps {
		options[i] = huh.NewOption(label(s), s.Key).Selected(slices.Contains(opts.Only, s.Key))
	}
	list := huh.NewMultiSelect[string]().
		Title("What should be updated?").
		Description("Space ticks a step, enter confirms. Each line shows the commands topgrade would run.").
		Options(options...).
		Value(&opts.Only)
	if len(steps) > listHeight {
		list = list.Height(listHeight)
	}
	groups := []*huh.Group{huh.NewGroup(
		list,
		huh.NewConfirm().
			Title("Clean up after updating?").
			Description("Removes old versions and caches (brew cleanup, mise prune…). Rolling back a bad update gets harder.").
			Value(&opts.Cleanup),
	)}
	if sh.supported {
		groups = append(groups, huh.NewGroup(
			huh.NewInput().
				Title("Alias to start an update").
				Description("The command you will type. Leave empty for no alias.").
				Validate(validateAlias).
				Value(&sh.settings.Alias),
			huh.NewSelect[int]().
				Title("Remind me when the last update is older than").
				Description("One line when you open a terminal, at most twice a day. Nothing runs by itself.").
				Options(
					huh.NewOption("a day", 1),
					huh.NewOption("a week", 7),
					huh.NewOption("two weeks", 14),
					huh.NewOption("a month", 30),
					huh.NewOption("never remind me", 0),
				).
				Value(&sh.settings.RemindDays),
		))
	}
	err := huh.NewForm(groups...).RunWithContext(ctx)
	if errors.Is(err, huh.ErrUserAborted) || errors.Is(err, context.Canceled) {
		return errCancelled
	}
	return err
}

// label is one line of the checklist: the step name, then what it runs.
func label(s topgrade.Step) string {
	var what string
	switch {
	case s.Failed:
		what = "could not be checked (is the tool running?)"
	default:
		var cmds []string
		for _, sec := range s.Sections {
			for _, c := range sec.Commands {
				cmds = append(cmds, shortCommand(c))
			}
		}
		what = strings.Join(cmds, "; ")
		if what == "" {
			what = s.Sections[0].Title
		}
	}
	line := fmt.Sprintf("%s — %s", s.Key, what)
	if why, ok := cautions[s.Key]; ok {
		line = fmt.Sprintf("%s — %s: %s", s.Key, why, what)
	}
	if r := []rune(line); len(r) > labelWidth {
		line = string(r[:labelWidth-1]) + "…"
	}
	return line
}

// shortCommand drops the directory of the program: "/opt/homebrew/bin/brew
// update" reads better as "brew update" in a list.
func shortCommand(cmd string) string {
	prog, rest, _ := strings.Cut(cmd, " ")
	prog = filepath.Base(prog)
	if rest == "" {
		return prog
	}
	return prog + " " + rest
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
