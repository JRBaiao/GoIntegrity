package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gointegrity/internal/model"
)

func TestCLIWorkflow(t *testing.T) {
	root, stateDir := t.TempDir(), t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(input string, args ...string) (int, string) {
		t.Helper()
		var out, stderr bytes.Buffer
		app := App{In: strings.NewReader(input), Out: &out, Err: &stderr, Version: "test"}
		code := app.Run(context.Background(), append(args, "--state-dir", stateDir))
		if code == ExitError {
			t.Log(stderr.String())
		}
		return code, out.String()
	}
	write("same", "stable")
	write("changed", "original")
	write("removed", "original")
	if code, _ := run("", "init", "--path", root); code != ExitOK {
		t.Fatal("init failed")
	}
	baselinePath := filepath.Join(stateDir, "data", "baseline.json")
	before, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := run("", "init", "--path", root); code != ExitError {
		t.Fatal("init replaced existing baseline")
	}
	if code, _ := run("", "scan"); code != ExitOK {
		t.Fatal("clean scan failed")
	}
	write("changed", "modified")
	write("added", "new")
	if err := os.Remove(filepath.Join(root, "removed")); err != nil {
		t.Fatal(err)
	}
	code, output := run("", "scan", "--json")
	var report model.Report
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatal(err)
	}
	if code != ExitChanges || report.Summary.ModifiedFiles != 1 || report.Summary.DeletedFiles != 1 || report.Summary.NewFiles != 1 || report.Summary.UnchangedFiles != 1 {
		t.Fatalf("incorrect scan: exit=%d, %+v", code, report)
	}
	if code, latest := run("", "report", "--json"); code != ExitOK || latest != output {
		t.Fatal("saved report does not match scan")
	}
	if code, _ := run("no\n", "update"); code != ExitOK {
		t.Fatal("cancelled update failed")
	}
	after, err := os.ReadFile(baselinePath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("scan or declined update changed baseline")
	}
	if code, _ := run("yes\n", "update"); code != ExitOK {
		t.Fatal("approved update failed")
	}
	if code, _ := run("", "scan"); code != ExitOK {
		t.Fatal("scan after approved update is not clean")
	}
	if code, _ := run("", "update", "--yes"); code != ExitOK {
		t.Fatal("explicit noninteractive approval failed")
	}
}

func TestStateInsideMonitoredDirectoryIsExcluded(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("monitored"), 0600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	app := App{In: strings.NewReader(""), Out: &output, Err: &output}
	if code := app.Run(context.Background(), []string{"init", "--path", root, "--state-dir", root}); code != ExitOK {
		t.Fatalf("init: %s", output.String())
	}
	for i := 0; i < 2; i++ {
		if code := app.Run(context.Background(), []string{"scan", "--state-dir", root}); code != ExitOK {
			t.Fatalf("state caused a false alert: %s", output.String())
		}
	}
}

func TestInvalidCommands(t *testing.T) {
	for _, args := range [][]string{{"unknown"}, {"init"}, {"monitor", "--interval", "0s"}, {"scan", "extra"}, {"scan", "--unknown"}} {
		var output bytes.Buffer
		app := App{In: strings.NewReader(""), Out: &output, Err: &output}
		if code := app.Run(context.Background(), args); code != ExitError {
			t.Fatalf("%v: wanted error, got %d: %s", args, code, output.String())
		}
	}
}
