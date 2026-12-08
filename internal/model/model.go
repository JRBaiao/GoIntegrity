// Package model defines the JSON records shared by the application's packages.
package model

import "time"

const SchemaVersion = 1

const (
	Unchanged         = "UNCHANGED"
	Modified          = "MODIFIED"
	Deleted           = "DELETED"
	New               = "NEW"
	PermissionChanged = "PERMISSION_CHANGED"
)

type File struct {
	Path        string    `json:"path"`
	SHA256      string    `json:"sha256"`
	Size        int64     `json:"size"`
	Permissions uint32    `json:"permissions"`
	ModifiedAt  time.Time `json:"modified_at"`
}

type Baseline struct {
	SchemaVersion int             `json:"schema_version"`
	CreatedAt     time.Time       `json:"created_at"`
	Root          string          `json:"monitored_directory"`
	ExcludedPaths []string        `json:"excluded_paths"`
	Files         map[string]File `json:"files"`
}

// Paths in scan records are relative to Root and use forward slashes on every OS.
type ScanError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

type Snapshot struct {
	ScannedAt time.Time
	Root      string
	Files     map[string]File
	Errors    []ScanError
	// NonRegular includes directories, symlinks, and special files. It lets the
	// comparator distinguish a replaced file from a file that actually vanished.
	NonRegular map[string]string
}

type Result struct {
	Path    string `json:"path"`
	Event   string `json:"event"`
	Details string `json:"details"`
}

type Alert struct {
	Timestamp time.Time `json:"timestamp"`
	Path      string    `json:"path"`
	Event     string    `json:"event"`
	Severity  string    `json:"severity"`
	Details   string    `json:"details"`
}

type Summary struct {
	TotalFilesScanned int `json:"total_files_scanned"`
	UnchangedFiles    int `json:"unchanged_files"`
	ModifiedFiles     int `json:"modified_files"`
	DeletedFiles      int `json:"deleted_files"`
	NewFiles          int `json:"new_files"`
	PermissionChanges int `json:"permission_changes"`
}

type Report struct {
	SchemaVersion int         `json:"schema_version"`
	ScannedAt     time.Time   `json:"scan_timestamp"`
	Root          string      `json:"monitored_directory"`
	Summary       Summary     `json:"summary"`
	Results       []Result    `json:"results"`
	Alerts        []Alert     `json:"security_alerts"`
	Errors        []ScanError `json:"scan_errors"`
}

// Within matches a relative path or a descendant, without confusing a/b with a/bc.
func Within(path, parent string) bool {
	return parent == "." || path == parent || (len(path) > len(parent) && path[:len(parent)+1] == parent+"/")
}
