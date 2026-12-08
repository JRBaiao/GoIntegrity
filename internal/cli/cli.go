// Package cli wires commands to the small, independently testable core packages.
package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gointegrity/internal/alerts"
	"gointegrity/internal/baseline"
	"gointegrity/internal/model"
	"gointegrity/internal/monitor"
	"gointegrity/internal/reports"
	"gointegrity/internal/scanner"
	"gointegrity/internal/storage"
)

const (
	ExitOK      = 0
	ExitError   = 1
	ExitChanges = 2
)

type App struct {
	In      io.Reader
	Out     io.Writer
	Err     io.Writer
	Version string
}

type state struct {
	baseline, log, report string
	exclusions            []string
}

func prepareState(path string) (state, error) {
	if strings.TrimSpace(path) == "" {
		return state{}, fmt.Errorf("state directory cannot be empty")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return state{}, err
	}
	if err := os.MkdirAll(abs, 0700); err != nil {
		return state{}, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return state{}, err
	}
	dirs := []string{filepath.Join(abs, "data"), filepath.Join(abs, "logs"), filepath.Join(abs, "reports")}
	for _, dir := range dirs {
		if err := storage.EnsureDir(dir); err != nil {
			return state{}, err
		}
	}
	return state{baseline: filepath.Join(dirs[0], "baseline.json"), log: filepath.Join(dirs[1], "security.log"),
		report: filepath.Join(dirs[2], "latest.json"), exclusions: dirs}, nil
}

const help = `GoIntegrity — read-only SHA-256 file integrity monitoring

Usage: gointegrity COMMAND [FLAGS]

  init --path DIR          Create a baseline; refuses to replace an existing one
  scan [--json]            Verify files, save the latest report, and log alerts
  monitor [--interval 10s] Scan immediately, then periodically; Ctrl+C stops
  report [--json]          Display the latest saved scan report
  update [--yes]           Replace the baseline after explicit confirmation
  help                    Show this help
  version                 Show the application version

All stateful commands accept --state-dir DIR (default: current directory).
State uses data/baseline.json, logs/security.log, and reports/latest.json.
Those three directories are reserved for state and excluded from scanning.
Use the same --state-dir on each command when running from another directory.

Exit codes: 0 success; 1 failure or incomplete scan; 2 scan detected changes.
`

func (a App) Run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.Out, help)
		return ExitOK
	}
	command := args[0]
	if command == "help" || command == "--help" || command == "-h" {
		fmt.Fprint(a.Out, help)
		return ExitOK
	}
	if command == "version" || command == "--version" {
		fmt.Fprintf(a.Out, "GoIntegrity %s\n", a.Version)
		return ExitOK
	}
	switch command {
	case "init", "scan", "monitor", "report", "update":
	default:
		return a.fail(fmt.Errorf("unknown command %q; run 'gointegrity help'", command))
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(a.Err)
	stateDir := flags.String("state-dir", ".", "directory for application state")
	var path string
	var yes, asJSON bool
	interval := 10 * time.Second
	if command == "init" {
		flags.StringVar(&path, "path", "", "directory to monitor (required)")
	}
	if command == "update" {
		flags.BoolVar(&yes, "yes", false, "explicitly approve replacing the baseline without a prompt")
	}
	if command == "scan" || command == "report" {
		flags.BoolVar(&asJSON, "json", false, "display the structured JSON report")
	}
	if command == "monitor" {
		flags.DurationVar(&interval, "interval", interval, "scan interval, such as 10s or 1m")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitError
	}
	if flags.NArg() != 0 {
		return a.fail(fmt.Errorf("unexpected positional arguments: %q", flags.Args()))
	}
	if command == "monitor" && interval <= 0 {
		return a.fail(fmt.Errorf("monitor interval must be greater than zero"))
	}
	if command == "init" {
		var err error
		path, err = scanner.ValidateRoot(path)
		if err != nil {
			return a.fail(err)
		}
	}
	s, err := prepareState(*stateDir)
	if err != nil {
		return a.fail(fmt.Errorf("prepare application state: %w", err))
	}
	if command != "report" {
		unlock, err := storage.Lock(filepath.Join(filepath.Dir(s.baseline), ".gointegrity.lock"))
		if err != nil {
			return a.fail(err)
		}
		defer unlock()
	}
	if command == "init" {
		if _, err := os.Lstat(s.baseline); err == nil {
			return a.fail(fmt.Errorf("baseline already exists; review changes, then use 'gointegrity update'"))
		} else if !os.IsNotExist(err) {
			return a.fail(err)
		}
		return a.create(ctx, path, s, s.exclusions)
	}
	if command == "report" {
		report, err := reports.Load(s.report)
		if err != nil {
			return a.fail(err)
		}
		return a.display(report, asJSON)
	}
	base, err := baseline.Load(s.baseline)
	if err != nil {
		return a.fail(err)
	}
	// Retain the original exclusions if a state directory was explicitly moved.
	unique := make(map[string]bool)
	for _, path := range append(append([]string{}, base.ExcludedPaths...), s.exclusions...) {
		unique[path] = true
	}
	exclusions := make([]string, 0, len(unique))
	for path := range unique {
		exclusions = append(exclusions, path)
	}
	sort.Strings(exclusions)
	if command == "update" {
		if !yes {
			fmt.Fprintf(a.Out, "Replace baseline for %q? Type yes to approve reviewed changes: ", base.Root)
			answer, err := confirmation(ctx, a.In)
			if err != nil {
				return a.fail(err)
			}
			if strings.TrimSpace(answer) != "yes" {
				fmt.Fprintln(a.Out, "Baseline update cancelled.")
				return ExitOK
			}
		}
		return a.create(ctx, base.Root, s, exclusions)
	}
	scan := func(ctx context.Context) (model.Report, error) {
		snapshot, err := scanner.Scan(ctx, base.Root, exclusions)
		if err != nil {
			return model.Report{}, err
		}
		return reports.Compare(base, snapshot), nil
	}
	if command == "monitor" {
		fmt.Fprintf(a.Out, "Monitoring %q every %s. Press Ctrl+C to stop.\n", base.Root, interval)
		err := monitor.Run(ctx, interval, scan, func(report model.Report, fresh []model.Alert) error {
			if err := persist(s, report, fresh); err != nil {
				return err
			}
			a.summary(report)
			for _, alert := range fresh {
				fmt.Fprintf(a.Out, "%s [%s] %s %q: %s\n", alert.Timestamp.Format(time.RFC3339), alert.Severity, alert.Event, alert.Path, alert.Details)
			}
			a.scanErrors(report)
			return nil
		})
		if err != nil {
			return a.fail(err)
		}
		fmt.Fprintln(a.Out, "Monitoring stopped.")
		return ExitOK
	}
	report, err := scan(ctx)
	if err != nil {
		return a.fail(err)
	}
	if err := persist(s, report, report.Alerts); err != nil {
		return a.fail(err)
	}
	if code := a.display(report, asJSON); code != ExitOK {
		return code
	}
	if len(report.Errors) != 0 {
		return ExitError
	}
	if len(report.Alerts) != 0 {
		return ExitChanges
	}
	return ExitOK
}

