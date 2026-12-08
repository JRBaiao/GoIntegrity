// Package alerts maps integrity events to severities and appends JSON Lines logs.
package alerts

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gointegrity/internal/model"
	"gointegrity/internal/storage"
)

// DefaultSeverity is kept separate so a future policy can replace this mapping.
func DefaultSeverity(event string) string {
	switch event {
	case model.New:
		return "INFO"
	case model.PermissionChanged:
		return "MEDIUM"
	case model.Modified, model.Deleted:
		return "HIGH"
	default:
		return ""
	}
}

func FromResult(result model.Result, timestamp time.Time) model.Alert {
	return model.Alert{Timestamp: timestamp, Path: result.Path, Event: result.Event,
		Severity: DefaultSeverity(result.Event), Details: result.Details}
}

func Append(path string, entries []model.Alert) error {
	if len(entries) == 0 {
		return nil
	}
	if err := storage.EnsureDir(filepath.Dir(path)); err != nil {
		return err
	}
	// O_EXCL on creation and an identity check before writing reduce accidental
	// writes through replaced paths. State must still live in a trusted directory.
	info, err := os.Lstat(path)
	var file *os.File
	if os.IsNotExist(err) {
		file, err = os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE|os.O_EXCL, 0600)
	} else if err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("alert log must be a regular file: %q", path)
		}
		file, err = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
	}
	if err != nil {
		return err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return err
	}
	if !opened.Mode().IsRegular() || (info != nil && !os.SameFile(info, opened)) {
		return fmt.Errorf("alert log changed while opening")
	}
	if err := file.Chmod(0600); err != nil {
		return err
	}
	encoder := json.NewEncoder(file) // Escapes newlines in filenames and details.
	for _, entry := range entries {
		if err := encoder.Encode(entry); err != nil {
			return err
		}
	}
	return file.Sync()
}
