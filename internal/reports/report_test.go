package reports

import (
	"testing"
	"time"

	"gointegrity/internal/model"
)

func TestUnreadableSubtreeNeverMeansDeleted(t *testing.T) {
	base := model.Baseline{Files: map[string]model.File{"private/file": {}, "gone": {}}}
	current := model.Snapshot{ScannedAt: time.Now(), Files: map[string]model.File{},
		Errors: []model.ScanError{{Path: "private", Message: "permission denied"}}}
	report := Compare(base, current)
	if report.Summary.DeletedFiles != 1 || len(report.Errors) != 1 || report.Alerts[0].Path != "gone" {
		t.Fatalf("unexpected classification: %+v", report)
	}
	current.Errors[0].Path = "."
	if report := Compare(base, current); report.Summary.DeletedFiles != 0 {
		t.Fatalf("unreadable root reported deletions: %+v", report)
	}
}

func TestSimultaneousContentAndPermissionsChange(t *testing.T) {
	base := model.Baseline{Files: map[string]model.File{"file": {SHA256: "old", Permissions: 0600}}}
	current := model.Snapshot{ScannedAt: time.Now(), Files: map[string]model.File{"file": {SHA256: "new", Permissions: 0644}}}
	report := Compare(base, current)
	if report.Summary.ModifiedFiles != 1 || report.Summary.PermissionChanges != 1 || report.Summary.UnchangedFiles != 0 || len(report.Alerts) != 2 {
		t.Fatalf("expected both events: %+v", report)
	}
	if report.Alerts[0].Severity != "HIGH" || report.Alerts[1].Severity != "MEDIUM" {
		t.Fatalf("incorrect severities: %+v", report.Alerts)
	}
}

func TestReplacedDirectoryIsUnverifiable(t *testing.T) {
	base := model.Baseline{Files: map[string]model.File{"link/old": {}, "directory": {}}}
	current := model.Snapshot{Files: map[string]model.File{}, NonRegular: map[string]string{
		"link": "L---------", "directory": "directory",
	}}
	report := Compare(base, current)
	if len(report.Errors) != 2 || report.Summary.DeletedFiles != 0 {
		t.Fatalf("non-regular replacements misclassified: %+v", report)
	}
}