func confirmation(ctx context.Context, reader io.Reader) (string, error) {
	type response struct {
		text string
		err  error
	}
	answers := make(chan response, 1)
	go func() {
		text, err := bufio.NewReader(reader).ReadString('\n')
		if err == io.EOF {
			err = nil
		}
		answers <- response{text, err}
	}()
	select {
	case answer := <-answers:
		return answer.text, answer.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (a App) create(ctx context.Context, path string, s state, exclusions []string) int {
	snapshot, err := scanner.Scan(ctx, path, exclusions)
	if err != nil {
		return a.fail(err)
	}
	base, err := baseline.Create(snapshot, exclusions)
	if err != nil {
		a.scanErrors(model.Report{Errors: snapshot.Errors})
		return a.fail(err)
	}
	if err := baseline.Save(s.baseline, base); err != nil {
		return a.fail(fmt.Errorf("save baseline: %w", err))
	}
	fmt.Fprintf(a.Out, "Baseline saved: %q (%d regular files in %q)\n", s.baseline, len(base.Files), base.Root)
	return ExitOK
}

func persist(s state, report model.Report, entries []model.Alert) error {
	// Logging first favors retaining a security event if report replacement fails.
	if err := alerts.Append(s.log, entries); err != nil {
		return fmt.Errorf("write security log: %w", err)
	}
	if err := reports.Save(s.report, report); err != nil {
		return fmt.Errorf("save scan report: %w", err)
	}
	return nil
}

func (a App) display(report model.Report, asJSON bool) int {
	if asJSON {
		encoder := json.NewEncoder(a.Out)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return a.fail(err)
		}
		return ExitOK
	}
	fmt.Fprintf(a.Out, "Directory: %q\n", report.Root)
	a.summary(report)
	for _, result := range report.Results {
		severity := alerts.DefaultSeverity(result.Event)
		if severity == "" {
			severity = "OK"
		}
		fmt.Fprintf(a.Out, "[%s] %-18s %q: %s\n", severity, result.Event, result.Path, result.Details)
	}
	a.scanErrors(report)
	return ExitOK
}

func (a App) summary(report model.Report) {
	s := report.Summary
	fmt.Fprintf(a.Out, "%s | scanned=%d unchanged=%d modified=%d deleted=%d new=%d permissions=%d errors=%d\n",
		report.ScannedAt.Format(time.RFC3339), s.TotalFilesScanned, s.UnchangedFiles, s.ModifiedFiles,
		s.DeletedFiles, s.NewFiles, s.PermissionChanges, len(report.Errors))
}

func (a App) scanErrors(report model.Report) {
	for _, problem := range report.Errors {
		fmt.Fprintf(a.Err, "SCAN_ERROR %q: %q\n", problem.Path, problem.Message)
	}
}

func (a App) fail(err error) int {
	// Quoting error text prevents control characters in paths affecting a terminal.
	fmt.Fprintf(a.Err, "Error: %q\n", err.Error())
	return ExitError
}
