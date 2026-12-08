// Package reports compares snapshots and stores the latest structured report.
package reports

import (
	"fmt"
	"os"
	"sort"

	"gointegrity/internal/alerts"
	"gointegrity/internal/model"
	"gointegrity/internal/storage"
)

func Compare(base model.Baseline, snapshot model.Snapshot) model.Report {
	report := model.Report{SchemaVersion: model.SchemaVersion, ScannedAt: snapshot.ScannedAt,
		Root: snapshot.Root, Results: []model.Result{}, Alerts: []model.Alert{},
		Errors: append([]model.ScanError{}, snapshot.Errors...)}
	report.Summary.TotalFilesScanned = len(snapshot.Files)
	paths := make(map[string]bool)
	for path := range base.Files {
		paths[path] = true
	}
	for path := range snapshot.Files {
		paths[path] = true
	}
	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	add := func(path, event, details string) {
		result := model.Result{Path: path, Event: event, Details: details}
		report.Results = append(report.Results, result)
		if event != model.Unchanged {
			report.Alerts = append(report.Alerts, alerts.FromResult(result, snapshot.ScannedAt))
		}
	}
	for _, path := range ordered {
		previous, existed := base.Files[path]
		current, exists := snapshot.Files[path]
		if !exists {
			// An inaccessible subtree supplies no evidence that a file was deleted.
			if HasError(path, snapshot.Errors) {
				continue
			}
			replaced := ""
			for other, kind := range snapshot.NonRegular {
				if other == path || (kind != "directory" && model.Within(path, other)) {
					replaced = fmt.Sprintf("recorded file is blocked by non-regular path %q (%s); content cannot be verified", other, kind)
					break
				}
			}
			if replaced != "" {
				report.Errors = append(report.Errors, model.ScanError{Path: path, Message: replaced})
				continue
			}
			add(path, model.Deleted, "previously recorded regular file is missing")
			report.Summary.DeletedFiles++
			continue
		}
		if !existed {
			add(path, model.New, fmt.Sprintf("new regular file; sha256=%s permissions=%s", current.SHA256, os.FileMode(current.Permissions)))
			report.Summary.NewFiles++
			continue
		}
		contentChanged := previous.SHA256 != current.SHA256
		permissionsChanged := previous.Permissions != current.Permissions
		if contentChanged {
			add(path, model.Modified, fmt.Sprintf("sha256 changed from %s to %s", previous.SHA256, current.SHA256))
			report.Summary.ModifiedFiles++
		}
		if permissionsChanged {
			add(path, model.PermissionChanged, fmt.Sprintf("permissions changed from %s to %s", os.FileMode(previous.Permissions), os.FileMode(current.Permissions)))
			report.Summary.PermissionChanges++
		}
		if !contentChanged && !permissionsChanged {
			add(path, model.Unchanged, "content and permissions match the baseline")
			report.Summary.UnchangedFiles++
		}
	}
	sort.Slice(report.Errors, func(i, j int) bool { return report.Errors[i].Path < report.Errors[j].Path })
	return report
}

func HasError(path string, errors []model.ScanError) bool {
	for _, problem := range errors {
		if model.Within(path, problem.Path) {
			return true
		}
	}
	return false
}

func Save(path string, report model.Report) error { return storage.WriteJSON(path, report) }

func Load(path string) (model.Report, error) {
	var report model.Report
	if err := storage.ReadJSON(path, &report); err != nil {
		return report, fmt.Errorf("load report (run 'gointegrity scan' first): %w", err)
	}
	if report.SchemaVersion != model.SchemaVersion || report.ScannedAt.IsZero() || report.Root == "" {
		return report, fmt.Errorf("invalid report schema or missing scan metadata")
	}
	return report, nil
}
