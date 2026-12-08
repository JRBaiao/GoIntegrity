package scanner_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gointegrity/internal/baseline"
	"gointegrity/internal/model"
	"gointegrity/internal/reports"
	"gointegrity/internal/scanner"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func scan(t *testing.T, root string) model.Snapshot {
	t.Helper()
	result, err := scanner.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestDetectChanges(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"same", "changed", "removed", "mode"} {
		write(t, filepath.Join(root, name), "original")
	}
	base, err := baseline.Create(scan(t, root), nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "changed"), "modified")
	write(t, filepath.Join(root, "added"), "new")
	if err := os.Remove(filepath.Join(root, "removed")); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(root, "mode"), 0640); err != nil {
			t.Fatal(err)
		}
	}
	report := reports.Compare(base, scan(t, root))
	s := report.Summary
	if s.TotalFilesScanned != 4 || s.ModifiedFiles != 1 || s.NewFiles != 1 || s.DeletedFiles != 1 || len(report.Errors) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if runtime.GOOS != "windows" && (s.PermissionChanges != 1 || s.UnchangedFiles != 1) {
		t.Fatalf("unexpected permissions: %+v", s)
	}
}

func TestRecursiveEmptyAndInvalidDirectories(t *testing.T) {
	root := t.TempDir()
	if got := scan(t, root); len(got.Files) != 0 || len(got.Errors) != 0 {
		t.Fatalf("empty scan: %+v", got)
	}
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(nested, "file"), "abc")
	if _, found := scan(t, root).Files["nested/file"]; !found {
		t.Fatal("recursive file not recorded with a portable relative path")
	}
	for _, path := range []string{"", filepath.Join(root, "missing"), filepath.Join(nested, "file")} {
		if _, err := scanner.Scan(context.Background(), path, nil); err == nil {
			t.Fatalf("expected invalid root error for %q", path)
		}
	}
}

func TestExclusions(t *testing.T) {
	root, err := scanner.ValidateRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	excluded := filepath.Join(root, "data")
	if err := os.Mkdir(excluded, 0700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(excluded, "baseline.json"), "state")
	write(t, filepath.Join(root, "database.txt"), "must scan")
	result, err := scanner.Scan(context.Background(), root, []string{excluded})
	if err != nil || len(result.Files) != 1 {
		t.Fatalf("exclusion result: %+v, %v", result, err)
	}
	if _, err := scanner.Scan(context.Background(), excluded, []string{excluded}); err == nil {
		t.Fatal("must not monitor a reserved state directory")
	}
	if _, err := scanner.Scan(context.Background(), root, []string{"relative"}); err == nil {
		t.Fatal("must reject relative exclusions")
	}
}

func TestSymlinksAreSkippedAndReplacementIsNotDeletion(t *testing.T) {
	root := t.TempDir()
	out := t.TempDir()
	write(t, filepath.Join(out, "secret"), "outside")
	write(t, filepath.Join(root, "watched"), "original")
	base, err := baseline.Create(scan(t, root), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(root, "linked-directory")); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "watched")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(out, "secret"), filepath.Join(root, "watched")); err != nil {
		t.Fatal(err)
	}
	current := scan(t, root)
	if len(current.Files) != 0 {
		t.Fatalf("followed symlink: %+v", current.Files)
	}
	report := reports.Compare(base, current)
	if report.Summary.DeletedFiles != 0 || len(report.Errors) != 1 {
		t.Fatalf("symlink replacement must be unverifiable, not deleted: %+v", report)
	}
	if _, err := scanner.Scan(context.Background(), filepath.Join(root, "linked-directory"), nil); err == nil {
		t.Fatal("symlink root must be rejected")
	}
}

func TestInaccessibleFileAndDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix mode restrictions are unavailable on Windows; synthetic error tests cover comparison")
	}
	for _, directory := range []bool{false, true} {
		t.Run(map[bool]string{false: "file", true: "directory"}[directory], func(t *testing.T) {
			root := t.TempDir()
			blocked := filepath.Join(root, "blocked")
			if directory {
				if err := os.Mkdir(blocked, 0700); err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(blocked, "file"), "private")
			} else {
				write(t, blocked, "private")
			}
			base, err := baseline.Create(scan(t, root), nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(blocked, 0000); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(blocked, 0700) })
			current := scan(t, root)
			if len(current.Errors) == 0 {
				t.Skip("process can read mode-0000 paths (for example, running as root)")
			}
			report := reports.Compare(base, current)
			if report.Summary.DeletedFiles != 0 || len(report.Errors) == 0 {
				t.Fatalf("unreadable file misclassified: %+v", report)
			}
			if _, err := baseline.Create(current, nil); err == nil {
				t.Fatal("must not create an incomplete baseline")
			}
		})
	}
}
