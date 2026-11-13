// Command majour sets up and schedules machine-wide updates on top of topgrade.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/bastienallain/majour/internal/config"
	"github.com/bastienallain/majour/internal/state"
	"github.com/bastienallain/majour/internal/topgrade"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `majour — interactive setup and scheduling for topgrade.

Usage:
  majour init [--yes]   Detect what can be updated, pick the steps, write the config,
                        then set up the shell alias and the reminder.
                        --yes keeps the suggested steps and skips the shell setup.
  majour detect         Print what topgrade would update on this machine. Changes nothing.
  majour run [ARGS]     Update now with the config written by init.
                        ARGS are passed to topgrade (for example --dry-run).
  majour shell SHELL [--alias NAME] [--remind DAYS]
                        Print the alias and the reminder for zsh, bash or fish.
                        Meant to be evaluated from the shell startup file.
  majour version        Print the version.
  majour help           Show this help.
`

const topgradeMissing = `topgrade is not installed, and majour needs it to do the updates.
Install it first, for example with "brew install topgrade".
Other methods: https://github.com/topgrade-rs/topgrade#installation`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Print(usage)
		return 0
	}
	var err error
	switch args[0] {
	case "init":
		err = cmdInit(ctx, args[1:])
	case "detect":
		err = cmdDetect(ctx)
	case "run":
		err = cmdRun(args[1:])
	case "shell":
		err = cmdShell(args[1:])
	case "version", "--version", "-V":
		fmt.Println("majour", version)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "majour: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	var usageErr usageError
	var exitErr exitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exitErr):
		return int(exitErr)
	case errors.As(err, &usageErr):
		fmt.Fprintf(os.Stderr, "majour: %v\n\n%s", err, usage)
		return 2
	case errors.Is(err, errCancelled):
		fmt.Fprintln(os.Stderr, "Cancelled, nothing was written.")
		return 130
	default:
		fmt.Fprintf(os.Stderr, "majour: %v\n", err)
		return 1
	}
}

// usageError is a wrong invocation, reported with the help text and exit code 2.
type usageError string

func (e usageError) Error() string { return string(e) }

// exitError carries topgrade's own exit code out of `majour run`; topgrade
// has already explained the failure.
type exitError int

func (e exitError) Error() string { return fmt.Sprintf("topgrade exited with code %d", int(e)) }

var errCancelled = errors.New("cancelled")

func findTopgrade() (string, error) {
	bin, err := exec.LookPath("topgrade")
	if err != nil {
		return "", errors.New(topgradeMissing)
	}
	return bin, nil
}

// miseManagerEnv is the mise setting that picks the package manager for its
// `npm:` tools. Values checked against mise 2026.11.7.
const miseManagerEnv = "MISE_NPM_PACKAGE_MANAGER"

// installedManagers lists the package managers found in PATH, preferred first.
func installedManagers() []string {
	return config.InstalledPackageManagers(func(program string) bool {
		_, err := exec.LookPath(program)
		return err == nil
	})
}

func detect(ctx context.Context, manager string) ([]topgrade.Step, error) {
	bin, err := findTopgrade()
	if err != nil {
		return nil, err
	}
	fmt.Fprintln(os.Stderr, "Detecting what topgrade can update on this machine…")
	steps, err := topgrade.Detect(ctx, bin, config.RenderPackageManager(manager))
	if err != nil {
		return nil, err
	}
	if len(steps) == 0 {
		return nil, errors.New("topgrade found nothing to update on this machine")
	}
	return steps, nil
}

func cmdDetect(ctx context.Context) error {
	// Show the commands a run would use: the saved choice when there is one.
	var previous config.Options
	if path, err := config.Path(); err == nil {
		previous, _, _ = config.Load(path)
	}
	steps, err := detect(ctx, config.DefaultPackageManager(previous.PackageManager, installedManagers()))
	if err != nil {
		return err
	}
	for _, s := range steps {
		fmt.Println(s.Key)
		if s.Failed {
			fmt.Println("  could not be checked (is the tool running?)")
		}
		for _, sec := range s.Sections {
			for _, c := range sec.Commands {
				fmt.Printf("  %s: %s\n", sec.Title, c)
			}
		}
	}
	return nil
}

func cmdRun(args []string) error {
	bin, err := findTopgrade()
	if err != nil {
		return err
	}
	path, err := config.Path()
	if err != nil {
		return err
	}
	opts, found, err := config.Load(path)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("no config at %s yet: run `majour init` first", path)
	}
	cmd := exec.Command(bin, append([]string{"--config", path}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = runEnv(os.Environ(), opts.PackageManager)
	// Ctrl-C reaches topgrade directly through the terminal; majour only
	// waits for it to finish.
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return exitError(exit.ExitCode())
	case err != nil:
		return err
	}
	if updates(args) {
		if err := state.WriteTime(state.LastRun, time.Now()); err != nil {
			fmt.Fprintf(os.Stderr, "majour: could not record this update, the reminder will be off: %v\n", err)
		}
	}
	return nil
}

// runEnv is the environment topgrade runs in. The chosen package manager is
// passed to mise for this run only, and a value the user exported wins.
func runEnv(env []string, manager string) []string {
	if manager == "" {
		return env
	}
	for _, kv := range env {
		if strings.HasPrefix(kv, miseManagerEnv+"=") {
			return env
		}
	}
	return append(slices.Clip(env), miseManagerEnv+"="+manager)
}

// updates reports whether a topgrade run with these arguments really
// updates the machine, as opposed to a dry run or an informational flag.
// Only real, successful runs reset the reminder.
func updates(args []string) bool {
	for i, a := range args {
		switch a {
		case "-n", "--dry-run", "--run-type=dry", "-h", "--help", "-V", "--version",
			"--edit-config", "--config-reference":
			return false
		case "-r", "--run-type":
			if i+1 < len(args) && args[i+1] == "dry" {
				return false
			}
		}
	}
	return true
}
