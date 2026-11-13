package main

import (
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/bastienallain/majour/internal/shell"
	"github.com/bastienallain/majour/internal/state"
)

// cmdShell prints the code a shell evaluates at startup. It runs every time
// a terminal opens, so it does no detection and never calls topgrade.
func cmdShell(args []string) error {
	if len(args) == 0 {
		return usageError("shell: which shell? (zsh, bash or fish)")
	}
	kind, ok := shell.ParseKind(args[0])
	if !ok {
		return usageError(fmt.Sprintf("shell: %q is not supported (zsh, bash or fish)", args[0]))
	}
	var s shell.Settings
	flags := flag.NewFlagSet("shell", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&s.Alias, "alias", "", "")
	flags.IntVar(&s.RemindDays, "remind", 0, "")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() > 0 {
		return usageError("shell: expected --alias NAME and --remind DAYS")
	}
	if s.Alias != "" && !shell.ValidAlias(s.Alias) {
		return usageError(fmt.Sprintf("shell: %q cannot be used as an alias name", s.Alias))
	}

	now := time.Now()
	lastRun, hasRun := state.ReadTime(state.LastRun)
	reminder := shell.Reminder(s, lastRun, hasRun, now)
	if reminder != "" {
		if shown, ok := state.ReadTime(state.LastReminder); ok && now.Sub(shown) < shell.ReminderInterval && now.After(shown) {
			reminder = ""
		} else {
			// If this cannot be saved the reminder shows again next time,
			// which is better than not showing it at all.
			_ = state.WriteTime(state.LastReminder, now)
		}
	}
	fmt.Print(shell.Snippet(kind, s, reminder))
	return nil
}
