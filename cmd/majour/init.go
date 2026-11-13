package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/huh/v2"

	"github.com/bastienallain/majour/internal/config"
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
	steps, err := detect(ctx)
	if err != nil {
		return err
	}

	opts := config.Options{
		Only:    suggest(steps, previous, hasPrevious),
		Cleanup: !hasPrevious || previous.Cleanup,
	}
	if !yes {
		if err := ask(ctx, steps, &opts); err != nil {
			return err
		}
	}
	// Keep topgrade's own order whatever order the boxes were ticked in.
	opts.Only = inDetectedOrder(steps, opts.Only)
	if len(opts.Only) == 0 {
		return errors.New("no step selected, nothing was written")
	}

	backup, err := config.Write(path, config.Render(opts), time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("Wrote %s (%d of %d steps).\n", path, len(opts.Only), len(steps))
	if backup != "" {
		fmt.Printf("The previous version is kept as %s.\n", backup)
	}
	fmt.Println("Run `majour run` to update now, or `majour run --dry-run` to see the commands first.")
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

func ask(ctx context.Context, steps []topgrade.Step, opts *config.Options) error {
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
	form := huh.NewForm(huh.NewGroup(
		list,
		huh.NewConfirm().
			Title("Clean up after updating?").
			Description("Removes old versions and caches (brew cleanup, mise prune…). Rolling back a bad update gets harder.").
			Value(&opts.Cleanup),
	))
	err := form.RunWithContext(ctx)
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
