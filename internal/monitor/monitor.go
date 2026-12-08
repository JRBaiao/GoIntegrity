// Package monitor periodically scans an immutable baseline until cancellation.
package monitor

import (
	"context"
	"fmt"
	"time"

	"gointegrity/internal/model"
	"gointegrity/internal/reports"
)

// Tracker remembers the currently observed alert states, not all historical
// alerts. Recovery removes a state, so a later recurrence is logged again.
type Tracker struct{ active map[string]model.Alert }

func (t *Tracker) Changes(report model.Report) []model.Alert {
	next := make(map[string]model.Alert)
	fresh := []model.Alert{}
	for _, alert := range report.Alerts {
		key := alert.Path + "\x00" + alert.Event
		next[key] = alert
		old, exists := t.active[key]
		if !exists || old.Details != alert.Details || old.Severity != alert.Severity {
			fresh = append(fresh, alert)
		}
	}
	for key, old := range t.active {
		if _, present := next[key]; !present && reports.HasError(old.Path, report.Errors) {
			// An unreadable file has an unknown state, rather than a recovery.
			next[key] = old
		}
	}
	t.active = next
	return fresh
}

type ScanFunc func(context.Context) (model.Report, error)
type PublishFunc func(model.Report, []model.Alert) error

func Run(ctx context.Context, interval time.Duration, scan ScanFunc, publish PublishFunc) error {
	if interval <= 0 {
		return fmt.Errorf("monitor interval must be greater than zero")
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var tracker Tracker
	for {
		if ctx.Err() != nil {
			return nil
		}
		report, err := scan(ctx) // The first scan happens immediately.
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if err := publish(report, tracker.Changes(report)); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
