package monitor

import (
	"context"
	"errors"
	"testing"
	"time"

	"gointegrity/internal/model"
)

func TestAlertStateTransitions(t *testing.T) {
	var tracker Tracker
	alert := model.Alert{Path: "file", Event: model.Modified, Severity: "HIGH", Details: "sha256=one"}
	report := model.Report{Alerts: []model.Alert{alert}}
	if len(tracker.Changes(report)) != 1 || len(tracker.Changes(report)) != 0 {
		t.Fatal("identical state was not suppressed")
	}
	report.Alerts[0].Timestamp = time.Now()
	if len(tracker.Changes(report)) != 0 {
		t.Fatal("timestamp alone must not trigger an alert")
	}
	tracker.Changes(model.Report{Errors: []model.ScanError{{Path: ".", Message: "unreadable"}}})
	if len(tracker.Changes(report)) != 0 {
		t.Fatal("unreadable interval must preserve the previous alert state")
	}
	report.Alerts[0].Details = "sha256=two"
	if len(tracker.Changes(report)) != 1 {
		t.Fatal("changed content state should alert")
	}
	tracker.Changes(model.Report{}) // File recovered to its baseline.
	if len(tracker.Changes(report)) != 1 {
		t.Fatal("recurrence after recovery should alert")
	}
}

func TestRunScansImmediatelyAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	err := Run(ctx, time.Hour, func(context.Context) (model.Report, error) {
		calls++
		return model.Report{}, nil
	}, func(model.Report, []model.Alert) error {
		cancel()
		return nil
	})
	if err != nil || calls != 1 {
		t.Fatalf("Run = %v, calls=%d", err, calls)
	}
}

func TestRunIntervalAndFailures(t *testing.T) {
	ctx := context.Background()
	sentinel := errors.New("failure")
	scan := func(context.Context) (model.Report, error) { return model.Report{}, sentinel }
	publish := func(model.Report, []model.Alert) error { return nil }
	if err := Run(ctx, 0, scan, publish); err == nil {
		t.Fatal("zero interval accepted")
	}
	if err := Run(ctx, time.Second, scan, publish); !errors.Is(err, sentinel) {
		t.Fatalf("scan failure not propagated: %v", err)
	}
	if err := Run(ctx, time.Second, func(context.Context) (model.Report, error) {
		return model.Report{}, nil
	}, func(model.Report, []model.Alert) error { return sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("publish failure not propagated: %v", err)
	}
}
