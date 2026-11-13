// Package topgrade asks the topgrade binary which update steps apply to this
// machine. It never updates anything: every call is a dry run.
package topgrade

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Section is one titled block of a dry run: a tool topgrade found and the
// commands it would run for it.
type Section struct {
	Title    string
	Commands []string
}

// Step is a topgrade step (the name accepted by --only and --disable) that
// applies to this machine.
type Step struct {
	Key      string
	Sections []Section
	// Failed is true when topgrade could not even prepare the step, for
	// example a container runtime that is not running.
	Failed bool
}

const (
	probeTimeout = 30 * time.Second
	probeWorkers = 8
)

// selfUpdateKey is topgrade's own update; it is not a tool on the machine.
const selfUpdateKey = "self_update"

var (
	onlyValuesRE = regexp.MustCompile(`(?s)--only <STEP>\.\.\..*?\[possible values: ([^\]]+)\]`)
	ansiRE       = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	separatorRE  = regexp.MustCompile(`^[―─—-]{2,}\s+(?:\d{2}:\d{2}:\d{2}\s+-\s+)?(.+?)\s+[―─—-]{2,}$`)
	failedRE     = regexp.MustCompile(`^.+: FAILED\b`)
)

const (
	summaryTitle  = "Summary"
	dryRunPrefix  = "Dry running: "
	noSelfUpdate  = "--no-self-update"
	noAskRetry    = "--no-ask-retry"
	notifyEndFlag = "--notify-end"
)

// ParseStepKeys extracts the step names from `topgrade --help` output.
func ParseStepKeys(help string) ([]string, error) {
	m := onlyValuesRE.FindStringSubmatch(help)
	if m == nil {
		return nil, errors.New("no step list found in topgrade --help (unsupported topgrade version?)")
	}
	var keys []string
	for _, k := range strings.Split(m[1], ",") {
		if k = strings.TrimSpace(k); k != "" {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

// ParseDryRun reads the output of a dry run. It returns the sections before
// the summary and whether the summary reports a failure.
func ParseDryRun(out string) (sections []Section, failed bool) {
	inSummary := false
	for _, line := range strings.Split(ansiRE.ReplaceAllString(out, ""), "\n") {
		line = strings.TrimSpace(line)
		if m := separatorRE.FindStringSubmatch(line); m != nil {
			inSummary = m[1] == summaryTitle
			if !inSummary {
				sections = append(sections, Section{Title: m[1]})
			}
			continue
		}
		switch {
		case inSummary:
			if failedRE.MatchString(line) {
				failed = true
			}
		case len(sections) > 0 && strings.HasPrefix(line, dryRunPrefix):
			last := &sections[len(sections)-1]
			last.Commands = append(last.Commands, strings.TrimPrefix(line, dryRunPrefix))
		}
	}
	return sections, failed
}

// Detect probes every step topgrade knows, one dry run per step, and returns
// those that apply to this machine in topgrade's own order.
//
// One run per step is what ties a step name to what it does: the dry-run
// output only shows display titles, which do not match the names --only takes.
//
// settings is topgrade configuration to probe with, so that the commands
// shown are the ones that will run. It must not enable or disable steps.
func Detect(ctx context.Context, bin, settings string) ([]Step, error) {
	help, err := exec.CommandContext(ctx, bin, "--help").Output()
	if err != nil {
		return nil, fmt.Errorf("running %s --help: %w", bin, err)
	}
	keys, err := ParseStepKeys(string(help))
	if err != nil {
		return nil, err
	}

	// A config of our own, so that steps disabled in the user's own topgrade
	// config are still detected.
	cfg, err := os.CreateTemp("", "majour-probe-*.toml")
	if err != nil {
		return nil, err
	}
	defer os.Remove(cfg.Name())
	// topgrade rewrites a config that has no [misc] table to add one. With
	// several probes reading the file at once, some would read it half
	// written and fall back to defaults.
	_, err = cfg.WriteString("[misc]\n" + settings)
	if cerr := cfg.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}

	base := []string{"--config", cfg.Name(), "--dry-run"}
	for _, flag := range []string{noAskRetry, noSelfUpdate} {
		if strings.Contains(string(help), flag) {
			base = append(base, flag)
		}
	}
	if strings.Contains(string(help), notifyEndFlag) {
		base = append(base, notifyEndFlag, "never")
	}

	results := make([]*Step, len(keys))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range probeWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = probe(ctx, bin, base, keys[i])
			}
		}()
	}
	for i, k := range keys {
		if k != selfUpdateKey {
			jobs <- i
		}
	}
	close(jobs)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var steps []Step
	for _, s := range results {
		if s != nil {
			steps = append(steps, *s)
		}
	}
	return steps, nil
}

// probe dry-runs a single step. It returns nil when the step does not apply.
func probe(ctx context.Context, bin string, base []string, key string) *Step {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	args := append(append([]string{}, base...), "--only", key)
	cmd := exec.CommandContext(ctx, bin, args...)
	// topgrade translates its output; the parser reads the English form.
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8", "LANG=en_US.UTF-8", "LANGUAGE=en")
	// The exit code is non-zero when a step fails, which is still a detection.
	out, _ := cmd.CombinedOutput()
	sections, failed := ParseDryRun(string(out))
	if len(sections) == 0 {
		return nil
	}
	return &Step{Key: key, Sections: sections, Failed: failed}
}
